package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/tmplpack"
	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
)

type NewOptions struct {
	TargetDir string
	Name      string
	GoModule  string
	Template  string
	Modules   []string
	DB        string
	Vars      map[string]string
}

// New scaffolds a 100% standalone project from embedded presets/modules.
// Kept for backwards compatibility with callers passing positional args.
func New(targetDir, name, goModule, tmplName, dbDriver string) error {
	return NewWithOptions(NewOptions{
		TargetDir: targetDir,
		Name:      name,
		GoModule:  goModule,
		Template:  tmplName,
		DB:        dbDriver,
	})
}

// NewWithOptions scaffolds a standalone project from built-in presets, composable modules,
// local template directories, or Git URLs, with optional --var values.
func NewWithOptions(opts NewOptions) error {
	if opts.Name == "" {
		opts.Name = filepath.Base(opts.TargetDir)
	}
	if opts.GoModule == "" {
		opts.GoModule = "example.com/" + opts.Name
	}
	if opts.DB == "" {
		opts.DB = "sqlite"
	}
	if opts.DB != "sqlite" && opts.DB != "postgres" {
		return fmt.Errorf("unsupported db %q (choose sqlite or postgres)", opts.DB)
	}
	if opts.Template == "" && len(opts.Modules) == 0 {
		opts.Template = "fullstack"
	}

	absTarget, err := filepath.Abs(opts.TargetDir)
	if err != nil {
		return err
	}

	applied, err := tmplpack.RenderProject(templates.FS, absTarget, tmplpack.RenderOptions{
		Name:     opts.Name,
		GoModule: opts.GoModule,
		DB:       opts.DB,
		Template: opts.Template,
		Modules:  opts.Modules,
		Vars:     opts.Vars,
	})
	if err != nil {
		return err
	}

	// If user composed modules explicitly, ensure sf.yaml target flags reflect the selected modules.
	if len(opts.Modules) > 0 {
		if err := syncSFTargetsFromApplied(absTarget, opts.Name, opts.GoModule, opts.DB, applied); err != nil {
			return err
		}
	}

	cfg, err := LoadConfig(absTarget)
	if err != nil {
		return err
	}
	if cfg.Template == "go-review" {
		fmt.Printf("Created go-review at %s. Run sf verify there.\n", absTarget)
		return nil
	}
	if cfg.isReviewWorker() {
		fmt.Printf("[%s] Created review-worker at %s. Run npm ci and sf verify there.\n", cfg.Name, absTarget)
		return nil
	}
	if err := SyncPlatformProtos(absTarget, cfg); err != nil {
		return err
	}
	fmt.Printf("[%s] Created standalone project (%s, db=%s) using [%s] at %s\n",
		cfg.Name, cfg.Template, cfg.DB, strings.Join(applied, ", "), absTarget)
	return nil
}

func syncSFTargetsFromApplied(absTarget, name, goModule, db string, applied []string) error {
	hasTS := false
	hasPortal := false
	for _, a := range applied {
		if a == "module:frontend-react" {
			hasTS = true
		}
		if a == "module:docs-starlight" {
			hasPortal = true
		}
	}
	sfPath := filepath.Join(absTarget, "sf.yaml")
	var rawMap map[string]any
	if b, err := os.ReadFile(sfPath); err == nil {
		_ = yaml.Unmarshal(b, &rawMap)
	}
	if rawMap == nil {
		rawMap = map[string]any{}
	}
	rawMap["name"] = name
	rawMap["go_module"] = goModule
	rawMap["template"] = "custom"
	rawMap["db"] = db
	targets, _ := rawMap["targets"].(map[string]any)
	if targets == nil {
		targets = map[string]any{}
	}
	targets["ts"] = map[string]any{"enabled": hasTS}
	targets["portal"] = map[string]any{"enabled": hasPortal}
	rawMap["targets"] = targets

	out, err := yaml.Marshal(rawMap)
	if err != nil {
		return err
	}
	return os.WriteFile(sfPath, out, 0o644)
}

func runTemplateList() error {
	packs, err := tmplpack.ListPacks(templates.FS)
	if err != nil {
		return err
	}
	fmt.Println("Available Schema-First Templates & Modules")
	fmt.Println("------------------------------------------")
	for _, p := range packs {
		extra := ""
		if len(p.Modules) > 0 {
			extra = " [modules: " + strings.Join(p.Modules, ", ") + "]"
		}
		fmt.Printf("  %-8s %-18s %s%s (%s)\n", p.Kind, p.Name, p.Description, extra, p.Source)
	}
	fmt.Println("\nExportable generator packs: deploy (Dockerfiles, docker-compose, Kustomize K8s, deployment docs)")
	return nil
}
