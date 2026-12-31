package cli

import (
	"strings"
	"testing"

	"schema-first-demo/internal/archir"
)

func TestOperationCompositionDocs(t *testing.T) {
	d := &richDocs{Operations: []archir.Operation{{Service: "v1.Read", Method: "Lookup", Kind: "query"}}}
	plain := d.operationMarkdown()
	d.Operations[0].Compose = &archir.QueryPlan{}
	if strings.Contains(plain, "查询组合") || d.operationMarkdown() != plain {
		t.Fatal("absent or empty plans must not add a composition section")
	}
	d.Operations[0].Compose = &archir.QueryPlan{Shape: "chain", Parallelism: 1, Calls: []archir.QueryCall{
		{RPC: "v1.Hidden.Resolve", Input: "v1.Key", Output: "v1.Token"},
		{RPC: "v1.Hidden.Fetch", Input: "v1.Token", Output: "v1.Item"},
	}}
	d.Operations = append(d.Operations, archir.Operation{Service: "v1.Read", Method: "Overview", Kind: "query", Compose: &archir.QueryPlan{Shape: "join", Parallelism: 2, Calls: []archir.QueryCall{
		{RPC: "v1.Hidden.Count", Input: "v1.Key", Output: "v1.Total", Field: "count"},
		{RPC: "v1.Hidden.Find", Input: "v1.Key", Output: "v1.Item", Field: "result"},
	}}})
	site := docSite{Name: "catalog", Reference: &reference{Docs: d}}
	full := renderExportMarkdown(site, false)
	for _, want := range []string{"## 查询组合", "宿主", "NO_SIDE_EFFECTS", "每请求并行上限",
		"`v1.Read.Lookup` | `chain` | 1 | 第 1 步 | `v1.Hidden.Resolve` | `v1.Key` | `v1.Token` |\n| `v1.Read.Lookup` | `chain` | 1 | 第 2 步 | `v1.Hidden.Fetch` | `v1.Token` | `v1.Item`",
		"`v1.Read.Overview` | `join` | 2 | `count` | `v1.Hidden.Count` | `v1.Key` | `v1.Total`",
		"`join` | 2 | `result` | `v1.Hidden.Find`",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("missing %q in %s", want, full)
		}
	}
	public := site.publicCopyForTest()
	if len(public.Reference.Docs.Operations) != 0 {
		t.Fatal("public site retained private operations")
	}
	pub := renderExportMarkdown(public, true)
	for _, private := range []string{"查询组合", "v1.Hidden", "v1.Token", "NO_SIDE_EFFECTS"} {
		if strings.Contains(pub, private) {
			t.Errorf("public export leaked %s", private)
		}
	}
}
