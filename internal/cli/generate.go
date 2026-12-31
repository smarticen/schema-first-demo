package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/plugin/sfapp"
	"schema-first-demo/internal/plugin/sftemplate"

	"google.golang.org/protobuf/types/descriptorpb"
)

// Generate runs the kratos-layout v3 generation pipeline (skipping 3 and 4 with db: none):
//  1. Sync proto/third_party/sf/arch/v2/arch.proto & run buf generate (pb, grpc, http, openapi, _plugin errors, _plugin policy, conf)
//  2. descriptor-driven template codegen (SQL, AIP SQL, biz, data, service, server, tests, incremental stubs, custom templates)
//  3. Replay versioned migrations and export the schema snapshot
//  4. sqlc generate
//  5. go mod tidy
//  6. Google Wire (cmd/server/wire_gen.go)
func Generate(projectDir string) error {
	return GenerateTo(projectDir, "")
}

// GenerateTo runs the generation pipeline.
// When projectDir is a schema-only directory, it materializes
// into outDir (defaulting to ./out/<name>) without writing generated files into projectDir.
func GenerateTo(projectDir, outDir string) error {
	return generateTarget(projectDir, outDir, "", "")
}

func generateTarget(projectDir, outDir, target, db string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := loadBuildConfig(absDir, target, db)
	if err != nil {
		return err
	}
	if isSchemaOnlyDir(absDir) && outDir == "" {
		outDir = filepath.Join("out", cfg.Name)
	}
	return buildModule(absDir, outDir, cfg, false)
}

func buildModule(absDir, outDir string, cfg *ProjectConfig, buildWeb bool) error {
	work, err := prepareBuild(absDir, outDir, cfg)
	if err != nil {
		return err
	}
	defer work.cleanup()
	if err := generateWorkspace(absDir, work.dir, cfg); err != nil {
		return err
	}
	if buildWeb {
		if err := buildApplicationWeb(absDir, work.dir, buildToolEnv(), false); err != nil {
			return err
		}
	}
	return work.publish(cfg.Target)
}

// A bound application consumes a generated Go module. Keep authoring inputs
// and intermediate tools private, even when the caller requests a stable --out.
type buildWorkspace struct {
	dir, output string
	temporary   bool
}

func (w buildWorkspace) cleanup() {
	if w.temporary {
		_ = os.RemoveAll(w.dir)
	}
}

func (w buildWorkspace) publish(target string) error {
	if w.temporary && w.output != "" {
		return sfapp.PublishModule(w.dir, w.output, target)
	}
	return nil
}

func (cfg *ProjectConfig) separateModule() bool {
	return cfg.plan().GoModule() && cfg.Codegen.BusinessDir != ""
}

func (cfg *ProjectConfig) separateWeb() bool {
	return cfg.plan().ConnectGo() && cfg.separateModule()
}

func prepareBuild(source, out string, cfg *ProjectConfig) (buildWorkspace, error) {
	var w buildWorkspace
	if !isSchemaOnlyDir(source) {
		if out != "" {
			return w, fmt.Errorf("--out is only supported for a schema-only directory")
		}
		return buildWorkspace{dir: source, output: source}, nil
	}
	if out != "" {
		dst, err := filepath.Abs(out)
		if err != nil {
			return w, err
		}
		if cfg.separateModule() {
			if err := checkModelDestination(source, dst); err != nil {
				return w, err
			}
			if err := checkBusinessDestination(filepath.Join(source, cfg.Codegen.BusinessDir), dst); err != nil {
				return w, err
			}
			if fileExists(filepath.Join(dst, "go.mod")) {
				mod, err := parseGoModModule(dst)
				if err != nil {
					return w, err
				}
				if mod != cfg.GoModule {
					return w, fmt.Errorf("output %s belongs to module %s, select a different --out for %s", dst, mod, cfg.GoModule)
				}
			}
		}
		w.output, w.dir = dst, dst
	}
	if out == "" || cfg.separateModule() {
		// A private SDK resolves the same locked npm dependencies as the
		// application, including when --out points outside this checkout.
		parent := ""
		if cfg.separateWeb() {
			parent = source
		}
		tmp, err := os.MkdirTemp(parent, ".sf-build-"+cfg.Name+"-*")
		if err != nil {
			return w, err
		}
		w.dir, w.temporary = tmp, true
	}
	if err := materializeSchemaDir(source, w.dir, cfg); err != nil {
		w.cleanup()
		return w, err
	}
	return w, nil
}

func generateWorkspace(source, absDir string, cfg *ProjectConfig) error {
	env := buildToolEnv()
	sfTmp := filepath.Join(absDir, ".sf")
	if err := os.MkdirAll(sfTmp, 0o755); err != nil {
		return err
	}

	if source == absDir {
		if err := prepareModelWorkspace(absDir, cfg, env); err != nil {
			return err
		}
	}
	fds, err := buildAPIDescriptors(absDir, env)
	if err != nil {
		return err
	}
	app, err := prepareApplication(absDir, cfg, fds)
	if err != nil {
		return err
	}
	if app.goApp != nil {
		if err := app.goApp.ValidateGeneration(); err != nil {
			return err
		}
	}
	starters := app.Storage
	// Reject type changes before refreshing the Go types or browser SDK.
	var ddl, metadata []byte
	if len(starters) != 0 {
		fmt.Printf("[%s] Checking %s resource migrations...\n", cfg.Name, cfg.DB)
		ddl, metadata, err = inspectResourceHistory(absDir, cfg, starters, true)
		if err != nil {
			return err
		}
	}
	if err := installStarter(absDir, cfg, app.Resources); err != nil {
		return err
	}
	if app.target.GoModule() && fileExists(filepath.Join(absDir, "buf.yaml")) {
		if err := BootstrapSkeleton(absDir, cfg); err != nil {
			return err
		}
	}
	err = app.target.Generate(backend.Adapters{
		backend.TypeScriptPackage: func() error {
			if !cfg.separateWeb() {
				return generateTypeScript(absDir, cfg, app.services, env)
			}
			if fileExists(filepath.Join(source, "package.json")) {
				if err := ensureWebDeps(source, false, env); err != nil {
					return err
				}
			}
			return sfapp.RenderBrowserSDK(absDir, source, fds, app.opts)
		},
		backend.GoModule: func() error {
			return app.generateGo(absDir, cfg, fds, env, ddl, metadata)
		},
	}, func() error { return generateAppPlugins(source, absDir, env, fds) })
	if err != nil || !app.target.NodeServer() {
		return err
	}
	if len(starters) > 0 {
		if err := writeSnapshot(migrationDir(absDir), ddl, metadata); err != nil {
			return err
		}
	}
	if err := sftemplate.RenderCustom(absDir, app.opts, fds); err != nil {
		return err
	}
	return buildTypeScript(absDir, cfg, env)
}

