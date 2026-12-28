package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/module"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A raw module can be given directly (-d contracts), or under proto/.
// Keep this separate from protoPaths, which also runs on empty destination
// directories while creating a new application.
var (
	rawModule   = protoLayout{".", "conf", "third_party"}
	protoModule = protoLayout{"proto", "proto/conf", "proto/third_party"}
)

func sourceProtoPaths(root string) protoLayout {
	layout := protoPaths(root)
	if hasCRUDModels(root) || dirExists(filepath.Join(root, layout.api)) || fileExists(filepath.Join(root, "sf.yaml")) ||
		fileExists(filepath.Join(root, "go.mod")) || fileExists(filepath.Join(root, "buf.yaml")) {
		return layout
	}
	if dirExists(filepath.Join(root, "proto")) {
		return protoModule
	}
	return rawModule
}

// In a loose import root there is no Buf module boundary. Never feed a
// dependency, generated output, or a nested project back to the API plugins.
func skipSourceDir(root, name, out string) bool {
	if name == "." {
		return false
	}
	switch name {
	case "conf", "third_party", "out":
		return true
	}
	if strings.HasPrefix(path.Base(name), ".") || path.Base(name) == "node_modules" || path.Base(name) == "vendor" {
		return true
	}
	dir := filepath.Join(root, filepath.FromSlash(name))
	return dir == out || fileExists(filepath.Join(dir, "sf.yaml")) || fileExists(filepath.Join(dir, "go.mod")) ||
		fileExists(filepath.Join(dir, "buf.yaml"))
}

func isProtoSource(root string) bool {
	for _, name := range []string{"go.mod", "sf.yaml", "buf.yaml"} {
		if fileExists(filepath.Join(root, name)) {
			return false
		}
	}
	ok, _ := hasModelInput(root)
	return ok
}

// Check both authoring roots before creating a workspace or syncing deletions.
// A fresh project has an empty API directory, possibly absent after checkout.
func hasModelInput(root string) (bool, error) {
	in := sourceProtoPaths(root)
	for _, rel := range []string{in.api, crudModels} {
		src := filepath.Join(root, rel)
		if _, err := os.Stat(src); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return false, err
		}
		found := false
		err := fs.WalkDir(os.DirFS(src), ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if (in == rawModule || in == protoModule) && skipSourceDir(src, name, "") {
					return fs.SkipDir
				}
			} else if strings.HasSuffix(name, ".proto") {
				found = true
				return fs.SkipAll
			}
			return nil
		})
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func protoSourceConfig(root, target string) *ProjectConfig {
	// Generated module names must be portable even for a directory with
	// spaces, version suffixes, or a non-ASCII name.
	abs, err := filepath.Abs(root)
	if err == nil {
		root = abs
	}
	name := strings.Join(strings.FieldsFunc(strings.ToLower(filepath.Base(root)), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), "-")
	if name == "" || module.CheckPath("example.com/"+name) != nil {
		name = "app"
	}
	cfg := &ProjectConfig{protoOnly: true, Name: name, Target: target}
	if target != targetTypeScript {
		cfg.GoModule = "example.com/" + name
		if !dirExists(filepath.Join(root, "schema", "sql")) {
			cfg.DB = dbNone
			cfg.inferredNoDB = true
		}
	}
	applyConfigDefaults(cfg)
	return cfg
}

// The stock Go bindings use paths=source_relative under api/. An explicit
// matching go_package gives us a module even if the source directory was
// renamed. Include only user inputs, never options or imported definitions.
func inferGoModule(fds *descriptorpb.FileDescriptorSet, include func(string) bool, fallback string) (string, error) {
	var selected string
	for _, file := range fds.GetFile() {
		if !include(file.GetName()) {
			continue
		}
		pkg, _, _ := strings.Cut(file.GetOptions().GetGoPackage(), ";")
		suffix := "/" + path.Join("api", path.Dir(file.GetName()))
		mod, ok := strings.CutSuffix(pkg, suffix)
		if !ok || module.CheckPath(mod) != nil {
			continue
		}
		if selected != "" && selected != mod {
			return "", fmt.Errorf("conflicting application modules %q and %q in go_package, set go_module in sf.yaml", selected, mod)
		}
		selected = mod
	}
	if selected == "" {
		return fallback, nil
	}
	return selected, nil
}

