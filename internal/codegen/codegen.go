// Package codegen generates and incrementally syncs kratos-layout v3 layers
// using overridable Go templates (templates/codegen/<target>/*.tmpl or project-local override dir)
// driven directly by compiled Protobuf FileDescriptorSets and sf.v1 options.
package codegen

import (
	"fmt"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"slices"

	"schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/backend"

	"google.golang.org/protobuf/types/descriptorpb"
)

// CustomTemplate configures an extra user-defined template directory or built-in preset rendered during `sf generate`.
type CustomTemplate struct {
	Name        string `yaml:"name"`
	TemplateDir string `yaml:"template_dir"`
	Preset      string `yaml:"preset"`
	Out         string `yaml:"out"`
	Data        string `yaml:"data"`
	DataSchema  string `yaml:"data_schema"`
	SQLC        bool   `yaml:"sqlc"`
}

// Options configures project-level generation settings.
type Options struct {
	IncludeFile     func(string) bool       // Select API roots while retaining all imports for resolution.
	GoMappings      []string                // protoc-gen-go Mfile=import/path[;pkg] options, in declaration order.
	DefaultLanguage sfarchv2.TargetLanguage // Default for cells without an explicit deployment.
	WebDir          string                  // Full-stack UI source directory, if configured.
	Connect         bool                    // Serve browser RPCs through the Kratos chain.
	GoOnly          bool                    // Limit Go infrastructure generation to Go cells. Custom protoc templates see all languages.
	GoModule        string
	DB              string // "sqlite" | "postgres" | "mysql" | "none"
	TemplateDir     string // Optional override dir (e.g. <root>/.sf/templates)
	Custom          []CustomTemplate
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

// LoadBindings validates the model against its data providers without writing
// files. Lint uses this same check on schema-only services before generation.
func (model *ProjectModel) LoadBindings(root string) error {
	if err := model.readBindings(root); err != nil {
		return err
	}
	return model.checkBindings()
}

func (model *ProjectModel) checkBindings() error {
	if err := model.validateOperations(); err != nil {
		return err
	}
	for _, op := range model.Operations {
		if op.DeliveryGuard != "" && (model.Bindings == nil || model.Bindings.Middleware == "") {
			return fmt.Errorf("%s.%s: delivery_guard %s requires bindings.application and bindings.middleware", op.Service, op.Method, op.DeliveryGuard)
		}
	}
	if model.DB != "none" {
		return nil
	}
	if b := model.Bindings; b != nil && (b.SQLC || len(b.Queries) != 0 || len(b.Scopes) != 0) {
		return fmt.Errorf("db: none cannot provide SQL queries or scopes in schema/bindings/app.yaml")
	}
	for _, service := range model.Services {
		switch {
		case len(service.DBDeps) != 0:
			return fmt.Errorf("%s references db:%s with db: none, configure a database and supply migrations", service.FullName, service.DBDeps[0])
		case service.NeedsTx:
			return fmt.Errorf("%s requires a transaction with db: none, configure a database and supply migrations", service.FullName)
		case service.IsCRUD:
			return fmt.Errorf("%s requires a CRUD repository with db: none, configure a database and supply migrations", service.FullName)
		}
	}
	return nil
}

func (model *ProjectModel) validateOperations() error {
	if len(model.Operations) == 0 {
		return nil
	}
	target := backend.Go
	if model.Connect {
		target = backend.FullStack
	}
	return backend.Lookup(target).ValidateOperations(model.Arch)
}

func (model *ProjectModel) HasDeliveryGuards() bool {
	for _, op := range model.Operations {
		if op.DeliveryGuard != "" {
			return true
		}
	}
	return false
}

// Generate parses fds and generates/syncs all kratos-layout layers under root.
func Generate(root string, opts Options, fds *descriptorpb.FileDescriptorSet) error {
	opts.GoOnly = true
	if opts.DB == "" {
		opts.DB = "sqlite"
	}
	model, err := ParseDescriptors(opts, fds)
	if err != nil {
		return err
	}
	return model.RenderGo(opts, GoOutput{Root: root})
}

// GoOutput selects one destination. Root enables project-aware ownership,
// incremental stubs and application bindings. Emit receives a fresh set of
// slash-separated files without reading or writing an application tree.
type GoOutput struct {
	Root      string
	Emit      func(name string, body []byte) error
	InlineRPC func(name string, body []byte) // Optional original form when emitting per-method stubs.
	layers    *crudLayers
}

func (out GoOutput) path(name string) string {
	return filepath.Join(out.Root, filepath.FromSlash(name))
}

func (out GoOutput) exists(name string) bool {
	return out.Emit == nil && fileExists(out.path(name))
}

func (out GoOutput) writeGo(name string, body []byte) error {
	if out.Emit != nil {
		formatted, err := formattedGo(name, body)
		if err != nil {
			return err
		}
		return out.Emit(name, formatted)
	}
	return writeFormattedGo(out.path(name), body)
}

func (out GoOutput) generate(dir, template, name string, value any) error {
	body, err := RenderTemplate(dir, template, value)
	if err != nil {
		return err
	}
	return out.writeGo(name, body)
}

// Application-owned files are rendered once. Never require a working
// template to preserve an existing hand-written implementation.
func (out GoOutput) create(dir, template, name string, ctx serviceRenderCtx) error {
	if out.layers == nil && out.exists(name) {
		return nil
	}
	body, err := RenderTemplate(dir, template, ctx)
	if err != nil {
		return err
	}
	if filepath.Ext(name) == ".go" {
		body, err = formattedGo(name, body)
		if err != nil {
			return err
		}
	}
	if out.Emit != nil {
		return out.Emit(name, body)
	}
	if out.layers != nil {
		return out.layers.plan(name, body)
	}
	_, err = createFileIfMissing(out.path(name), body)
	return err
}

// ValidateGo checks whether this model can produce unambiguous Go services.
func (model *ProjectModel) ValidateGo() error {
	if err := model.validateOperations(); err != nil {
		return err
	}
	if len(model.Services) == 0 {
		return fmt.Errorf("no Go services in the application model, select a matching target or declare a Go cell")
	}
	// Resources can be supplied by legacy sf.v1 options. Check their Go
	// identifiers and filenames before emitting or touching any project file.
	slugs := map[string]string{"provider_gen": "Wire providers", "crud_helpers_gen": "CRUD helpers"}
	for _, svc := range model.Services {
		if !token.IsIdentifier(svc.Resource+"Usecase") || !filepath.IsLocal(svc.Slug+".go") {
			return fmt.Errorf("%s has invalid Go resource %q", svc.FullName, svc.Resource)
		}
		if prior, ok := slugs[svc.Slug]; ok {
			return fmt.Errorf("duplicate generated file internal/biz/%s.go for %s and %s", svc.Slug, prior, svc.FullName)
		}
		slugs[svc.Slug] = svc.FullName
	}
	return nil
}

// RenderGo emits the same Go layers and SQL queries for protoc and sf generate.
func (model *ProjectModel) RenderGo(opts Options, out GoOutput) error {
	if out.Emit != nil && (out.Root != "" || len(opts.Custom) != 0 || model.Bindings != nil) {
		return fmt.Errorf("incremental bindings and custom outputs require a project directory")
	}
	if err := model.ValidateGo(); err != nil {
		return err
	}
	for _, warning := range model.PipelineWarnings {
		fmt.Fprintln(os.Stderr, "[codegen]", warning)
	}
	for _, ch := range model.RemoteRPCs {
		fmt.Fprintf(os.Stderr, "[codegen] %s -> %s (%s) requires an application-provided remote client. Wire will not inject a local usecase.\n",
			ch.Src.Cell, ch.Dst.Cell, ch.Transport)
	}

	dir := opts.TemplateDir
	if out.Emit == nil {
		if err := model.readBindings(out.Root); err != nil {
			return err
		}
	}
	if err := model.checkBindings(); err != nil {
		return err
	}
	model.HasWebIndex = out.exists("internal/server/index.html")
	model.HasWebDist = out.exists("internal/server/webdist/index.html")
	if err := model.bind(out.Root, dir); err != nil {
		return err
	}

	if model.DB != "none" {
		index, err := model.storageTableIndex()
		if err != nil {
			return err
		}
		model.renderTables = index
		defer func() { model.renderTables = nil }()
		if err := out.generate(dir, "aip_sql.go.tmpl", "internal/data/aip_sql_gen.go", model); err != nil {
			return err
		}
		if err := out.generate(dir, "data_provider.go.tmpl", "internal/data/provider_gen.go", model); err != nil {
			return err
		}
	}
	for _, file := range []struct{ template, name string }{
		{"validator.go.tmpl", "internal/server/validator_gen.go"},
		{"biz_provider.go.tmpl", "internal/biz/provider_gen.go"},
		{"service_provider.go.tmpl", "internal/service/provider_gen.go"},
	} {
		if err := out.generate(dir, file.template, file.name, model); err != nil {
			return err
		}
	}
	helpers := "internal/service/crud_helpers_gen.go"
	if slices.ContainsFunc(model.PublicServices(), func(s *ServiceModel) bool { return s.IsCRUD }) {
		if err := out.boundFile(dir, helpers, "crud_helpers", model); err != nil {
			return err
		}
	} else if out.Emit == nil {
		if err := removeOwnedAdapter(out.path(helpers)); err != nil {
			return err
		}
	}
	for _, adapter := range []struct {
		name    string
		enabled bool
	}{
		{"streams", model.HasStreams()},
		{"connect", model.HasConnectRoutes()},
	} {
		name := "internal/server/" + adapter.name + "_gen.go"
		if adapter.enabled {
			if err := out.boundFile(dir, name, adapter.name, model); err != nil {
				return err
			}
		} else if out.Emit == nil {
			if err := removeOwnedAdapter(out.path(name)); err != nil {
				return err
			}
		}
	}
	if err := model.generateArchitecture(out, dir); err != nil {
		return err
	}
	var layers *crudLayers
	if out.Emit == nil && len(model.renderTables) > 0 && model.Bindings == nil {
		var err error
		layers, err = loadCRUDLayers(out.Root)
		if err != nil {
			return err
		}
	}
	for _, svc := range model.Services {
		serviceOut := out
		if spec := model.renderTables[svc.TableName]; spec != nil && spec.FullName == svc.FullName {
			serviceOut.layers = layers
		}
		if err := model.renderService(serviceOut, dir, svc); err != nil {
			return err
		}
	}
	if layers != nil {
		if err := layers.write(); err != nil {
			return err
		}
	}
	if err := model.RenderCustom(out.Root, opts.Custom); err != nil {
		return err
	}
	if opts.Connect && opts.WebDir != "" {
		// For fresh plugin output, WebDir is set only when the frontend was emitted.
		model.HasWebDist = out.Emit != nil || out.exists(filepath.Join(opts.WebDir, "index.html"))
	}
	return out.generate(dir, "server_register.go.tmpl", "internal/server/register_gen.go", model)
}

func (model *ProjectModel) renderService(out GoOutput, dir string, svc *ServiceModel) error {
	ctx := serviceRenderCtx{Project: model, Service: svc, Dialect: model.DB}
	biz, service := "biz_noncrud.go.tmpl", "service_noncrud.go.tmpl"
	if svc.IsCRUD {
		biz, service = "biz.go.tmpl", "service.go.tmpl"
		if model.Bindings == nil || model.Bindings.SQLCAlternative == "" || !out.exists("internal/data/sql/shared/"+svc.Slug+".sql") {
			if err := out.create(dir, "sql_queries.sql.tmpl", "internal/data/sql/queries/"+svc.Slug+".sql", ctx); err != nil {
				return err
			}
		}
	}
	if err := out.create(dir, biz, "internal/biz/"+svc.Slug+".go", ctx); err != nil {
		return err
	}
	if model.Bindings != nil {
		return model.adapters(out.Root, dir, svc)
	}
	if svc.IsCRUD {
		if err := out.create(dir, "data.go.tmpl", "internal/data/"+svc.Slug+".go", ctx); err != nil {
			return err
		}
		if err := out.create(dir, "data_test.go.tmpl", "internal/data/"+svc.Slug+"_test.go", ctx); err != nil {
			return err
		}
	}
	if svc.Internal {
		return nil
	}
	name := "internal/service/" + svc.Slug + ".go"
	if out.layers == nil && out.exists(name) {
		if err := syncMissingMethods(out.Root, dir, model, svc); err != nil {
			return fmt.Errorf("sync missing methods for %s: %w", svc.GoName, err)
		}
		return nil
	}
	if out.Emit != nil && out.InlineRPC != nil && (!svc.IsCRUD || svc.HasCustomMethods()) {
		// Keep the inline form for recognizing unchanged projects. The service
		// itself retains its constructor and every generated CRUD operation.
		original := GoOutput{Emit: func(file string, body []byte) error {
			out.InlineRPC(file, body)
			return nil
		}}
		if err := original.create(dir, service, name, ctx); err != nil {
			return err
		}
		base := *svc
		base.Methods = nil
		for _, method := range svc.Methods {
			if svc.IsCRUD && method.CRUDRole != "" {
				base.Methods = append(base.Methods, method)
				continue
			}
			methodCtx := methodRenderCtx{Project: model, Service: svc, Method: method}
			file := "internal/service/" + svc.Slug + "." + method.GoName + ".rpc.go"
			if err := out.generate(dir, "stub_service.go.tmpl", file, methodCtx); err != nil {
				return err
			}
		}
		ctx.Service = &base
	}
	if err := out.create(dir, service, name, ctx); err != nil {
		return err
	}
	if svc.IsCRUD {
		return out.create(dir, "service_test.go.tmpl", "internal/service/"+svc.Slug+"_test.go", ctx)
	}
	return nil
}

// RenderCustom applies project-defined templates or built-in presets to either language target.
func (model *ProjectModel) RenderCustom(root string, custom []CustomTemplate) error {
	for _, ct := range custom {
		if ct.Out == "" || (ct.TemplateDir == "" && ct.Preset == "") {
			continue
		}
		if err := ValidateCustomTemplate(ct); err != nil {
			return err
		}
		if ct.SQLC && len(model.Queries) == 0 {
			return fmt.Errorf("custom template %q requires Go sqlc generation", ct.Name)
		}
		outDir := filepath.Join(root, filepath.FromSlash(ct.Out))
		if ct.Preset != "" {
			fmt.Fprintf(os.Stderr, "[codegen] rendering built-in preset %q (%s -> %s)\n", ct.Name, ct.Preset, ct.Out)
			name, body, err := RenderPreset(ct.Preset, model)
			if err != nil {
				return fmt.Errorf("custom template %q: %w", ct.Name, err)
			}
			if err := os.MkdirAll(outDir, 0755); err != nil {
				return fmt.Errorf("custom template %q: %w", ct.Name, err)
			}
			outRoot, err := os.OpenRoot(outDir)
			if err != nil {
				return fmt.Errorf("custom template %q: %w", ct.Name, err)
			}
			err = outRoot.WriteFile(name, body, 0644)
			_ = outRoot.Close()
			if err != nil {
				return fmt.Errorf("custom template %q: %w", ct.Name, err)
			}
			continue
		}
		renderModel := model
		if ct.Data != "" {
			data, err := LoadCustomData(root, ct.Data, ct.DataSchema)
			if err != nil {
				return fmt.Errorf("custom template %q: %w", ct.Name, err)
			}
			cloned := *model
			cloned.Data = data
			renderModel = &cloned
		}
		srcDir := filepath.Join(root, filepath.FromSlash(ct.TemplateDir))
		fmt.Fprintf(os.Stderr, "[codegen] rendering custom template %q (%s -> %s)\n", ct.Name, ct.TemplateDir, ct.Out)
		if err := renderCustomDir(srcDir, outDir, renderModel, ct); err != nil {
			return fmt.Errorf("custom template %q: %w", ct.Name, err)
		}
	}
	return nil
}

func formattedGo(path string, src []byte) ([]byte, error) {
	formatted, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("gofmt %s: %w\n%s", path, err, src)
	}
	return formatted, nil
}

func writeFormattedGo(path string, src []byte) error {
	formatted, err := formattedGo(path, src)
	if err != nil {
		return err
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
	formatted, err := formattedGo(path, src)
	if err != nil {
		return false, err
	}
	return createFileIfMissing(path, formatted)
}

func createFileIfMissing(path string, content []byte) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	// A manual file may appear between template selection and publication.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if os.IsExist(err) && fileExists(path) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return false, err
	}
	fmt.Fprintf(os.Stderr, "[codegen] created %s\n", path)
	return true, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
