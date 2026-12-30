package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/dbsnapshot"
)

func TestSanitizeMermaidTypeAndERDiagram(t *testing.T) {
	if got := sanitizeMermaidType("VARCHAR(36)"); got != "VARCHAR_36" {
		t.Fatalf("expected VARCHAR_36, got %q", got)
	}
	if got := sanitizeMermaidType("DOUBLE PRECISION"); got != "DOUBLE_PRECISION" {
		t.Fatalf("expected DOUBLE_PRECISION, got %q", got)
	}
	ref := &reference{
		DB: &dbsnapshot.Schema{
			Tables: []dbsnapshot.Table{
				{Name: "spaces", Columns: []dbsnapshot.Column{{Name: "id", Type: "VARCHAR(36)"}}},
				{Name: "sources", Columns: []dbsnapshot.Column{{Name: "space_id", Type: "TEXT"}}},
			},
			Relations: []dbsnapshot.Relation{
				{Table: "sources", Columns: []string{"space_id"}, ParentTable: "spaces", ParentColumns: []string{"id"}},
			},
		},
	}
	er := ref.erDiagramMarkdown()
	for _, want := range []string{"erDiagram", "VARCHAR_36 id", "spaces ||--o{ sources : \"space_id\""} {
		if !strings.Contains(er, want) {
			t.Errorf("erDiagram missing %q:\n%s", want, er)
		}
	}
}

func TestRenderExportMarkdownPublicVsFull(t *testing.T) {
	site := docSite{
		Name:     "wiki",
		Headline: "Test Wiki",
		Overview: &docOverview{Positioning: "Unified knowledge", PainPoints: []string{"siloed"}, Principles: []string{"schema-first"}},
		Personas: []docPersona{{Name: "Owner", Role: "owner", Description: "Full control", Permissions: []string{"space:admin"}}},
		Modules:  []docModule{{ID: "space", Name: "Space", Phase: "p1", Summary: "Isolation", Services: []string{"space.v1.SpaceService"}}},
		Workflows: []docWorkflow{{
			ID: "sync", Title: "Sync flow",
			Steps: []docWorkflowStep{{Actor: "Admin", Target: "Refresh", Action: "Trigger", RPC: "refresh.v1.RefreshService.Trigger"}},
		}},
		Acceptance: []docAcceptance{{ID: "AC1", Phase: "p1", Scenario: "Refresh", Expected: "Updated"}},
		Reference: &reference{
			DB: &dbsnapshot.Schema{Tables: []dbsnapshot.Table{{Name: "spaces", Columns: []dbsnapshot.Column{{Name: "id", Type: "TEXT"}}}}},
			Docs: &richDocs{
				Services: []*richService{{
					FullName: "space.v1.SpaceService", Name: "SpaceService", Domain: "space",
					Methods: []richMethod{{Name: "Get", HasAuth: true, Roles: []string{"owner"}, HTTPMethod: "GET", HTTPPath: "/v1/spaces/{id}"}},
				}},
				Errors: []richError{{Code: "NOT_FOUND", HTTPStatus: 404, Message: "missing"}},
			},
		},
	}

	full := renderExportMarkdown(site, false)
	for _, want := range []string{"产品概览与模块全景", "sequenceDiagram", "erDiagram", "按角色与权限透视", "AC1"} {
		if !strings.Contains(full, want) {
			t.Errorf("full export missing %q", want)
		}
	}

	pub := renderExportMarkdown(site.publicCopyForTest(), true)
	for _, want := range []string{"公开接口文档", "NOT_FOUND"} {
		if !strings.Contains(pub, want) {
			t.Errorf("public export missing %q", want)
		}
	}
	for _, forbid := range []string{"erDiagram", "验收场景矩阵", "数据库总览"} {
		if strings.Contains(pub, forbid) {
			t.Errorf("public export must not contain %q", forbid)
		}
	}
}

func (s docSite) publicCopyForTest() docSite {
	cp := s
	cp.Reference = s.Reference.publicView()
	return cp
}

