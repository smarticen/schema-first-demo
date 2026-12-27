package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"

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
	Resource     string
	ResourceType string
	Todo         bool
	Target       string
	Name         string
	GoModule     string
	DB           string
}

// New scaffolds a standalone project from the built-in kratos-layout v3 template.
func New(targetDir, name, goModule, dbDriver string) error {
	return NewWithOptions(NewOptions{
		TargetDir: targetDir,
		Name:      name,
		GoModule:  goModule,
		DB:        dbDriver,
	})
}

// NewWithOptions scaffolds a standalone project from either the built-in kratos-layout v3
// or a Kratos-style custom layout repository/directory (-r / -b).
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
	if opts.DB == "" {
		opts.DB = "sqlite"
	}
	switch opts.DB {
	case "sqlite", "postgres", "mysql":
	case dbNone:
		if opts.Repo == "" && !opts.SchemaOnly {
			return fmt.Errorf("the Todo starter needs SQL, use db: none in a schema-only project or provide a custom layout with -r")
		}
	default:
		return fmt.Errorf("unsupported db %q (choose sqlite, postgres, or mysql)", opts.DB)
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
			fmt.Println("  sf add pipeline frames")
		}
		fmt.Println("  sf verify")
		return nil
	}
	fmt.Printf("[%s] Created project at %s\n  cd %s\n  sf dev\n", opts.Name, target, opts.TargetDir)
	return nil
}

func renderLayout(absTarget string, opts NewOptions) error {
	data := projectTemplateData{
		Name:     opts.Name,
		Todo:     opts.Repo == "",
		Target:   opts.Target,
		GoModule: opts.GoModule,
		DB:       opts.DB,
	}

	if opts.SchemaOnly {
		if opts.Repo != "" {
			return fmt.Errorf("--schema-only cannot be combined with a custom layout")
		}
		if err := initializeSchema(absTarget, data, opts.Resource != ""); err != nil {
			return err
		}
	}
	if opts.Resource != "" {
		if opts.Repo != "" || opts.DB == dbNone {
			return fmt.Errorf("--resource requires a built-in SQL layout")
		}
		return newResourceApp(absTarget, data, opts.Resource, opts.Fields)
	}
	if opts.Fields != "" {
		return fmt.Errorf("--fields requires --resource")
	}
	if opts.SchemaOnly {
		return nil
	}
	if opts.Target == targetTypeScript && opts.Repo == "" {
		if opts.DB != "sqlite" {
			return fmt.Errorf("the TypeScript starter uses sqlite, select a custom layout with -r for %s", opts.DB)
		}
		return newTypeScriptApp(absTarget, data)
	}
	if opts.Repo != "" {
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
		if err := configureLayoutTarget(absTarget, data); err != nil {
			return err
		}
		return nil
	}

	err := templates.Walk([]string{"kratos-layout", "todo/go"}, func(rel string, raw []byte) error {
		isTmpl := strings.HasSuffix(rel, ".tmpl")
		outRel := strings.TrimSuffix(rel, ".tmpl")
		outPath := filepath.Join(absTarget, filepath.FromSlash(outRel))

		return writeTemplateFile(outPath, raw, isTmpl, data, "", outRel)
	})
	if err != nil {
		return err
	}
	if err := SyncCompileTimeProtos(absTarget, opts.GoModule); err != nil {
		return err
	}

	if opts.Target == targetFullStack {
		if err := installWebLayout(absTarget, "web", false); err != nil {
			return err
		}
	}
	return initHistory(absTarget)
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
	return templates.Walk([]string{"kratos-layout"}, func(rel string, raw []byte) error {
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
		if bound {
			switch rel {
			case "cmd/server/wire.go.tmpl", "internal/server/hooks.go.tmpl", "internal/server/grpc.go.tmpl", "internal/server/http.go.tmpl":
				return nil
			}
		}
		outRel := strings.TrimSuffix(rel, ".tmpl")
		outPath := filepath.Join(absTarget, filepath.FromSlash(outRel))
		fileData := data
		if fileExists(outPath) {
			if rel != "internal/server/hooks.go.tmpl" || !defaultTodoHooks(outPath) ||
				!fileExists(filepath.Join(apiRoot(absTarget), "todo", "v1", "todo.proto")) {
				return nil
			}
			fileData.Todo = true
		}
		if strings.HasPrefix(rel, "buf.") && strings.HasSuffix(rel, ".yaml") {
			raw = stockBufPlan(absTarget, raw)
		}
		return writeTemplateFile(outPath, raw, rel != outRel, fileData, "", outRel)
	})
}

// Only upgrade the previous untouched starter hook. A single user edit,
// including a comment, makes it application-owned.
func defaultTodoHooks(path string) bool {
	const original = "9e848ff88b39f4343236105bc97b16b12da77d654aa7a3fe829857cac000d289"
	current, err := os.ReadFile(path)
	return err == nil && fmt.Sprintf("%x", sha256.Sum256(bytes.ReplaceAll(current, []byte("\r\n"), []byte("\n")))) == original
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

	data.Todo = fileExists(filepath.Join(apiRoot(srcDir), "todo/v1/todo.proto.tmpl"))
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
		t, err := template.New(outRel).Parse(string(raw))
		if err != nil {
			return fmt.Errorf("parse template %s: %w", outRel, err)
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, data); err != nil {
			return fmt.Errorf("render template %s: %w", outRel, err)
		}
		body = bytes.ReplaceAll(buf.Bytes(), []byte("\r\n"), []byte("\n"))
	} else if oldModule != "" && oldModule != data.GoModule && isRewriteableTextFile(outRel) {
		body = []byte(strings.ReplaceAll(string(body), oldModule, data.GoModule))
	}
	if isTmpl && strings.HasSuffix(outRel, ".go") {
		formatted, err := format.Source(body)
		if err != nil {
			return fmt.Errorf("format %s: %w", outRel, err)
		}
		body = formatted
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
