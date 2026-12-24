package cli

import (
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
