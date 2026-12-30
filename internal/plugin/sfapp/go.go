package sfapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sferrors"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sfpolicy"
	"schema-first-demo/templates"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// renderGo works in a fresh private tree. Only the outer plugin response
// publishes files, even when a downstream generator fails.
func renderGo(root string, cfg Config, api *descriptorpb.FileDescriptorSet, inputs []string) error {
	opts := codegen.Options{
		GoModule: cfg.GoModule, DB: cfg.DB, TemplateDir: cfg.TemplateDir,
		Custom:          cfg.codegen.Custom,
		DefaultLanguage: cfg.plan.Language,
		Connect:         cfg.plan.ConnectGo(),
		IncludeFile:     func(path string) bool { return slices.Contains(inputs, path) },
	}
	if opts.Connect {
		if _, err := os.Stat(filepath.Join(root, "web", "index.html")); err == nil {
			opts.WebDir = "web"
			// go:embed needs a non-empty directory before the first Vite build.
			if err := writeFile(root, "internal/server/webdist/.gitkeep", nil); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	plan, err := sfgo.Prepare(opts, api)
	if err != nil {
		return err
	}
	if err := plan.ValidateGeneration(); err != nil {
		return err
	}
	cfg.DB = plan.Database()
	if cfg.Source != "" {
		if err := cfg.stageSource(root); err != nil {
			return err
		}
	}
	history := cfg
	if cfg.DB != "none" && len(plan.Storage) == 0 && !cfg.sourceHistory {
		if cfg.Project == "" {
			return fmt.Errorf("db %s requires managed CRUD resources for a fresh application", cfg.DB)
		}
		// After removing the final resource only the migration history
		// needs the old driver. Remaining RPCs no longer have a SQL provider.
		opts.DB, cfg.DB = "none", "none"
		plan, err = sfgo.Prepare(opts, api)
		if err != nil {
			return err
		}
	}
	bindings, err := codegen.ReadBindings(root)
	if err != nil {
		return err
	}

	sqlInputs, err := StageSQLC(cfg.Source, cfg.DB, root, bindings)
	if err != nil {
		return err
	}
	if err := renderGoLayout(root, cfg, plan.Resources, sqlInputs); err != nil {
		return err
	}
	if err := renderGoBindings(root, cfg.GoModule, api, inputs); err != nil {
		return err
	}
	if cfg.Source != "" {
		if err := plan.Render(root); err != nil {
			return err
		}
	} else {
		inline := cfg.splitHandlers("", "service_noncrud.go.tmpl", "service.go.tmpl")
		if err := plan.EmitWithStubs(inline, func(name string, body []byte) error {
			return writeFile(root, name, body)
		}); err != nil {
			return err
		}
	}
	if err := renderProjectMigrations(root, history, plan.Storage); err != nil {
		return err
	}
	if len(plan.Storage) > 0 || cfg.sourceHistory {
		if err := sqlInputs.CheckOutputs(root); err != nil {
			return err
		}
		if err := runGoTool(filepath.Join(root, "internal/data/sql"), "sqlc", "generate"); err != nil {
			return err
		}
		if err := sqlInputs.BindDialect(root); err != nil {
			return err
		}
	}
	if err := plan.RenderSQLC(root, sqlInputs.SQLC && (len(plan.Storage) > 0 || cfg.sourceHistory)); err != nil {
		return err
	}
	pins, err := sfgo.RuntimeModuleArgs(root)
	if err != nil {
		return err
	}
	if len(pins) != 0 {
		if err := runGoTool(root, "go", pins...); err != nil {
			return err
		}
	}
	if err := runGoTool(root, "go", "mod", "tidy"); err != nil {
		return err
	}
	return runGoTool(root, "wire", "./cmd/server")
}

// Keep only build and runtime files. The project's Buf plan and authoring
// inputs remain outside the disposable output.
func renderGoLayout(root string, cfg Config, resources []*codegen.ResourceSpec, sqlInputs SQLCLayout) error {
	_, err := os.Stat(filepath.Join(root, "schema/bindings/app.yaml"))
	bound := err == nil
	data := struct {
		Config
		SQLCLayout
		Bound     bool
		Resources []*codegen.ResourceSpec
	}{cfg, sqlInputs, bound, resources}
	return templates.Walk("kratos-layout", func(rel string, raw []byte) error {
		name := strings.TrimSuffix(rel, ".tmpl")
		if cfg.Source != "" {
			if _, err := os.Stat(filepath.Join(root, name)); err == nil || bound && sfgo.BoundLayout(name) {
				return nil
			}
		}
		switch {
		case cfg.DB == "none" && strings.HasPrefix(name, "internal/data/"):
			return nil
		case name == "go.mod", strings.HasPrefix(name, "cmd/"), strings.HasPrefix(name, "configs/"),
			strings.HasPrefix(name, "internal/"), name == "proto/conf/conf.proto":
			body, err := sfgo.RenderLayoutFile(name, raw, data)
			if err != nil {
				return err
			}
			return writeFile(root, name, body)
		default:
			return nil
		}
	})
}

// Only protoc-gen-go needs imported application declarations such as option
// schemas. Generating service stubs for dependencies would publish extra APIs.
func goBindingInputs(module string, api *descriptorpb.FileDescriptorSet, inputs []string) []string {
	local := slices.Clone(inputs)
	base := module + "/api"
	for _, f := range api.GetFile() {
		pkg, _, _ := strings.Cut(f.GetOptions().GetGoPackage(), ";")
		if (pkg == base || strings.HasPrefix(pkg, base+"/")) && !slices.Contains(local, f.GetName()) {
			local = append(local, f.GetName())
		}
	}
	return local
}

func renderGoBindings(root, module string, api *descriptorpb.FileDescriptorSet, inputs []string) error {
	const relative = "paths=source_relative"
	bind := func(name, prefix string, fds *descriptorpb.FileDescriptorSet, files []string, parameter string) error {
		resp, err := runPlugin(name, &pluginpb.CodeGeneratorRequest{
			ProtoFile: fds.File, FileToGenerate: files, Parameter: proto.String(parameter),
		})
		if err != nil {
			return err
		}
		return writeFiles(root, prefix, resp)
	}
	local := goBindingInputs(module, api, inputs)
	if err := bind("protoc-gen-go", "api", api, local, relative); err != nil {
		return err
	}
	for _, name := range []string{"protoc-gen-go-grpc", "protoc-gen-go-http", "protoc-gen-go-errors"} {
		if err := bind(name, "api", api, inputs, relative); err != nil {
			return err
		}
	}
	if err := bind("protoc-gen-openapi", "", api, inputs, "fq_schema_naming=true,default_response=false"); err != nil {
		return err
	}

	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		ProtoFile: proto.CloneOf(api).File, FileToGenerate: inputs, Parameter: proto.String(relative),
	})
	if err != nil {
		return err
	}
	if err := sferrors.Generate(gen); err != nil {
		return err
	}
	if err := sfpolicy.Generate(gen); err != nil {
		return err
	}
	if err := writeFiles(root, "api", gen.Response()); err != nil {
		return err
	}

	const conf = "conf/conf.proto"
	raw, err := os.ReadFile(filepath.Join(root, "proto", conf))
	if err != nil {
		return err
	}
	config, err := compileProtos(map[string]string{conf: string(raw)}, []string{conf})
	if err != nil {
		return err
	}
	return bind("protoc-gen-go", "internal", config, []string{conf}, relative)
}

func runGoTool(root, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, out)
	}
	return nil
}
