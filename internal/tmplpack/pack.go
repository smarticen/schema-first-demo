// Package tmplpack provides composable, extensible project layout and generator
// template resolution supporting built-in presets/modules, local directories,
// user home packs (~/.sf/templates), Git URLs, custom delimiters, and overrides.
package tmplpack

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"go.yaml.in/yaml/v3"
)

type Manifest struct {
	APIVersion  string    `yaml:"apiVersion"`
	Name        string    `yaml:"name"`
	Description string    `yaml:"description"`
	Kind        string    `yaml:"kind"` // "preset" | "module" | "custom"
	Extends     string    `yaml:"extends"`
	Modules     []string  `yaml:"modules"`
	Delims      [2]string `yaml:"delims"`
	Variables   []VarSpec `yaml:"variables"`
}

type VarSpec struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Default     string `yaml:"default"`
}

type PackInfo struct {
	Name        string
	Kind        string
	Description string
	Modules     []string
	Source      string
}

type RenderOptions struct {
	Name     string
	GoModule string
	DB       string
	Template string
	Modules  []string
	Vars     map[string]string
}

type TemplateData struct {
	Name     string
	GoModule string
	DB       string
	Template string
	Modules  []string
	Vars     map[string]string
}

// FuncMap provides common string helpers available to all layout and custom templates.
func FuncMap() template.FuncMap {
	return template.FuncMap{
		"upper":      strings.ToUpper,
		"lower":      strings.ToLower,
		"replace":    strings.ReplaceAll,
		"trimSuffix": strings.TrimSuffix,
		"trimPrefix": strings.TrimPrefix,
		"join":       strings.Join,
		"quote":      func(s string) string { return fmt.Sprintf("%q", s) },
		"default": func(def, val string) string {
			if val == "" {
				return def
			}
			return val
		},
	}
}

func isGitURL(s string) bool {
	return strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "git@") ||
		strings.HasSuffix(s, ".git")
}

