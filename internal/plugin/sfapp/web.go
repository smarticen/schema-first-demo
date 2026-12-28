package sfapp

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sftypescript"

	"google.golang.org/protobuf/types/descriptorpb"
)

// renderWeb composes the same three generators as the standard Buf web plan.
// Every file goes to the outer plugin's private tree, including Node handlers.
func renderWeb(root string, cfg Config, api *descriptorpb.FileDescriptorSet, inputs []string) error {
	lang := v2.TargetLanguage_TARGET_LANGUAGE_GO
	if cfg.Target == "typescript" {
		lang = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	}
	if cfg.DB == "" {
		cfg.DB = "sqlite"
	}
	include := func(name string) bool { return slices.Contains(inputs, name) }
	opts := codegen.Options{GoModule: cfg.GoModule, DefaultLanguage: lang, IncludeFile: include, DB: cfg.DB, TemplateDir: cfg.TemplateDir}
	return renderWebProject(root, cfg, api, opts)
}

// RenderBrowserSDK uses the same descriptor plan as a standalone fullstack
// plugin, without scaffolding the application's own pages or npm manifest.
func RenderBrowserSDK(root, source string, api *descriptorpb.FileDescriptorSet, opts codegen.Options) error {
	cfg := Config{Source: source, Target: "fullstack", DB: opts.DB, TemplateDir: opts.TemplateDir, moduleOnly: true}
	return renderWebProject(root, cfg, api, opts)
}

func renderWebProject(root string, cfg Config, api *descriptorpb.FileDescriptorSet, opts codegen.Options) error {
	gen, err := opts.NewPlugin(api)
	if err != nil {
		return err
	}
	plan, err := sftypescript.Prepare(gen, opts.DefaultLanguage, cfg.DB)
	if err != nil {
		return err
	}
	inline := cfg.splitHandlers("web/server/handlers", "node_handler.ts.tmpl", "node_resource_handler.ts.tmpl")
	if err := plan.RenderWithStubs(cfg.TemplateDir, inline); err != nil {
		return err
	}
	if cfg.moduleOnly {
		if err := writeClientBindings(root, "web", cfg.Source, plan); err != nil {
			return err
		}
		return writeFiles(root, "web", gen.Response())
	}
	layout := plan.Layout(cfg.Name)
	if layout.Node && (cfg.Project != "" || cfg.DB != "sqlite") {
		if err := renderProjectMigrations(root, cfg, plan.Resources); err != nil {
			return err
		}
	}
	if err := layout.Render(func(name string, raw []byte) error {
		switch name {
		case "AGENTS.md":
			return nil // The workspace instructions assume an sf-managed application.
		case "package.json":
			manifest, err := webPackage(raw, layout)
			if err != nil {
				return err
			}
			if cfg.Project != "" {
				cfg.legacyFiles["web/package.json"] = manifest
				manifest, err = webPackageForBuild(raw, layout, true)
				if err != nil {
					return err
				}
			}
			raw = manifest
		}
		return writeFile(root, path.Join("web", name), raw)
	}); err != nil {
		return err
	}
	if err := writeClientBindings(root, "web/src/gen", "", plan); err != nil {
		return err
	}
	resp := gen.Response()
	for _, file := range resp.GetFile() {
		rel, node := strings.CutPrefix(file.GetName(), "__sf_node/")
		switch {
		case !node:
			rel = "src/gen/" + rel
		case !strings.HasPrefix(rel, "test/"):
			rel = "server/" + rel
		}
		file.Name = &rel
	}
	return writeFiles(root, "web", resp)
}

// A standalone build has no CLI step to copy the compiled SPA into go:embed.
// Keep all dependencies and their lockfile identical to the stock workspace.
func webPackage(raw []byte, layout sftypescript.WebLayout) ([]byte, error) {
	return webPackageForBuild(raw, layout, false)
}

func webPackageForBuild(raw []byte, layout sftypescript.WebLayout, clean bool) ([]byte, error) {
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	var scripts map[string]string
	if err := json.Unmarshal(manifest["scripts"], &scripts); err != nil {
		return nil, err
	}
	if scripts["build"] == "" {
		return nil, fmt.Errorf("missing web build script")
	}
	if layout.Node {
		scripts["start"] = "node .build/server/main.js"
	}
	if clean {
		// tsc does not remove emitted JS when a source file disappears.
		scripts["prebuild"] = `node -e "require('node:fs').rmSync('.build',{recursive:true,force:true})"`
	}
	if layout.View == sftypescript.Headless {
		scripts["build"] = "tsc --project tsconfig.json"
		delete(scripts, "dev")
	} else if !layout.Node {
		scripts["build"] += " --outDir ../internal/server/webdist --emptyOutDir"
	}
	var err error
	manifest["scripts"], err = json.Marshal(scripts)
	if err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(manifest, "", "  ")
	return append(out, '\n'), err
}

func writeClientBindings(root, prefix, source string, plan *sftypescript.Plan) error {
	for _, tool := range []struct{ name, pkg string }{
		{"protoc-gen-es", "@bufbuild/protoc-gen-es"},
		{"protoc-gen-connect-query", "@connectrpc/protoc-gen-connect-query"},
	} {
		cmd := exec.Command(tool.name)
		// Prefer the exact plugins locked by the application. Calling node
		// directly works on Windows without npm's command wrappers.
		if source != "" {
			js := filepath.Join(source, "node_modules", tool.pkg, "bin", tool.name)
			if _, err := os.Stat(js); err == nil {
				cmd = exec.Command("node", js)
			} else if cmd.Err != nil {
				return fmt.Errorf("missing %s: run npm ci in %s", tool.name, source)
			}
		}
		resp, err := invokePlugin(cmd, plan.ClientRequest(tool.name == "protoc-gen-es"))
		if err != nil {
			return err
		}
		if err := writeFiles(root, prefix, resp); err != nil {
			return err
		}
	}
	return nil
}
