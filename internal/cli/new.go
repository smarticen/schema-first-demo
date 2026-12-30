package cli

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/plugin/sfapp"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/templates"
)

// NewOptions configures `sf new`.
type NewOptions struct {
	SchemaOnly bool
	Resource   string
	Fields     string
	Target     string
	TargetDir  string
	Name       string
	GoModule   string
	DB         string
	Repo       string // Optional custom Git URL or local directory (Kratos-style -r)
	Branch     string // Optional Git branch/tag (-b)
}

type projectTemplateData struct {
	Bound bool
	sfapp.SQLCLayout
	Target    string
	Name      string
	GoModule  string
	DB        string
	Resources []*resourceSpec

	// Older -r templates may still read these keys. Custom layouts have
	// always been mutually exclusive with --resource, so both stay empty.
	Resource     string
	ResourceType string
}

// New initializes a blank Protobuf project.
func New(targetDir, name, goModule, dbDriver string) error {
	return NewWithOptions(NewOptions{
		TargetDir: targetDir,
		Name:      name,
		GoModule:  goModule,
		DB:        dbDriver,
	})
}

// NewWithOptions creates a model by default. A starter resource or custom
// layout must be requested explicitly.
func NewWithOptions(opts NewOptions) error {
	if err := validateTarget(opts.Target); err != nil {
		return err
	}
	target, err := filepath.Abs(opts.TargetDir)
	if err != nil {
		return err
	}
	if opts.Name == "" {
		opts.Name = filepath.Base(target)
	}
	if opts.GoModule == "" {
		opts.GoModule = "example.com/" + opts.Name
	}
	if opts.Resource == "" && opts.Repo == "" {
		opts.SchemaOnly = true
	} else if opts.DB == "" {
		opts.DB = "sqlite"
	}
	switch opts.DB {
	case "", "sqlite", "postgres", "mysql", dbNone:
	default:
		return fmt.Errorf("unsupported db %q (choose sqlite, postgres, mysql, or none)", opts.DB)
	}

	// Render first, including custom layouts and checksums. Publishing must
	// never overwrite user files when a project already exists here.
	stage, err := os.MkdirTemp("", "sf-new-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := renderLayout(stage, opts); err != nil {
		return err
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(target, entry.Name())
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("sf new would replace %s, use a clean directory or run sf generate in the existing project", path)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.CopyFS(target, os.DirFS(stage)); err != nil {
		return fmt.Errorf("publish project %s: %w", target, err)
	}
	if opts.SchemaOnly {
		fmt.Printf("[%s] Created model at %s\n  cd %s\n", opts.Name, target, opts.TargetDir)
		if opts.Resource == "" {
			fmt.Println("  Add resource messages in proto/model/ or API contracts in proto/api/.")
		}
		fmt.Println("  sf generate")
		return nil
	}
	fmt.Printf("[%s] Created project at %s\n  cd %s\n  sf dev\n", opts.Name, target, opts.TargetDir)
	return nil
}

func renderLayout(absTarget string, opts NewOptions) error {
	data := projectTemplateData{
		Name:     opts.Name,
		Target:   opts.Target,
		GoModule: opts.GoModule,
		DB:       opts.DB,
	}

	if opts.Fields != "" && opts.Resource == "" {
		return fmt.Errorf("--fields requires --resource")
	}
	if opts.Repo != "" {
		if opts.SchemaOnly {
			return fmt.Errorf("--schema-only cannot be combined with a custom layout")
		}
		if opts.Resource != "" {
			return fmt.Errorf("--resource requires a built-in SQL layout")
		}
		if err := scaffoldFromCustomLayout(opts.Repo, opts.Branch, absTarget, data); err != nil {
			return err
		}
		if err := initHistory(absTarget); err != nil {
			return err
		}
		if fileExists(filepath.Join(absTarget, "buf.yaml")) || dirExists(filepath.Join(absTarget, protoPaths(absTarget).deps)) {
			if err := SyncCompileTimeProtos(absTarget, opts.GoModule); err != nil {
				return err
			}
		}
		return configureLayoutTarget(absTarget, data)
	}

	if opts.SchemaOnly {
		if err := initializeSchema(absTarget, data); err != nil {
			return err
		}
		if opts.Resource == "" {
			return nil
		}
	}
	if opts.DB == dbNone {
		return fmt.Errorf("--resource requires SQL, omit --resource for a blank project")
	}
	return newResourceApp(absTarget, data, opts.Resource, opts.Fields)
}

// Only initialize checksums for a freshly scaffolded starter migration.
func initHistory(root string) error {
	dir := migrationDir(root)
	if fileExists(filepath.Join(dir, "atlas.sum")) || !dirExists(dir) {
		return nil
	}
	files, err := fs.Glob(os.DirFS(dir), "*.sql")
	if err != nil || len(files) == 0 {
		return err
	}
	_, err = atlas("", "migrate", "hash", "--dir", migrationURL(dir))
	return err
}

// BootstrapSkeleton creates any missing core kratos-layout skeleton files without overwriting existing ones.
func BootstrapSkeleton(absTarget string, cfg *ProjectConfig) error {
	return bootstrapSkeleton(absTarget, cfg, true)
}

func bootstrapSkeleton(absTarget string, cfg *ProjectConfig, includeHooks bool) error {
	data := projectTemplateData{
		Name:     cfg.Name,
		Target:   cfg.Target,
		GoModule: cfg.GoModule,
		DB:       cfg.DB,
	}
	bound := fileExists(filepath.Join(absTarget, "schema", "bindings", "app.yaml"))
	data.Bound = bound
	data.SQLCLayout = cfg.sqlInputs
	return templates.Walk("kratos-layout", func(rel string, raw []byte) error {
		// These files belong to the model, or are supplied by the project owner.
		if rel == "sf.yaml.tmpl" || strings.HasPrefix(rel, "proto/") || strings.HasPrefix(rel, ".claude/") {
			return nil
		}
		if !includeHooks && (rel == "internal/server/hooks.go.tmpl" || rel == "README.md.tmpl") {
			return nil
		}
		if cfg.DB == dbNone && strings.HasPrefix(rel, "internal/data/") {
			return nil
		}
		outRel := strings.TrimSuffix(rel, ".tmpl")
		if bound && sfgo.BoundLayout(outRel) {
			return nil
		}
		outPath := filepath.Join(absTarget, filepath.FromSlash(outRel))
		if fileExists(outPath) {
			return nil
		}
		if strings.HasPrefix(rel, "buf.") && strings.HasSuffix(rel, ".yaml") {
			raw = stockBufPlan(absTarget, raw)
		}
		return writeTemplateFile(outPath, raw, rel != outRel, data, "", outRel)
	})
}

func isGitRepoURL(s string) bool {
	return strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "ssh://") ||
		strings.HasPrefix(s, "git@") ||
		strings.HasSuffix(s, ".git")
}