func (app *applicationPlan) generateGo(absDir string, cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet, env []string, ddl, metadata []byte) error {
	sfExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve sf executable path: %w", err)
	}
	sfExeSlash := filepath.ToSlash(sfExe)
	steps := 6
	if cfg.DB == dbNone {
		steps = 4
	}
	fmt.Printf("\n[%s] [1/%d] buf generate (pb, grpc, http, openapi, errors, policy, topology, conf)...\n", cfg.Name, steps)
	apiGenCfg, err := app.goBuf.render(absDir, sfExeSlash, cfg.GoModule, cfg.Codegen.TemplateDir, fds)
	if err != nil {
		return err
	}
	apiGenPath := filepath.Join(absDir, ".sf", "buf.gen.api.yaml")
	if err := os.WriteFile(apiGenPath, apiGenCfg, 0o644); err != nil {
		return err
	}
	// Match the standalone plugin: a disposable module needs only the
	// option bindings actually imported by the application descriptors.
	var imports map[string]bool
	if cfg.separateModule() {
		imports = make(map[string]bool)
		for _, file := range fds.File {
			imports[file.GetName()] = true
		}
	}
	if err := generateGoBindings(absDir, env, apiGenPath, imports); err != nil {
		return err
	}
	if cfg.Web.SDKCmd != "" && dirExists(filepath.Join(absDir, filepath.FromSlash(cfg.Web.Dir))) {
		fmt.Printf("\n[%s] Generating web SDK (%s)...\n", cfg.Name, cfg.Web.SDKCmd)
		if err := runCmd(absDir, env, "sh", "-c", cfg.Web.SDKCmd); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] [2/%d] Generating kratos-layout layers (db=%s)...\n", cfg.Name, steps, cfg.DB)
	if err := app.goApp.Render(absDir); err != nil {
		return err
	}

	if app.target.ConnectGo() && !cfg.separateModule() {
		if err := buildTypeScript(absDir, cfg, env); err != nil {
			return err
		}
	}

	// [3/6] Only migrations define the schema. Never repair checksums here.
	sqlDir := filepath.Join(absDir, "internal", "data", "sql")
	generatedSQLC := false
	if cfg.DB != dbNone && dirExists(sqlDir) {
		fmt.Printf("\n[%s] [3/6] Export schema from migration history...\n", cfg.Name)
		if len(app.Storage) == 0 {
			ddl, metadata, err = inspectHistory(migrationDir(absDir), cfg)
			if err != nil {
				return err
			}
		}
		if err := writeSnapshot(migrationDir(absDir), ddl, metadata); err != nil {
			return err
		}

		if cfg.separateModule() {
			if err := cfg.sqlInputs.CheckOutputs(absDir); err != nil {
				return err
			}
		}
		// [4/6] sqlc generate
		fmt.Printf("\n[%s] [4/6] sqlc generate...\n", cfg.Name)
		if err := runCmd(sqlDir, env, "sqlc", "generate"); err != nil {
			return err
		}
		if err := cfg.sqlInputs.BindDialect(absDir); err != nil {
			return err
		}
		generatedSQLC = cfg.sqlInputs.SQLC
	}
	if err := app.goApp.RenderSQLC(absDir, generatedSQLC); err != nil {
		return err
	}

	fmt.Printf("\n[%s] [%d/%d] go mod tidy...\n", cfg.Name, steps-1, steps)
	if fileExists(filepath.Join(absDir, "go.mod")) {
		if err := seedRuntimeModules(absDir, env); err != nil {
			return err
		}
		if err := runCmd(absDir, env, "go", "mod", "tidy"); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] [%d/%d] wire ./cmd/server...\n", cfg.Name, steps, steps)
	if fileExists(filepath.Join(absDir, "cmd", "server", "wire.go")) {
		if _, err := exec.LookPath("wire"); err == nil {
			if err := runCmd(absDir, env, "wire", "./cmd/server"); err != nil {
				return err
			}
		} else if gb := goBinDir(); gb != "" && fileExists(filepath.Join(gb, exeName("wire"))) {
			if err := runCmd(absDir, env, filepath.Join(gb, exeName("wire")), "./cmd/server"); err != nil {
				return err
			}
		} else {
			if err := runCmd(absDir, env, "go", "run", "github.com/google/wire/cmd/wire@v0.7.0", "./cmd/server"); err != nil {
				return err
			}
		}
	}

	fmt.Printf("\n[%s] Generation completed successfully!\n", cfg.Name)
	return nil
}
