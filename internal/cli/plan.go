package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"

	"github.com/spf13/cobra"
)

const planVersion = 1

type projectPlan struct {
	Version      int                  `json:"version"`
	Name         string               `json:"name"`
	Target       string               `json:"target"`
	Runtime      backend.Runtime      `json:"runtime"`
	DB           string               `json:"db"`
	GoModule     string               `json:"go_module,omitempty"`
	Application  string               `json:"application,omitempty"`
	RPCs         []codegen.RPCPlan    `json:"rpcs"`
	Capabilities []backend.Capability `json:"capabilities"`
	Presets      []configuredPreset   `json:"presets"`
}

type configuredPreset struct {
	Name   string `json:"name"`
	Preset string `json:"preset"`
	Out    string `json:"out"`
	SQLC   bool   `json:"sqlc"`
}

func newPlanCmd() *cobra.Command {
	var dir, target, db, format string
	var presets bool
	cmd := &cobra.Command{
		Use: "plan", Args: cobra.NoArgs,
		Short: "Inspect server RPCs, generated capabilities and application obligations",
		Long: `Compile Protobuf inputs in a temporary workspace and inspect the built-in
generation plan. This does not run migrations, invoke custom plugins, render
the application or check implementations. Use --presets for the built-in
template catalog without a project or Buf.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if format != "text" && format != "json" {
				return fmt.Errorf("unsupported format %q (choose text or json)", format)
			}
			w := cmd.OutOrStdout()
			if presets {
				return writePresetCatalog(w, format)
			}
			plan, err := inspectProject(dir, target, db, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if format == "json" {
				return writePlanJSON(w, plan)
			}
			return plan.writeText(w)
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", ".", "application or Protobuf source directory")
	schemaTargetFlag(cmd, &target, &db)
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	cmd.Flags().BoolVar(&presets, "presets", false, "list built-in template presets instead of inspecting a project")
	return cmd
}

func writePlanJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func writePresetCatalog(w io.Writer, format string) error {
	presets := codegen.Presets()
	if format == "json" {
		return writePlanJSON(w, struct {
			Version int                  `json:"version"`
			Presets []codegen.PresetInfo `json:"presets"`
		}{planVersion, presets})
	}
	var out strings.Builder
	for _, p := range presets {
		fmt.Fprintf(&out, "%s -> %s  (requires_data=%t requires_sqlc=%t project_only=%t)\n  %s\n",
			p.Name, p.Output, p.RequiresData, p.RequiresSQLC, p.ProjectOnly, p.Description)
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func (p *projectPlan) writeText(w io.Writer) error {
	var out strings.Builder
	fmt.Fprintf(&out, "%s  target=%s runtime=%s db=%s", p.Name, p.Target, p.Runtime, p.DB)
	if p.GoModule != "" {
		fmt.Fprintf(&out, " go_module=%s", p.GoModule)
	}
	if p.Application != "" {
		fmt.Fprintf(&out, " application=%s", p.Application)
	}
	fmt.Fprintf(&out, "\n\nPublic server RPCs (%d)\n", len(p.RPCs))
	for _, rpc := range p.RPCs {
		in, output := rpc.Input, rpc.Output
		if rpc.ClientStream {
			in = "stream " + in
		}
		if rpc.ServerStream {
			output = "stream " + output
		}
		fmt.Fprintf(&out, "  [%s] %s  %s -> %s", rpc.Handler, rpc.RPC, in, output)
		if rpc.Transaction != "" {
			fmt.Fprintf(&out, " transaction=%s transaction_wrapped=%t", rpc.Transaction, rpc.TransactionWrapped)
		}
		out.WriteByte('\n')
	}
	if slices.ContainsFunc(p.RPCs, func(r codegen.RPCPlan) bool { return r.Handler == "application" }) {
		out.WriteString("  application = implement the handler in application code\n")
	}
	fmt.Fprintf(&out, "\nCapabilities (%d)\n", len(p.Capabilities))
	for _, c := range p.Capabilities {
		fmt.Fprintf(&out, "  [%s] %s %s — %s\n", c.Support, c.Subject, c.Feature, c.Detail)
	}
	fmt.Fprintf(&out, "\nConfigured presets (%d)\n", len(p.Presets))
	for _, p := range p.Presets {
		fmt.Fprintf(&out, "  %s  preset=%s out=%s sqlc=%t\n", p.Name, p.Preset, p.Out, p.SQLC)
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func inspectProject(dir, target, db string, diagnostics io.Writer) (*projectPlan, error) {
	src, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	cfg, err := loadBuildConfig(src, target, db)
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "sf-plan-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	if err := stagePlanInputs(src, work, cfg); err != nil {
		return nil, err
	}
	var run modelRunner = func(dir string, env []string, name string, args ...string) error {
		log, err := runCmdOutput(dir, env, name, args...)
		if _, writeErr := io.WriteString(diagnostics, log); writeErr != nil && err == nil {
			return writeErr
		}
		if err != nil {
			return fmt.Errorf("%s %s: %w", name, args[0], err)
		}
		return nil
	}
	env := buildToolEnv()
	if err := run.prepareModelWorkspace(work, cfg, env); err != nil {
		return nil, err
	}
	snap, err := run.compileSnapshot(work, env, filepath.Join(work, "api.binpb"))
	if err != nil {
		return nil, err
	}
	include := apiInputs(work)
	if cfg.protoOnly && cfg.plan().GoModule() {
		cfg.GoModule, err = inferGoModule(snap.set, include, cfg.GoModule)
		if err != nil {
			return nil, err
		}
	}
	if cfg.inferredNoDB {
		goPlan, err := appGoBufPlan(work, cfg, snap.set)
		if err != nil {
			return nil, err
		}
		resources, err := starterResources(cfg, snap.set, include, goPlan.mappings)
		if err != nil {
			return nil, err
		}
		if len(resources) != 0 {
			cfg.DB = "sqlite"
		}
	}
	app, err := prepareApplication(work, cfg, snap.set)
	if err != nil {
		return nil, err
	}
	return app.describe(cfg)
}

func (app *applicationPlan) describe(cfg *ProjectConfig) (*projectPlan, error) {
	p := &projectPlan{
		Version: planVersion, Name: cfg.Name, Target: cfg.Target, Runtime: app.target.Runtime, DB: cfg.DB,
		Capabilities: append([]backend.Capability{}, app.target.Capabilities(app.Arch)...),
		Presets:      []configuredPreset{},
	}
	if goApp := app.goApp; goApp != nil {
		if err := goApp.ValidateGeneration(); err != nil {
			return nil, err
		}
		p.GoModule, p.Application, p.RPCs = cfg.GoModule, goApp.ApplicationName, goApp.PublicRPCs()
		if adapters := goApp.PipelineAdapters(); len(adapters) != 0 {
			p.Capabilities = append(p.Capabilities, adapters...)
			backend.SortCapabilities(p.Capabilities)
		}
		for _, ct := range cfg.Codegen.Custom {
			if ct.SQLC && !goApp.SQLC {
				return nil, fmt.Errorf("custom template %q requires bindings.sqlc and fresh sqlc output", ct.Name)
			}
			if ct.Preset != "" {
				p.Presets = append(p.Presets, configuredPreset{ct.Name, ct.Preset, ct.Out, ct.SQLC})
			}
		}
	} else {
		var err error
		p.RPCs, err = app.services.NodeRPCs(app.Application)
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(p.RPCs, func(a, b codegen.RPCPlan) int { return strings.Compare(a.RPC, b.RPC) })
	return p, nil
}

// Stage only compiler inputs. In particular, materializeSchemaDir also writes
// an application skeleton and may initialize migrations. Neither belongs in a
// read-only inspection. Existing applications already own their expanded API,
// built-in option files and Buf configuration.
func stagePlanInputs(src, work string, cfg *ProjectConfig) error {
	ok, err := hasModelInput(src)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("empty model in %s: add a .proto file under proto/model/ or proto/api/", src)
	}
	schema := isSchemaOnlyDir(src)
	if schema {
		if err := syncModelInputs(src, work); err != nil {
			return err
		}
		if cfg.protoOnly {
			if err := initSourceModule(work, cfg); err != nil {
				return err
			}
		}
	} else {
		for _, rel := range []string{standardProto.api, standardProto.deps, standardProto.conf, crudModels} {
			if dirExists(filepath.Join(src, rel)) {
				manifest := ".sf/plan-" + filepath.Base(rel) + ".json"
				if err := syncProtoTree(filepath.Join(src, rel), work, rel, manifest); err != nil {
					return err
				}
			}
		}
		for _, rel := range []string{"buf.yaml", "buf.lock", "buf.gen.yaml", modelConfig, crudContracts, schemaAPIInputs} {
			if err := copyPlanFile(src, work, rel); err != nil {
				return err
			}
		}
	}
	if cfg.plan().GoModule() {
		if err := copyPlanFile(src, work, "schema/bindings/app.yaml"); err != nil {
			return err
		}
		for _, rel := range []string{"buf.yaml", "buf.lock", "buf.gen.yaml"} {
			if err := copyEmbeddedOnce("kratos-layout/"+rel, filepath.Join(work, rel)); err != nil {
				return err
			}
		}
	}
	if hasCRUDModels(work) {
		// Copy only contract overrides. A project-supplied generation plan can
		// execute arbitrary programs, so always use the built-in CRUD plugin.
		dir := filepath.Join(cfg.Codegen.TemplateDir, "proto")
		for _, base := range []string{"resource.proto", "resource_error.proto", "roles.proto", "buf.model.yaml"} {
			for _, suffix := range []string{".tmpl", ".partial"} {
				if err := copyPlanFile(src, work, filepath.Join(dir, base+suffix)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func copyPlanFile(src, work, rel string) error {
	raw, err := os.ReadFile(filepath.Join(src, rel))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	dst := filepath.Join(work, rel)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return os.WriteFile(dst, raw, 0644)
}
