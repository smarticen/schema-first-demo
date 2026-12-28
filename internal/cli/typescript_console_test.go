package cli

import (
	"path/filepath"
	"testing"
)

func TestRPCConsoleInstallation(t *testing.T) {
	for _, target := range []string{targetTypeScript, targetFullStack} {
		t.Run(target, func(t *testing.T) {
			cfg := &ProjectConfig{Target: target}
			applyConfigDefaults(cfg)
			root := t.TempDir()
			web := filepath.Join(root, cfg.Web.Dir)
			for _, path := range []string{"package.json", "tsconfig.json"} {
				if err := copyEmbeddedOnce("typescript/"+path, filepath.Join(web, path)); err != nil {
					t.Fatal(err)
				}
			}
			install := func() {
				t.Helper()
				if err := installRPCWeb(root, cfg); err != nil {
					t.Fatal(err)
				}
			}
			install()
			for _, path := range []string{"index.html", "src/main.tsx", "src/rpc.ts", "src/session.tsx", "test/rpc.test.mjs", "vite.config.ts"} {
				if !fileExists(filepath.Join(web, path)) {
					t.Errorf("missing %s", path)
				}
			}
			for _, path := range []string{"server/main.ts", "server/todo.ts", "src/use-todos.ts", "test/sdk.test.mjs"} {
				if fileExists(filepath.Join(web, path)) {
					t.Errorf("console installed unrelated file %s", path)
				}
			}
			entry := putFixture(t, web, "src/main.tsx", "custom")
			install()
			if fixtureContent(t, entry) != "custom" {
				t.Fatal("replaced edited UI")
			}
		})
	}
}

func TestRPCConsolePreservesCustomWorkspace(t *testing.T) {
	cfg := &ProjectConfig{Target: targetTypeScript}
	applyConfigDefaults(cfg)
	for _, existing := range []string{"package.json", "src/main.ts", "src/rpc.ts"} {
		root := t.TempDir()
		custom := putFixture(t, root, "web/"+existing, "original")
		if err := installRPCWeb(root, cfg); err != nil {
			t.Fatal(err)
		}
		if fixtureContent(t, custom) != "original" || fileExists(filepath.Join(root, "web", "index.html")) {
			t.Fatalf("altered custom project with %s", existing)
		}
	}
}

func TestGenericWebLayout(t *testing.T) {
	for _, node := range []bool{true, false} {
		root := t.TempDir()
		if err := installWebAssets(root, "web", node); err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]bool{
			"web/src/use-todos.ts": false, "web/test/sdk.test.mjs": false, "web/src/rpc.ts": false,
			"web/server/todo.ts": false, "web/server/main.ts": node, "web/test/server.test.mjs": false, "README.md": false,
		} {
			if fileExists(filepath.Join(root, path)) != want {
				t.Errorf("node=%t: expected %s present=%t", node, path, want)
			}
		}
	}
}

func TestTypeScriptLayoutExportAndRender(t *testing.T) {
	layout, project, imported := t.TempDir(), t.TempDir(), t.TempDir()
	data := projectTemplateData{Name: "app", Target: targetTypeScript}
	if err := exportWebLayout(layout, targetTypeScript); err != nil {
		t.Fatal(err)
	}
	if err := installTypeScriptScaffold(project, data, false); err != nil {
		t.Fatal(err)
	}
	if err := scaffoldFromCustomLayout(layout, "", imported, projectTemplateData{Name: data.Name}); err != nil {
		t.Fatal(err)
	}
	const rel = ".jscpd.json"
	if !fileExists(filepath.Join(layout, rel+".tmpl")) || fileExists(filepath.Join(layout, rel)) {
		t.Errorf("export did not preserve template for %s", rel)
	}
	if fixtureContent(t, filepath.Join(imported, rel)) != fixtureContent(t, filepath.Join(project, rel)) {
		t.Errorf("sf new and exported layout differ for %s", rel)
	}
	if dirExists(apiRoot(imported)) {
		t.Error("exported layout contains a business API")
	}
}
