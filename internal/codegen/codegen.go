// Package codegen generates and incrementally syncs kratos-layout v3 layers
// using overridable Go templates (templates/codegen/*.tmpl or project-local override dir)
// driven directly by compiled Protobuf FileDescriptorSets and sf.v1 options.
package codegen

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/types/descriptorpb"
)

// CustomTemplate configures an extra user-defined template directory rendered during `sf generate`.
type CustomTemplate struct {
	Name        string
	TemplateDir string
	Out         string
}

// Options configures project-level generation settings.
type Options struct {
	GoModule    string
	DB          string // "sqlite" | "postgres" | "mysql"
	TemplateDir string // Optional override dir (e.g. <root>/.sf/templates)
	Custom      []CustomTemplate
}

type serviceRenderCtx struct {
	Project *ProjectModel
	Service *ServiceModel
	Dialect string
}

type methodRenderCtx struct {
	Project *ProjectModel
	Service *ServiceModel
	Method  *MethodModel
}

// Generate parses fds and generates/syncs all kratos-layout layers under root.
func Generate(root string, opts Options, fds *descriptorpb.FileDescriptorSet) error {
	if opts.DB == "" {
		opts.DB = "sqlite"
	}
	model, err := ParseDescriptors(opts, fds)
	if err != nil {
		return err
	}
	if len(model.Services) == 0 {
		return nil
	}

	model.HasWebIndex = fileExists(filepath.Join(root, "internal", "server", "index.html"))
	model.HasWebDist = fileExists(filepath.Join(root, "internal", "server", "webdist", "index.html"))
	overrideDir := opts.TemplateDir
	if err := model.bind(root, overrideDir); err != nil {
		return err
	}

	// 1. Always-regenerated infrastructure files
	if src, err := RenderTemplate(overrideDir, "aip_sql.go.tmpl", model); err != nil {
		return err
	} else if err := writeFormattedGo(filepath.Join(root, "internal", "data", "aip_sql_gen.go"), src); err != nil {
		return err
	}

	if src, err := RenderTemplate(overrideDir, "validator.go.tmpl", model); err != nil {
		return err
	} else if err := writeFormattedGo(filepath.Join(root, "internal", "server", "validator_gen.go"), src); err != nil {
		return err
	}

	if src, err := RenderTemplate(overrideDir, "biz_provider.go.tmpl", model); err != nil {
		return err
	} else if err := writeFormattedGo(filepath.Join(root, "internal", "biz", "provider_gen.go"), src); err != nil {
		return err
	}

	if src, err := RenderTemplate(overrideDir, "data_provider.go.tmpl", model); err != nil {
		return err
	} else if err := writeFormattedGo(filepath.Join(root, "internal", "data", "provider_gen.go"), src); err != nil {
		return err
	}

	if src, err := RenderTemplate(overrideDir, "service_provider.go.tmpl", model); err != nil {
		return err
	} else if err := writeFormattedGo(filepath.Join(root, "internal", "service", "provider_gen.go"), src); err != nil {
		return err
	}

	if src, err := RenderTemplate(overrideDir, "server_register.go.tmpl", model); err != nil {
		return err
	} else if err := writeFormattedGo(filepath.Join(root, "internal", "server", "register_gen.go"), src); err != nil {
		return err
	}

	// 2. Per-service create-if-missing files + incremental RPC method stub sync
	for _, svc := range model.Services {
		ctx := serviceRenderCtx{Project: model, Service: svc, Dialect: opts.DB}

		if svc.IsCRUD {
			queryPath := filepath.Join(root, "internal", "data", "sql", "queries", svc.Slug+".sql")
			if !fileExists(queryPath) {
				b, err := RenderTemplate(overrideDir, "sql_queries.sql.tmpl", ctx)
				if err != nil {
					return err
				}
				if _, err := createFileIfMissing(queryPath, b); err != nil {
					return err
				}
			}
		}

		bizFile := filepath.Join(root, "internal", "biz", svc.Slug+".go")
		if !fileExists(bizFile) {
			tmplName := "biz_noncrud.go.tmpl"
			if svc.IsCRUD {
				tmplName = "biz.go.tmpl"
			}
			b, err := RenderTemplate(overrideDir, tmplName, ctx)
			if err != nil {
				return err
			}
			if _, err := createFormattedGoIfMissing(bizFile, b); err != nil {
				return err
			}
		}

		if model.Bindings != nil {
			if err := model.adapters(root, overrideDir, svc); err != nil {
				return err
			}
			continue
		}
		if svc.IsCRUD {
			dataFile := filepath.Join(root, "internal", "data", svc.Slug+".go")
			if !fileExists(dataFile) {
				b, err := RenderTemplate(overrideDir, "data.go.tmpl", ctx)
				if err != nil {
					return err
				}
				if _, err := createFormattedGoIfMissing(dataFile, b); err != nil {
					return err
				}
			}
			dataTestFile := filepath.Join(root, "internal", "data", svc.Slug+"_test.go")
			if !fileExists(dataTestFile) {
				b, err := RenderTemplate(overrideDir, "data_test.go.tmpl", ctx)
				if err != nil {
					return err
				}
				if _, err := createFormattedGoIfMissing(dataTestFile, b); err != nil {
					return err
				}
			}
		}

		if svc.Internal {
			// Internal modules stay strictly in-process (internal/biz + optional internal/data);
			// never generate HTTP/gRPC transport handlers under internal/service/.
			continue
		}

		svcFile := filepath.Join(root, "internal", "service", svc.Slug+".go")
		if !fileExists(svcFile) {
			tmplName := "service_noncrud.go.tmpl"
			if svc.IsCRUD {
				tmplName = "service.go.tmpl"
			}
			b, err := RenderTemplate(overrideDir, tmplName, ctx)
			if err != nil {
				return err
			}
			if _, err := createFormattedGoIfMissing(svcFile, b); err != nil {
				return err
			}
			if svc.IsCRUD {
				svcTestFile := filepath.Join(root, "internal", "service", svc.Slug+"_test.go")
				if !fileExists(svcTestFile) {
					tb, err := RenderTemplate(overrideDir, "service_test.go.tmpl", ctx)
					if err != nil {
						return err
					}
					if _, err := createFormattedGoIfMissing(svcTestFile, tb); err != nil {
						return err
					}
				}
			}
		} else {
			if err := syncMissingMethods(root, overrideDir, model, svc); err != nil {
				return fmt.Errorf("sync missing methods for %s: %w", svc.GoName, err)
			}
		}
	}

	// 3. User-defined custom template directories (sf.yaml codegen.custom)
	for _, ct := range opts.Custom {
		if ct.TemplateDir == "" || ct.Out == "" {
			continue
		}
		srcDir := filepath.Join(root, filepath.FromSlash(ct.TemplateDir))
		outDir := filepath.Join(root, filepath.FromSlash(ct.Out))
		fmt.Printf("[codegen] rendering custom template %q (%s -> %s)\n", ct.Name, ct.TemplateDir, ct.Out)
		if err := RenderCustomDir(srcDir, outDir, model); err != nil {
			return fmt.Errorf("custom template %q: %w", ct.Name, err)
		}
	}
	return nil
}

func writeFormattedGo(path string, src []byte) error {
	formatted, err := format.Source(src)
	if err != nil {
		return fmt.Errorf("gofmt %s: %w\n%s", path, err, string(src))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, formatted, 0o644)
}

func createFormattedGoIfMissing(path string, src []byte) (bool, error) {
	if fileExists(path) {
		return false, nil
	}
	formatted, err := format.Source(src)
	if err != nil {
		return false, fmt.Errorf("gofmt %s: %w\n%s", path, err, string(src))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		return false, err
	}
	fmt.Printf("[codegen] created %s\n", path)
	return true, nil
}

func createFileIfMissing(path string, content []byte) (bool, error) {
	if fileExists(path) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return false, err
	}
	fmt.Printf("[codegen] created %s\n", path)
	return true, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
