package cli

import (
	"strings"
	"testing"

	"schema-first-demo/internal/archir"
)

func TestOperationDocsAndFieldVisibility(t *testing.T) {
	ref := &reference{
		GoHTTP: true,
		API: map[string]any{"paths": map[string]any{"/items": map[string]any{}}, "components": map[string]any{"schemas": map[string]any{
			"store.v1.Item": map[string]any{"properties": map[string]any{"label": map[string]any{"type": "string"}}},
		}}},
		Docs: &richDocs{
			Models: map[string][]richField{
				"store.v1.Item":   {{Name: "display_name", JSONName: "label", Required: true, Constraints: []string{"string.max_bytes=20"}, Column: "private_column"}},
				"store.v1.Secret": {{Name: "hidden", JSONName: "label", Constraints: []string{"string.max_bytes=99"}}},
			},
			Operations: []archir.Operation{
				{Service: "store.v1.Inventory", Method: "List", Kind: "query", View: "shelf", ScopeField: "shop_id", Projection: []string{"items"}, DeliveryGuard: "CheckShelf"},
				{Service: "store.v1.Inventory", Method: "Save", Kind: "command", Invalidates: []string{"shelf"}},
			},
		},
	}
	site := docSite{Name: "store", Reference: ref}
	full := renderExportMarkdown(site, false)
	for _, want := range []string{"#sf-operations", "store.v1.Inventory.List", "store.v1.Inventory.Save", "shop_id", "items", "CheckShelf", "string.max_bytes=20"} {
		if !strings.Contains(full, want) {
			t.Errorf("missing %s in %s", want, full)
		}
	}
	if strings.Count(full, "`shelf`") != 2 {
		t.Errorf("expected view and invalidation: %s", full)
	}
	public := site.publicCopyForTest()
	pub := renderExportMarkdown(public, true)
	for _, md := range []string{full, pub} {
		for _, want := range []string{"`label`（Proto 源字段 `display_name`）", "application/protojson", "`Content-Type`", "`Accept`"} {
			if !strings.Contains(md, want) {
				t.Errorf("missing HTTP encoding guidance %q", want)
			}
		}
	}
	ref.GoHTTP = false
	if other := renderExportMarkdown(site, false); strings.Contains(other, "application/protojson") || strings.Contains(other, "Proto 源字段") {
		t.Error("Go transport advice shown on a different target")
	}
	if !strings.Contains(pub, "string.max_bytes=20") || !strings.Contains(pub, "| 是 |") {
		t.Fatalf("lost public field constraints: %s", pub)
	}
	for _, private := range []string{"#sf-operations", "CheckShelf", "shop_id", "private_column", "Secret", "string.max_bytes=99"} {
		if strings.Contains(pub, private) {
			t.Errorf("leaked %s in %s", private, pub)
		}
	}
}