func isLocalPath(s string) bool {
	if s == "" || isGitURL(s) {
		return false
	}
	if strings.HasPrefix(s, ".") || filepath.IsAbs(s) || strings.ContainsAny(s, `/\`) {
		return true
	}
	st, err := os.Stat(s)
	return err == nil && st.IsDir()
}

func userTemplatesDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".sf", "templates")
}

func readManifest(src fs.FS, manifestPath string) (*Manifest, error) {
	raw, err := fs.ReadFile(src, manifestPath)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := yaml.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", manifestPath, err)
	}
	return &m, nil
}

// ListPacks enumerates all built-in presets, composable modules, and user-home packs.
func ListPacks(embedded fs.FS) ([]PackInfo, error) {
	var packs []PackInfo
	for _, group := range []struct {
		dir  string
		kind string
	}{
		{"presets", "preset"},
		{"modules", "module"},
	} {
		entries, err := fs.ReadDir(embedded, group.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			info := PackInfo{Name: e.Name(), Kind: group.kind, Source: "builtin"}
			if m, err := readManifest(embedded, group.dir+"/"+e.Name()+"/template.yaml"); err == nil {
				if m.Name != "" {
					info.Name = m.Name
				}
				info.Description = m.Description
				info.Modules = m.Modules
			}
			packs = append(packs, info)
		}
	}
	if userDir := userTemplatesDir(); userDir != "" {
		if entries, err := os.ReadDir(userDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				info := PackInfo{Name: e.Name(), Kind: "custom", Source: filepath.Join(userDir, e.Name())}
				if raw, err := os.ReadFile(filepath.Join(userDir, e.Name(), "template.yaml")); err == nil {
					var m Manifest
					if yaml.Unmarshal(raw, &m) == nil {
						if m.Kind != "" {
							info.Kind = m.Kind
						}
						info.Description = m.Description
						info.Modules = m.Modules
					}
				}
				packs = append(packs, info)
			}
		}
	}
	sort.Slice(packs, func(i, j int) bool {
		if packs[i].Kind != packs[j].Kind {
			return packs[i].Kind < packs[j].Kind
		}
		return packs[i].Name < packs[j].Name
	})
	return packs, nil
}

// RenderProject renders a preset, custom local/git pack, or explicit module composition into targetDir.
func RenderProject(embedded fs.FS, targetDir string, opts RenderOptions) ([]string, error) {
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, err
	}
	vars := map[string]string{}
	for k, v := range opts.Vars {
		vars[k] = v
	}
	data := &TemplateData{
		Name:     opts.Name,
		GoModule: opts.GoModule,
		DB:       opts.DB,
		Template: opts.Template,
		Modules:  append([]string(nil), opts.Modules...),
		Vars:     vars,
	}

	var applied []string
	if len(opts.Modules) > 0 {
		if opts.Template == "" {
			data.Template = "custom"
		}
		for _, mod := range opts.Modules {
			mod = strings.TrimSpace(mod)
			if mod == "" {
				continue
			}
			if err := applyNamedPack(embedded, mod, absTarget, data, &applied, map[string]bool{}); err != nil {
				return nil, err
			}
		}
		return applied, nil
	}

	tmplRef := opts.Template
	if tmplRef == "" {
		tmplRef = "fullstack"
		data.Template = tmplRef
	}
	if err := applyNamedPack(embedded, tmplRef, absTarget, data, &applied, map[string]bool{}); err != nil {
		return nil, err
	}
	return applied, nil
}

func applyNamedPack(embedded fs.FS, ref, absTarget string, data *TemplateData, applied *[]string, seen map[string]bool) error {
	if ref == "" || seen[ref] {
		return nil
	}
	seen[ref] = true

	// 1. Remote Git URL
	if isGitURL(ref) {
		tmpDir, err := os.MkdirTemp("", "sf-tmpl-*")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()
		cmd := exec.Command("git", "clone", "--depth", "1", ref, tmpDir)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git clone template %s: %w\n%s", ref, err, string(out))
		}
		return applyDiskPack(embedded, tmpDir, absTarget, data, applied, seen)
	}

	// 2. Explicit local filesystem directory
	if isLocalPath(ref) {
		absPack, err := filepath.Abs(ref)
		if err != nil {
			return err
		}
		return applyDiskPack(embedded, absPack, absTarget, data, applied, seen)
	}

	// 3. User home directory ~/.sf/templates/<ref>
	if userDir := userTemplatesDir(); userDir != "" {
		candidate := filepath.Join(userDir, ref)
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return applyDiskPack(embedded, candidate, absTarget, data, applied, seen)
		}
	}

	// 4. Built-in preset
	if presetManifest, err := readManifest(embedded, "presets/"+ref+"/template.yaml"); err == nil {
		if err := applyManifestDeps(embedded, presetManifest, absTarget, data, applied, seen); err != nil {
			return err
		}
		*applied = append(*applied, "preset:"+ref)
		return RenderTree(embedded, "presets/"+ref, absTarget, data, presetManifest.Delims, true)
	}

	// 5. Built-in module
	if modManifest, err := readManifest(embedded, "modules/"+ref+"/template.yaml"); err == nil {
		if err := applyManifestDeps(embedded, modManifest, absTarget, data, applied, seen); err != nil {
			return err
		}
		*applied = append(*applied, "module:"+ref)
		return RenderTree(embedded, "modules/"+ref, absTarget, data, modManifest.Delims, true)
	}

	return fmt.Errorf("unknown template or module %q (run `sf template list` to inspect built-ins)", ref)
}

func applyDiskPack(embedded fs.FS, packDir, absTarget string, data *TemplateData, applied *[]string, seen map[string]bool) error {
	var delims [2]string
	if raw, err := os.ReadFile(filepath.Join(packDir, "template.yaml")); err == nil {
		var m Manifest
		if err := yaml.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("parse %s/template.yaml: %w", packDir, err)
		}
		delims = m.Delims
		if err := applyManifestDeps(embedded, &m, absTarget, data, applied, seen); err != nil {
			return err
		}
	}
	*applied = append(*applied, "local:"+filepath.Base(packDir))
	return RenderTree(os.DirFS(packDir), ".", absTarget, data, delims, true)
}

func applyManifestDeps(embedded fs.FS, m *Manifest, absTarget string, data *TemplateData, applied *[]string, seen map[string]bool) error {
	for _, v := range m.Variables {
		if _, ok := data.Vars[v.Name]; !ok && v.Default != "" {
			data.Vars[v.Name] = v.Default
		}
	}
	if m.Extends != "" {
		if err := applyNamedPack(embedded, m.Extends, absTarget, data, applied, seen); err != nil {
			return err
		}
	}
	for _, mod := range m.Modules {
		if err := applyNamedPack(embedded, mod, absTarget, data, applied, seen); err != nil {
			return err
		}
	}
	return nil
}

// RenderTree walks root in src and writes rendered .tmpl files (or verbatim non-.tmpl files) into dstDir.
// template.yaml and .git/ directories are automatically skipped.
func RenderTree(src fs.FS, root, dstDir string, data any, delims [2]string, overwrite bool) error {
	if delims[0] == "" || delims[1] == "" {
		delims = [2]string{"{{", "}}"}
	}
	return fs.WalkDir(src, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		rel := p
		if root != "." {
			rel = strings.TrimPrefix(p, root+"/")
		}
		if rel == "template.yaml" {
			return nil
		}
		isTmpl := strings.HasSuffix(rel, ".tmpl")
		outRel := strings.TrimSuffix(rel, ".tmpl")
		outPath := filepath.Join(dstDir, filepath.FromSlash(outRel))
		if !overwrite {
			if _, err := os.Stat(outPath); err == nil {
				return nil
			}
		}
		raw, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if !isTmpl {
			return os.WriteFile(outPath, raw, 0o644)
		}
		tmpl, err := template.New(outRel).Delims(delims[0], delims[1]).Funcs(FuncMap()).Parse(string(raw))
		if err != nil {
			return fmt.Errorf("parse template %s: %w", p, err)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			return fmt.Errorf("render template %s: %w", p, err)
		}
		body := buf.Bytes()
		if root == "modules/backend-go" && strings.HasSuffix(outRel, ".go") {
			body, err = format.Source(body)
			if err != nil {
				return fmt.Errorf("format %s: %w", p, err)
			}
		}
		return os.WriteFile(outPath, body, 0o644)
	})
}

// InitPack scaffolds a starter custom template pack directory with template.yaml.
func InitPack(targetDir, name string) error {
	if name == "" {
		name = filepath.Base(targetDir)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	manifest := fmt.Sprintf(`apiVersion: sf/v1
name: %s
description: Custom Schema-First layout template extending api-only
kind: custom
extends: api-only
variables:
  - name: owner
    description: Owning team name
    default: platform-team
`, name)
	if err := os.WriteFile(filepath.Join(targetDir, "template.yaml"), []byte(manifest), 0o644); err != nil {
		return err
	}
	readme := "# {{.Name}}\n\nOwner: {{index .Vars \"owner\"}}\nGo Module: {{.GoModule}}\n"
	return os.WriteFile(filepath.Join(targetDir, "OWNERS.md.tmpl"), []byte(readme), 0o644)
}

// ExportPack extracts a built-in preset, module, or deploy templates directory into outDir for customization.
func ExportPack(embedded fs.FS, target, outDir string) error {
	var srcRoot string
	switch target {
	case "deploy", "snippets":
		srcRoot = target
	default:
		for _, candidate := range []string{"presets/" + target, "modules/" + target} {
			if _, err := fs.Stat(embedded, candidate); err == nil {
				srcRoot = candidate
				break
			}
		}
	}
	if srcRoot == "" {
		return fmt.Errorf("cannot export unknown built-in pack %q (try: snippets, deploy, fullstack, api-only, base, backend-go, frontend-react, docs-starlight, docs-scalar)", target)
	}
	return fs.WalkDir(embedded, srcRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, srcRoot+"/")
		dst := filepath.Join(outDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		raw, err := fs.ReadFile(embedded, p)
		if err != nil {
			return err
		}
		if target == "snippets" {
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if err != nil {
				return err
			}
			if _, err = f.Write(raw); err != nil {
				_ = f.Close()
				return err
			}
			return f.Close()
		}
		return os.WriteFile(dst, raw, 0o644)
	})
}
