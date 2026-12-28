package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResourceLayoutIndependentOfFirstResource(t *testing.T) {
	cfg := &ProjectConfig{Name: "App & Co", Target: targetFullStack, GoModule: "example.com/app"}
	applyConfigDefaults(cfg)
	customer := &resourceSpec{Name: "customer", Type: "Customer", Title: "客户"}
	project := &resourceSpec{Name: "project", Type: "Project", Title: "项目"}
	// The layout belongs to the application once installed. Starting with
	// one resource and adding a second must work without rewriting the HTML.
	for _, resources := range [][]*resourceSpec{{customer}, {customer, project}, {project, customer}} {
		root := t.TempDir()
		if err := installStarter(root, cfg, resources); err != nil {
			t.Fatal(err)
		}
		page := fixtureContent(t, filepath.Join(root, "web/index.html"))
		if !strings.Contains(page, "<title>App &amp; Co</title>") {
			t.Fatalf("unexpected application page: %s", page)
		}
		hooks := fixtureContent(t, filepath.Join(root, "internal/server/hooks.go"))
		readme := fixtureContent(t, filepath.Join(root, "README.md"))
		if !strings.Contains(hooks, "starterDomain(service)") || !strings.Contains(readme, ".sf/crud-layers.json") {
			t.Fatal("resource layout omitted the service registry hook or CRUD instructions")
		}
	}
}

func TestCustomLayoutLegacyResourceKeys(t *testing.T) {
	layout, root := t.TempDir(), t.TempDir()
	putFixture(t, layout, "layout.txt.tmpl", "{{.Name}}|{{.Resource}}|{{.ResourceType}}|{{len .Resources}}")
	if err := NewWithOptions(NewOptions{Name: "demo", TargetDir: root, Repo: layout}); err != nil {
		t.Fatal(err)
	}
	if got := fixtureContent(t, filepath.Join(root, "layout.txt")); got != "demo|||0" {
		t.Fatalf("custom layout saw unexpected resource values %q", got)
	}
}