// Resolve storage before choosing a Go layout. Only the Buf workspace is
// needed to read extension options. The database-specific files follow.
func resolveModelDefaults(root string, cfg *ProjectConfig) error {
	if err := copyEmbeddedOnce("kratos-layout/buf.yaml", filepath.Join(root, "buf.yaml")); err != nil {
		return err
	}
	if err := copyEmbeddedOnce("kratos-layout/buf.lock", filepath.Join(root, "buf.lock")); err != nil {
		return err
	}
	env := buildToolEnv()
	if err := prepareModelWorkspace(root, cfg, env); err != nil {
		return err
	}
	fds, err := buildAPIDescriptors(root, env)
	if err != nil {
		return err
	}
	include := apiInputs(root)
	if cfg.protoOnly {
		cfg.GoModule, err = inferGoModule(fds, include, cfg.GoModule)
		if err != nil {
			return err
		}
		if fileExists(filepath.Join(root, "go.mod")) {
			mod, err := parseGoModModule(root)
			if err != nil {
				return err
			}
			if cfg.GoModule != mod {
				return fmt.Errorf("output uses module %q, choose a clean --out directory for %q", mod, cfg.GoModule)
			}
		}
	}
	plan, err := appGoBufPlan(root, cfg, fds)
	if err != nil {
		return err
	}
	return inferStarterStorage(root, cfg, fds, include, plan.mappings)
}

// An import root can contain a standalone file such as echo.proto with
// package echo.v1. Moving it would change its descriptor identity and break
// imports. Scope the directory convention to nested files in this layout.
// Go, TypeScript and all user-managed Buf configurations keep every other
// lint check and the source files' original import paths.
func initSourceModule(root string, cfg *ProjectConfig) error {
	config := filepath.Join(root, "buf.yaml")
	if fileExists(config) {
		return nil
	}
	api := protoPaths(root).api
	files, err := fs.Glob(os.DirFS(root), api+"/*.proto")
	if err != nil || len(files) == 0 {
		return err
	}
	plan := "kratos-layout/buf.yaml"
	if cfg.Target == targetTypeScript {
		plan = "typescript/buf.yaml"
	}
	raw, err := templates.FS.ReadFile(plan)
	if err != nil {
		return err
	}
	var doc struct {
		Version string           `yaml:"version"`
		Modules []map[string]any `yaml:"modules"`
		Other   map[string]any   `yaml:",inline"`
	}
	if err := yaml.Unmarshal(stockBufPlan(root, raw), &doc); err != nil {
		return err
	}
	for _, mod := range doc.Modules {
		if mod["path"] == api {
			lint, ok := mod["lint"].(map[string]any)
			if !ok {
				return fmt.Errorf("missing API lint settings in %s", plan)
			}
			lint["ignore_only"] = map[string][]string{"PACKAGE_DIRECTORY_MATCH": files}
		}
	}
	raw, err = yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(config, raw, 0644)
}

// Reject overlaps before creating any files. In a loose import root, local
// builds in a new subdirectory are fine but an input package is never an
// output directory. Re-running against the same generated app is supported.
func checkModelDestination(src, out string) error {
	rel, err := filepath.Rel(src, out)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	switch top {
	case ".", "schema", "proto", "api", "third_party", "conf":
		return fmt.Errorf("output directory cannot overwrite the source schema")
	}
	if sourceProtoPaths(src) == rawModule && isProtoSource(out) {
		return fmt.Errorf("output directory cannot overwrite an input package at %s", out)
	}
	return nil
}
