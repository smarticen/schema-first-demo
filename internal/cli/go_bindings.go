package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const bindingManifest = ".sf/go-bindings.json"

// Buf does not remove a .pb.go file when its plugin stops emitting it.
// Stage application bindings until all plans succeed. Buf's --clean would
// also erase hand-written Go files and, in legacy layouts, the input protos.
func generateGoBindings(root string, env []string, apiPlan string, imports map[string]bool) error {
	work, err := os.MkdirTemp(filepath.Join(root, ".sf"), "bindings-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	stage := filepath.Join(work, "out")
	if err := os.Mkdir(stage, 0755); err != nil {
		return err
	}
	// Option and configuration bindings use dedicated plans. Passing all
	// three modules to API-wide plugins could replace OpenAPI with an empty file.
	for _, plan := range []string{apiPlan, "buf.gen.options.yaml", "buf.gen.config.yaml"} {
		if !filepath.IsAbs(plan) {
			plan = filepath.Join(root, plan)
		}
		raw, err := os.ReadFile(plan)
		if os.IsNotExist(err) && plan != apiPlan {
			continue
		}
		if err != nil {
			return err
		}
		// Redirect only the Go output trees. Preserve custom plugins with
		// other destinations, including paths outside the application.
		var config map[string]any
		if err := yaml.Unmarshal(raw, &config); err != nil {
			return fmt.Errorf("parse %s: %w", plan, err)
		}
		if imports != nil && filepath.Base(plan) == "buf.gen.options.yaml" {
			inputs, _ := config["inputs"].([]any)
			inputs = slices.DeleteFunc(inputs, func(input any) bool {
				src, _ := input.(map[string]any)
				dir, _ := src["directory"].(string)
				paths, _ := src["paths"].([]any)
				if dir == "" || len(paths) == 0 {
					return false
				}
				paths = slices.DeleteFunc(paths, func(v any) bool {
					name, ok := v.(string)
					return ok && !imports[strings.TrimPrefix(name, dir+"/")]
				})
				src["paths"] = paths
				return len(paths) == 0
			})
			if len(inputs) == 0 {
				continue
			}
			config["inputs"] = inputs
		}
		plugins, _ := config["plugins"].([]any)
		for _, item := range plugins {
			p, _ := item.(map[string]any)
			out, _ := p["out"].(string)
			switch filepath.Clean(out) {
			case "api", "internal", filepath.Join("internal", "conf"):
				p["out"] = filepath.ToSlash(filepath.Join(stage, out))
			}
		}
		// Pass the stage location to Buf without touching the user's plan.
		data, err := json.Marshal(config)
		if err != nil {
			return err
		}
		// Use a file for large M-mapping lists and keep plugin options
		// outside process listings and command diagnostics.
		template := filepath.Join(work, filepath.Base(plan))
		if err := os.WriteFile(template, data, 0600); err != nil {
			return err
		}
		if err := runCmd(root, env, "buf", "generate", "--template", template); err != nil {
			return err
		}
	}
	return syncGoBindings(root, stage)
}

func managedBinding(name string, body []byte) bool {
	if !fs.ValidPath(name) || !strings.HasSuffix(name, ".pb.go") ||
		(!strings.HasPrefix(name, "api/") && !strings.HasPrefix(name, "internal/conf/")) {
		return false
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, body, parser.PackageClauseOnly|parser.ParseComments)
	return err == nil && ast.IsGenerated(file)
}

func bindingDigest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Deletion requires both a generated header and the last successfully
// installed content hash. Files absent from the manifest are never swept.
func syncGoBindings(dir, stage string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	relative, err := filepath.Rel(dir, stage)
	if err != nil || !filepath.IsLocal(relative) || relative == "." {
		return fmt.Errorf("expected a project-local binding stage, got %s", stage)
	}
	previous, next := map[string]string{}, map[string]string{}
	data, err := root.ReadFile(bindingManifest)
	if err == nil {
		if err := json.Unmarshal(data, &previous); err != nil {
			return fmt.Errorf("invalid %s: %w", bindingManifest, err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	var changed, stale []string
	err = fs.WalkDir(os.DirFS(stage), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("invalid staged output %s", path)
		}
		fresh, err := root.ReadFile(filepath.Join(relative, filepath.FromSlash(path)))
		if err != nil {
			return err
		}
		if managedBinding(path, fresh) {
			next[path] = bindingDigest(fresh)
		} else if previous[path] != "" {
			return fmt.Errorf("expected a generated binding at %s", path)
		}
		current, err := root.ReadFile(filepath.FromSlash(path))
		switch {
		case os.IsNotExist(err):
		case err != nil:
			return err
		case bytes.Equal(fresh, current):
			return nil
		case strings.HasSuffix(path, ".pb.go") && !managedBinding(path, current):
			return fmt.Errorf("refusing to overwrite hand-written binding %s", path)
		case previous[path] != "" && bindingDigest(current) != previous[path]:
			return fmt.Errorf("local edits in %s, reconcile before regenerating", path)
		}
		changed = append(changed, path)
		return nil
	})
	if err != nil {
		return err
	}
	for path, sum := range previous {
		if _, ok := next[path]; ok {
			continue
		}
		current, err := root.ReadFile(filepath.FromSlash(path))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !managedBinding(path, current) || bindingDigest(current) != sum {
			return fmt.Errorf("refusing to remove modified or unowned binding %s", path)
		}
		stale = append(stale, path)
	}

	for _, name := range changed {
		local := filepath.FromSlash(name)
		if err := root.MkdirAll(filepath.Dir(local), 0755); err != nil {
			return err
		}
		if err := root.Rename(filepath.Join(relative, local), local); err != nil {
			return err
		}
	}
	for _, name := range stale {
		if err := root.Remove(filepath.FromSlash(name)); err != nil {
			return err
		}
	}
	data, err = json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	return root.WriteFile(bindingManifest, append(data, '\n'), 0644)
}
