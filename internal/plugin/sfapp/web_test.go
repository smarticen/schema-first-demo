package sfapp

import (
	"encoding/json"
	"strings"
	"testing"

	"schema-first-demo/internal/plugin/sftypescript"
)

func TestStandaloneWebLayout(t *testing.T) {
	for _, tc := range []struct {
		name string
		view sftypescript.WebView
		node bool
		db   string
	}{
		{"node", sftypescript.CRUD, true, "sqlite"},
		{"server", sftypescript.CRUD, true, "postgres"},
		{"fullstack", sftypescript.CRUD, false, "mysql"},
		{"rpc", sftypescript.Console, true, "none"},
		{"pages-go", sftypescript.Pages, false, "sqlite"},
		{"pages-node", sftypescript.Pages, true, "sqlite"},
		{"worker", sftypescript.Headless, true, "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layout := sftypescript.WebLayout{Name: "A & B", Node: tc.node, View: tc.view, DB: tc.db}
			files := map[string][]byte{}
			if err := layout.Render(func(name string, raw []byte) error {
				if _, ok := files[name]; ok {
					t.Fatalf("duplicate %s", name)
				}
				files[name] = raw
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			ui := tc.view != sftypescript.Headless
			for name, want := range map[string]bool{
				"buf.gen.typescript.yaml": false,
				"index.html":              ui, "src/main.tsx": ui, "src/rpc.ts": tc.view == sftypescript.Console,
				"server/main.ts": tc.node, "server/config.ts": tc.node,
				"server/resource.ts":              tc.node && tc.view == sftypescript.CRUD,
				"server/db/postgres/package.json": tc.db == "postgres" && tc.node,
				"server/db/mysql/package.json":    tc.db == "mysql" && tc.node,
			} {
				if _, ok := files[name]; ok != want {
					t.Errorf("unexpected layout for %s", name)
				}
			}
			if tc.view == sftypescript.Pages && !strings.Contains(string(files["src/main.tsx"]), "mountApp()") {
				t.Fatal("resource pages need a runnable entry without user wiring")
			}
			if (tc.view == sftypescript.CRUD || tc.view == sftypescript.Pages) && !strings.Contains(string(files["index.html"]), "A &amp; B") {
				t.Error("missing escaped project title")
			}
			raw, err := webPackage(files["package.json"], layout, false)
			if err != nil {
				t.Fatal(err)
			}
			var pkg struct{ Scripts map[string]string }
			if err := json.Unmarshal(raw, &pkg); err != nil {
				t.Fatal(err)
			}
			build := pkg.Scripts["build"]
			if !strings.Contains(build, "tsc") || strings.Contains(build, "vite build") != ui ||
				strings.Contains(build, "../internal/server/webdist") != (ui && !tc.node) ||
				(pkg.Scripts["start"] != "") != tc.node {
				t.Fatalf("incorrect standalone scripts %v", pkg.Scripts)
			}
			// Without the explicit mjs entry points Node also discovers the
			// TypeScript worker tests before their .js imports are compiled.
			if !strings.Contains(pkg.Scripts["test"], "test/*.test.mjs") {
				t.Fatalf("unexpected test script %q", pkg.Scripts["test"])
			}
		})
	}
}

func TestProjectRejectsUntrackedWebPackage(t *testing.T) {
	layout := sftypescript.WebLayout{Node: true, View: sftypescript.Console, DB: "none"}
	raw := []byte(`{"scripts":{"build":"tsc"}}`)
	standalone, err := webPackage(raw, layout, false)
	if err != nil {
		t.Fatal(err)
	}
	managed, err := webPackage(raw, layout, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(managed), `"prebuild"`) || strings.Contains(string(standalone), `"prebuild"`) {
		t.Fatal("only managed builds should clean .build")
	}
	checkUntrackedConflict(t, "web/package.json", standalone, managed)
}