func scaffoldFromCustomLayout(repo, branch, absTarget string, data projectTemplateData) error {
	srcDir := repo
	if isGitRepoURL(repo) {
		tmp, err := os.MkdirTemp("", "sf-layout-*")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		args := []string{"clone", "--depth", "1"}
		if branch != "" {
			args = append(args, "-b", branch)
		}
		args = append(args, repo, tmp)
		cmd := exec.Command("git", args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git clone layout %s: %w\n%s", repo, err, string(out))
		}
		srcDir = tmp
	} else {
		absSrc, err := filepath.Abs(repo)
		if err != nil {
			return err
		}
		if !dirExists(absSrc) {
			return fmt.Errorf("custom layout directory not found: %s", absSrc)
		}
		srcDir = absSrc
	}

	if data.Target == "" && fileExists(filepath.Join(srcDir, tsPlan)) {
		data.Target = targetTypeScript
		if fileExists(filepath.Join(srcDir, "go.mod.tmpl")) || fileExists(filepath.Join(srcDir, "go.mod")) {
			data.Target = targetFullStack
		}
	}
	oldModule, _ := parseGoModModule(srcDir)
	return filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == ".build" {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		isTmpl := strings.HasSuffix(relSlash, ".tmpl")
		outRel := strings.TrimSuffix(relSlash, ".tmpl")
		outPath := filepath.Join(absTarget, filepath.FromSlash(outRel))
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return writeTemplateFile(outPath, raw, isTmpl, data, oldModule, outRel)
	})
}

func writeTemplateFile(outPath string, raw []byte, isTmpl bool, data projectTemplateData, oldModule, outRel string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	body := raw
	if isTmpl {
		var err error
		body, err = sfgo.RenderLayoutFile(outRel, raw, data)
		if err != nil {
			return err
		}
	} else if oldModule != "" && oldModule != data.GoModule && isRewriteableTextFile(outRel) {
		body = []byte(strings.ReplaceAll(string(body), oldModule, data.GoModule))
	}
	return os.WriteFile(outPath, body, 0o644)
}

func isRewriteableTextFile(name string) bool {
	if filepath.Base(name) == "go.mod" || filepath.Base(name) == "Makefile" || filepath.Base(name) == "sf.yaml" {
		return true
	}
	switch filepath.Ext(name) {
	case ".go", ".proto", ".yaml", ".yml", ".md", ".hcl":
		return true
	}
	return false
}
