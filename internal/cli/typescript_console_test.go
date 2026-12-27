package cli

import (
	"path/filepath"
	"testing"

	"schema-first-demo/internal/archir"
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
			service := &archir.Cell{FullName: "echo.v1.EchoService", Internal: true}
			service.Deployment.Language = cfg.language()
			arch := &archir.Architecture{Cells: []*archir.Cell{service}}
			install := func(expect bool) {
				t.Helper()
				if err := installRPCWeb(root, cfg, arch); err != nil {
					t.Fatal(err)
				}
				if fileExists(filepath.Join(web, "index.html")) != expect {
					t.Fatalf("expected console=%t for %+v", expect, service)
				}
			}
			install(false)
			service.RPCInputs = map[string]string{"Echo": "echo.v1.Request"}
			install(false)
			service.Internal = false
			service.Deployment.Language = 0
			install(false)
			service.Deployment.Language = cfg.language()
			install(true)
			for _, path := range []string{"src/main.tsx", "src/rpc.ts", "src/session.tsx", "test/rpc.test.mjs", "vite.config.ts"} {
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
			install(true)
			if fixtureContent(t, entry) != "custom" {
				t.Fatal("replaced edited UI")
			}
		})
	}
}

func TestRPCConsolePreservesCustomWorkspace(t *testing.T) {
	cfg := &ProjectConfig{Target: targetTypeScript}
	applyConfigDefaults(cfg)
	service := &archir.Cell{RPCInputs: map[string]string{"Echo": "echo.v1.Request"}}
	service.Deployment.Language = cfg.language()
	arch := &archir.Architecture{Cells: []*archir.Cell{service}}
	for _, existing := range []string{"package.json", "src/main.ts", "src/rpc.ts"} {
		root := t.TempDir()
		custom := putFixture(t, root, "web/"+existing, "original")
		if err := installRPCWeb(root, cfg, arch); err != nil {
			t.Fatal(err)
		}
		if fixtureContent(t, custom) != "original" || fileExists(filepath.Join(root, "web", "index.html")) {
			t.Fatalf("altered custom project with %s", existing)
		}
	}
}

func TestTodoWebOverlay(t *testing.T) {
	for _, node := range []bool{true, false} {
		root := t.TempDir()
		if err := installWebLayout(root, "web", node); err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]bool{
			"web/src/use-todos.ts": true, "web/test/sdk.test.mjs": true, "web/src/rpc.ts": false,
			"web/server/todo.ts": node, "web/server/main.ts": node, "web/test/server.test.mjs": node, "README.md": node,
		} {
			if fileExists(filepath.Join(root, path)) != want {
				t.Errorf("node=%t: expected %s present=%t", node, path, want)
			}
		}
	}
}

func TestTypeScriptLayoutExportAndRender(t *testing.T) {
	layout, project, imported := t.TempDir(), t.TempDir(), t.TempDir()
	data := projectTemplateData{Name: "tasks", Target: targetTypeScript, Todo: true}
	if err := exportWebLayout(layout, targetTypeScript); err != nil {
		t.Fatal(err)
	}
	if err := installTypeScriptScaffold(project, data, false); err != nil {
		t.Fatal(err)
	}
	if err := scaffoldFromCustomLayout(layout, "", imported, projectTemplateData{Name: data.Name}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".jscpd.json", "proto/api/todo/v1/todo.proto", "proto/api/todo/v1/error_reason.proto"} {
		if !fileExists(filepath.Join(layout, rel+".tmpl")) || fileExists(filepath.Join(layout, rel)) {
			t.Errorf("export did not preserve template for %s", rel)
		}
		if fixtureContent(t, filepath.Join(imported, rel)) != fixtureContent(t, filepath.Join(project, rel)) {
			t.Errorf("sf new and exported layout differ for %s", rel)
		}
	}
}
