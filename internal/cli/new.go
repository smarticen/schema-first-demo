package cli

import (
	"bytes"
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
	TargetDir string
	Name      string
	GoModule  string
	DB        string
	Repo      string // Optional custom Git URL or local directory (Kratos-style -r)
	Branch    string // Optional Git branch/tag (-b)
}

type projectTemplateData struct {
	Name     string
	GoModule string
	DB       string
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
	if opts.Name == "" {
		opts.Name = filepath.Base(opts.TargetDir)
	}
	if opts.GoModule == "" {
		opts.GoModule = "example.com/" + opts.Name
	}
	if opts.DB == "" {
		opts.DB = "sqlite"
	}
	switch opts.DB {
	case "sqlite", "postgres", "mysql":
	default:
		return fmt.Errorf("unsupported db %q (choose sqlite, postgres, or mysql)", opts.DB)
	}

	absTarget, err := filepath.Abs(opts.TargetDir)
	if err != nil {
		return err
	}
	data := projectTemplateData{
		Name:     opts.Name,
		GoModule: opts.GoModule,
		DB:       opts.DB,
	}

	if opts.Repo != "" {
		if err := scaffoldFromCustomLayout(opts.Repo, opts.Branch, absTarget, data); err != nil {
			return err
		}
		if err := initHistory(absTarget); err != nil {
			return err
		}
		if fileExists(filepath.Join(absTarget, "buf.yaml")) || dirExists(filepath.Join(absTarget, "third_party")) {
			if err := SyncCompileTimeProtos(absTarget, opts.GoModule); err != nil {
				return err
			}
		}
		if !fileExists(filepath.Join(absTarget, "sf.yaml")) {
			sfCfg := fmt.Sprintf("name: %s\ngo_module: %s\ndb: %s\ncodegen:\n  template_dir: .sf/templates\n", opts.Name, opts.GoModule, opts.DB)
			if err := os.WriteFile(filepath.Join(absTarget, "sf.yaml"), []byte(sfCfg), 0o644); err != nil {
				return err
			}
		}
		fmt.Printf("[%s] Created project from custom layout %q (db=%s) at %s\n", opts.Name, opts.Repo, opts.DB, absTarget)
		fmt.Printf("Next steps:\n  cd %s\n  sf generate\n  sf verify\n", opts.TargetDir)
		return nil
	}

	const root = "kratos-layout"
	err = fs.WalkDir(templates.FS, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, root+"/")
		isTmpl := strings.HasSuffix(rel, ".tmpl")
		outRel := strings.TrimSuffix(rel, ".tmpl")
		outPath := filepath.Join(absTarget, filepath.FromSlash(outRel))

		raw, err := fs.ReadFile(templates.FS, p)
		if err != nil {
			return err
		}
		return writeTemplateFile(outPath, raw, isTmpl, data, "", outRel)
	})
	if err != nil {
		return err
	}
	if err := SyncCompileTimeProtos(absTarget, opts.GoModule); err != nil {
		return err
	}

	if err := initHistory(absTarget); err != nil {
		return err
	}
	fmt.Printf("[%s] Created kratos-layout v3 project (db=%s) at %s\n", opts.Name, opts.DB, absTarget)
	fmt.Printf("Next steps:\n  cd %s\n  sf generate\n  sf verify\n", opts.TargetDir)
	return nil
}

// Only initialize checksums for a freshly scaffolded starter migration.
func initHistory(root string) error {
	dir := migrationDir(root)
	if !fileExists(filepath.Join(dir, "001_create_todos.sql")) || fileExists(filepath.Join(dir, "atlas.sum")) {
		return nil
	}
	_, err := atlas("", "migrate", "hash", "--dir", migrationURL(dir))
	return err
}

// skeletonFiles lists core runtime/layout files bootstrapped on demand for schema-only projects.
// Starter todo.* files are intentionally excluded so schema-only projects only contain their own schemas.
var skeletonFiles = []string{
	"go.mod.tmpl",
	"buf.yaml",
	"buf.lock",
	"buf.gen.yaml",
	"buf.gen.config.yaml",
	"Makefile.tmpl",
	"Dockerfile.tmpl",
	".gitignore",
	".gitattributes",
	"AGENTS.md.tmpl",
	"CLAUDE.md.tmpl",
	".cursor/rules/sf-quality.mdc.tmpl",
	".golangci.yml.tmpl",
	".jscpd.json.tmpl",
	".gitleaks.toml",
	"lefthook.yml.tmpl",
	"sgconfig.yml",
	".sf/rules/go-quality.yml",
	"configs/config.yaml.tmpl",
	"cmd/server/main.go.tmpl",
	"cmd/server/wire.go.tmpl",
	"internal/server/server.go.tmpl",
	"internal/server/hooks.go.tmpl",
	"internal/server/http.go.tmpl",
	"internal/server/grpc.go.tmpl",
	"internal/biz/biz.go.tmpl",
	"internal/data/data.go.tmpl",
	"internal/data/data_test.go.tmpl",
	"internal/data/sql/atlas.hcl.tmpl",
	"internal/data/sql/sqlc.yaml.tmpl",
}

// BootstrapSkeleton creates any missing core kratos-layout skeleton files without overwriting existing ones.
func BootstrapSkeleton(absTarget string, cfg *ProjectConfig) error {
	data := projectTemplateData{
		Name:     cfg.Name,
		GoModule: cfg.GoModule,
		DB:       cfg.DB,
	}
	bound := fileExists(filepath.Join(absTarget, "schema", "bindings", "app.yaml"))
	for _, rel := range skeletonFiles {
		if bound {
			switch rel {
			case "cmd/server/wire.go.tmpl", "internal/server/hooks.go.tmpl", "internal/server/grpc.go.tmpl", "internal/server/http.go.tmpl":
				continue
			}
		}
		isTmpl := strings.HasSuffix(rel, ".tmpl")
		outRel := strings.TrimSuffix(rel, ".tmpl")
		outPath := filepath.Join(absTarget, filepath.FromSlash(outRel))
		if fileExists(outPath) {
			continue
		}
		raw, err := fs.ReadFile(templates.FS, "kratos-layout/"+rel)
		if err != nil {
			return fmt.Errorf("read skeleton %s: %w", rel, err)
		}
		if err := writeTemplateFile(outPath, raw, isTmpl, data, "", outRel); err != nil {
			return err
		}
	}
	return nil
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

	oldModule, _ := parseGoModModule(srcDir)
	return filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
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