func TestWriteStarlightProjectArtifactsAndPublicIsolation(t *testing.T) {
	baseSite := docSite{
		Name:     "Space Wiki",
		Headline: "Schema-first docs",
		Intro:    "Intro text",
		Modules:  []docModule{{ID: "space", Name: "Space", Phase: "P1", Summary: "Isolation", Services: []string{"space.v1.SpaceService"}}},
		Reference: &reference{
			API: map[string]any{"openapi": "3.0.3", "components": map[string]any{"schemas": map[string]any{"Space": map[string]any{}}}},
			DB:  &dbsnapshot.Schema{Tables: []dbsnapshot.Table{{Name: "spaces", Columns: []dbsnapshot.Column{{Name: "id", Type: "TEXT"}}}}},
			Docs: &richDocs{
				Services: []*richService{
					{
						FullName: "space.v1.SpaceService", Name: "SpaceService", Slug: "space", Domain: "space",
						Methods: []richMethod{{Name: "GetSpace", HTTPMethod: "GET", HTTPPath: "/v1/spaces/{id}", HasAuth: true, Public: true}},
					},
					{
						FullName: "audit.v1.AuditService", Name: "AuditService", Slug: "audit", Domain: "audit", Internal: true,
						Methods: []richMethod{{Name: "Record", HasAuth: true}},
					},
					{
						FullName: "compiler.v1.CompilerService", Name: "CompilerService", Slug: "compiler", Domain: "compiler", Internal: true,
						Methods: []richMethod{{Name: "CompileSpace", HasAuth: true}},
					},
				},
				Errors: []richError{{Code: "SPACE_NOT_FOUND", HTTPStatus: 404, Message: "missing", I18nKey: "err.space.not_found"}},
			},
		},
	}

	fullDir := t.TempDir()
	fullPages := baseSite.Reference.pagesForSite(baseSite)
	if err := writeStarlightProject(fullDir, baseSite, fullPages, []byte("openapi: 3.0.3\n")); err != nil {
		t.Fatalf("writeStarlightProject full failed: %v", err)
	}
	for _, rel := range []string{
		"astro.config.mjs",
		"src/content.config.ts",
		"src/data/site-meta.json",
		"public/llms.txt",
		"public/llms-full.txt",
		"public/raw/services/space.md",
		"public/raw/ai-context/space.md",
		"src/content/docs/services/space.md",
		"src/content/docs/index.md",
	} {
		if _, err := os.Stat(filepath.Join(fullDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing expected generated file %s: %v", rel, err)
		}
	}

	pubSite := baseSite.publicCopyForTest()
	pubDir := t.TempDir()
	pubPages := pubSite.Reference.pagesForSite(pubSite)
	if err := writeStarlightProject(pubDir, pubSite, pubPages, []byte("openapi: 3.0.3\n")); err != nil {
		t.Fatalf("writeStarlightProject public failed: %v", err)
	}
	// Astro's shared config consumes JSON data. Titles and page names must
	// never become executable parts of the JavaScript configuration.
	for _, dir := range []string{fullDir, pubDir} {
		config := fixtureContent(t, filepath.Join(dir, "astro.config.mjs"))
		if strings.Contains(config, baseSite.Name) || !strings.Contains(config, "site-meta.json") {
			t.Fatal("expected a static Astro configuration backed by site metadata")
		}
		var meta siteMeta
		raw := fixtureContent(t, filepath.Join(dir, "src/data/site-meta.json"))
		if err := json.Unmarshal([]byte(raw), &meta); err != nil {
			t.Fatal(err)
		}
		if meta.Name != baseSite.Name || !meta.HasOpenAPI || meta.IsPublic != (dir == pubDir) ||
			len(meta.Sidebar) == 0 || len(meta.Sidebar[0].Items) == 0 || meta.Sidebar[0].Items[0].Slug != "index" {
			t.Errorf("incorrect site metadata or sidebar in %s", dir)
		}
	}
	for _, rel := range []string{"src/data/site-meta.json", "public/llms.txt", "public/llms-full.txt", "src/content/docs/index.md"} {
		raw, err := os.ReadFile(filepath.Join(pubDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read public %s: %v", rel, err)
		}
		for _, forbid := range []string{"AuditService", "CompilerService", "product/overview", "database/overview"} {
			if strings.Contains(string(raw), forbid) {
				t.Errorf("public artifact %s leaked %q", rel, forbid)
			}
		}
	}
}

func TestDocsServe(t *testing.T) {
	for public, name := range map[bool]string{false: "wiki-docs", true: "wiki-public"} {
		if got := docsOutputDir("wiki", public); got != filepath.Join("out", name) {
			t.Errorf("public=%t: unexpected directory %s", public, got)
		}
	}
	cmd := newDocsCmd()
	cmd.SetArgs([]string{"serve", "--out", t.TempDir()})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "sf docs build") {
		t.Fatalf("expected build instructions for missing site, got %v", err)
	}
}

func TestStarlightIndexWithoutAPI(t *testing.T) {
	pages := []docPage{{Title: "Guide", Slug: "guide"}}
	index := string(renderStarlightIndex(docSite{Name: "Manual"}, pages, false, false, false))
	if !strings.Contains(index, "(/guide/)") || strings.Contains(index, "/api/") {
		t.Errorf("expected a link to the standalone guide: %s", index)
	}
	empty := string(renderStarlightIndex(docSite{Name: "Manual"}, nil, false, false, false))
	if strings.Contains(empty, "## 文档导航") {
		t.Error("an empty site must not emit an empty navigation section")
	}
}
