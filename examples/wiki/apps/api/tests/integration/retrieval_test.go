package integration

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	source "example.com/wiki/internal/domain/contracts/source"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func (s scenario) query(q *retrieval.SearchKnowledgeRequest) *retrieval.SearchKnowledgeResponse {
	s.Helper()
	q.SpaceId = s.space
	reply, err := s.work.SearchKnowledge(s.Context(), q)
	checkCall(s.T, err)
	return reply
}
func (s scenario) review(page *wiki.WikiPage, index int, decision string) {
	s.Helper()
	response, err := s.work.ReviewEntry(s.Context(), &wiki.ReviewEntryRequest{SpaceId: s.space, PageKey: page.PageKey, PageVersion: page.Version, EntryId: page.Entries[index].Id, Decision: decision, Reason: "对照两份原稿核实适用条件"})
	checkCall(s.T, err)
	if decision != "clear" && response.Quality != decision {
		s.Fatal(response)
	}
}
func (s scenario) saveAndSync(doc *domain.Source) string {
	s.Helper()
	saved, err := s.updateSource(s.Context(), doc)
	checkCall(s.T, err)
	*doc = *saved
	snap, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(s.T, err)
	return snap.Cursor
}

func productScopes(s scenario) (*domain.Source, *domain.Source) {
	s.Helper()
	product := s.schema(&domain.MetaSchema{Title: "应用", SchemaKey: "apps", InstancePolicy: "strict", InstanceList: "FineBI|BI\nFineReport|FR", Properties: json.RawMessage(`[{"key":"labels","value_type":"text","multiple":true,"required":true}]`)})
	fields := fmt.Sprintf(`[{"key":"deploy","value_type":"text","applicability":true},
        {"key":"belongs","value_type":"relation","applicability":true,"multiple":true,"target_type":%q,"required":true},
        {"key":"edition","value_type":"text","applicability":true,"ref_relation_prop":"belongs.labels"}]`, product.ID.String())
	guide := s.schema(&domain.MetaSchema{Title: "教程", SchemaKey: "how", Properties: json.RawMessage(fields)})
	bi := s.source("FineBI", "商业智能", product, map[string]string{"@values": `{"labels":["6.0","6.1.4+","7.0"]}`})
	s.source("FR", "报表", product, map[string]string{"@values": `{"labels":["R2","6.1.4+","春季版"]}`})
	doc := s.source("打印", "处理 ERR_002 打印故障\n\n配置页边距", guide, map[string]string{
		"@values": `{"belongs":["BI","FR"]}`,
		"@scopes": `{"*":[{"subject":"BI","values":{"deploy":"私有化"}},{"subject":"FR","values":{"deploy":"公有云"}}],"p1":[{"subject":"BI","values":{"edition":"6.1.4+"}},{"subject":"FR","values":{"edition":"6.1.4+"}}],"p2":[{"subject":"BI","values":{"edition":"7.0"}}]}`,
	})
	s.refresh("succeeded")
	return doc, bi
}

func TestScopedEvidence(t *testing.T) {
	s := example(t)
	doc, _ := productScopes(s)
	search := func(subject, edition, deploy string) *retrieval.SearchKnowledgeResponse {
		return s.query(&retrieval.SearchKnowledgeRequest{Query: "ERR_002", Subject: subject, Conditions: map[string]string{"edition": edition, "deploy": deploy}})
	}
	page := s.read("how/打印.md")
	if len(page.Entries) != 2 || len(page.Entries[1].Scopes) != 1 {
		t.Fatal(page)
	}
	result := search("BI", "6.1.4+", "私有化")
	if len(result.WikiHits) != 1 || len(result.RawHits) != 1 || len(result.ResolvedSources) != 2 || result.WikiHits[0].Authoritative || result.RawHits[0].Authoritative {
		t.Fatalf("citation alone cannot certify %+v", result)
	}
	hit := result.WikiHits[0]
	if len(hit.Support) != 1 || len(hit.Support[0].Required) != 2 || !strings.HasSuffix(hit.Support[0].Required[1], "#field/labels") {
		t.Fatal("answer omits the subject's vocabulary evidence", hit)
	}
	s.review(page, 0, "questioned")
	for _, test := range []struct{ who, value, deploy, coverage string }{
		{"BI", "7.0", "私有化", ""}, {"BI", "6.1.4+", "私有化", "covered"}, {"FineReport", "6.1.4+", "公有云", "covered"},
		{"FR", "R2", "公有云", ""}, {"FR", "6.1.4+", "私有化", ""}, {"BI", "6.0", "私有化", ""},
		{"BI", "6.1", "私有化", ""}, {"BI", "X-release", "私有化", ""},
	} {
		hits := search(test.who, test.value, test.deploy)
		if test.coverage == "" {
			if len(hits.WikiHits)+len(hits.RawHits) != 0 {
				t.Errorf("invented condition %+v: %+v", test, hits)
			}
			continue
		}
		if len(hits.WikiHits) != 1 || hits.WikiHits[0].Coverage != test.coverage || hits.WikiHits[0].Authoritative {
			t.Errorf("%+v: %+v", test, hits.WikiHits)
		}
	}
	if s.refresh("succeeded").Changed != 0 {
		t.Error("unchanged publication lost its judgment")
	}
	doc.Config["content"] = "修复 ERR_002 后请重新打印\n\n配置页边距"
	newer := s.saveAndSync(doc)
	result = search("BI", "6.1.4+", "私有化")
	if len(result.RawHits) != 1 || !result.RawHits[0].Fresh || result.RawHits[0].Version != newer || len(result.WikiHits) != 0 {
		t.Fatal("unpublished change was treated as certified", result)
	}
	s.refresh("succeeded")
	if hit := search("BI", "6.1.4+", "私有化").WikiHits[0]; hit.Authoritative || hit.Quality != "quoted" {
		t.Fatal("review copied to new evidence", hit)
	}
	doc.Config["@scopes"] = `{"*":[{"subject":"FR","values":{"edition":"春季版"}}],"p1":[{"subject":"BI","values":{"edition":"6.1.4"}}]}`
	s.saveAndSync(doc)
	s.refresh("failed")
}

func TestPreRankingAndUnknownCondition(t *testing.T) {
	s := example(t)
	guide := s.schema(&domain.MetaSchema{Title: "运维", SchemaKey: "ops", Properties: json.RawMessage(`[{"key":"region","value_type":"text","applicability":true}]`)})
	doc := s.source("入门", strings.Repeat("部署准备事项\n\n", 120)+"部署前检查项目和文件", guide, map[string]string{"@values": `{"region":"北方"}`, "@scopes": `{"*":[{"values":{"region":"北方"}}]}`})
	s.source("准备事项", "部署事项与注意要点", guide, map[string]string{"@values": `{"region":"南方"}`, "@scopes": `{"*":[{"values":{"region":"南方"}}]}`})
	s.refresh("succeeded")
	result := s.query(&retrieval.SearchKnowledgeRequest{Query: "部署", Conditions: map[string]string{"region": "南方"}, TopK: 1})
	if len(result.WikiHits) != 1 || result.WikiHits[0].Title != "准备事项" || len(result.RawHits) != 0 {
		t.Fatal(result)
	}
	doc.Config["content"] = "备份数据库"
	doc.Config["@values"] = "{}"
	delete(doc.Config, "@scopes")
	rev := s.saveAndSync(doc)
	result = s.query(&retrieval.SearchKnowledgeRequest{Query: "备份数据库", TopK: 1})
	if len(result.RawHits) != 1 || result.RawHits[0].Version != rev || result.RawHits[0].Coverage != "unknown" {
		t.Fatal(result)
	}
	s.refresh("succeeded")
	s.review(s.read("ops/入门.md"), 0, "questioned")
	result = s.query(&retrieval.SearchKnowledgeRequest{Query: "备份", Conditions: map[string]string{"region": "南方"}})
	if len(result.WikiHits)+len(result.RawHits) != 0 {
		t.Fatal("unknown scope leaked into a constrained answer", result)
	}
}

func TestWithdrawingIndependentEvidence(t *testing.T) {
	s := example(t)
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide"})
	a := s.source("甲", "更新配置", guide, map[string]string{"topic": "重试"})
	b := s.source("乙", "更新配置", guide, map[string]string{"topic": "重试"})
	s.refresh("succeeded")
	const key = "guide/重试.md"
	page := s.read(key)
	if len(page.Entries[0].Support) != 2 {
		t.Fatal(page)
	}
	s.review(page, 0, "questioned")
	preview, err := s.work.PreviewWithdrawal(t.Context(), &source.PreviewWithdrawalRequest{SourceId: a.ID.String(), SpaceId: s.space})
	checkCall(t, err)
	if preview.Entries != 1 || preview.Pages != 1 || !slices.Equal(preview.AffectedTitles, []string{"重试"}) {
		t.Fatal(preview)
	}
	checkCall(t, s.deleteSource(t.Context(), a.ID))
	kept := s.read(key)
	if len(kept.SourceRefs) != 1 || !strings.HasPrefix(kept.SourceRefs[0], b.ID.String()) || kept.Entries[0].Quality != "quoted" || len(kept.Entries[0].Support) != 1 {
		t.Fatal(kept)
	}
	if _, err := s.work.Read(t.Context(), s.space, a.ID.String(), ""); err == nil {
		t.Fatal("withdrawn raw text visible")
	}
	s.refresh("succeeded")
	checkCall(t, s.deleteSource(t.Context(), b.ID))
	result := s.query(&retrieval.SearchKnowledgeRequest{Query: "更新配置"})
	if len(result.WikiHits)+len(result.RawHits)+len(s.pages()) != 0 {
		t.Fatal("withdrawn claim still visible", result)
	}
	s.refresh("succeeded")
}

func TestWithdrawingRequiredDependency(t *testing.T) {
	s := example(t)
	product, guide := productGuide(s)
	p := s.source("BI", "商业智能", product, map[string]string{"versions": "7.0"})
	s.source("帮助", "配置查询", guide, map[string]string{"belongs": "BI", "supports": "7.0"})
	ref := s.source("目录", "查看 [[wiki:guides/帮助.md|帮助]]", nil, nil)
	s.refresh("succeeded")
	checkCall(t, s.deleteSource(t.Context(), p.ID))
	if len(s.pages()) != 1 || s.read("sources/"+ref.ID.String()).MarkdownBody != "查看 帮助" {
		t.Fatal("dangling relation or link", s.pages())
	}
	if got := s.query(&retrieval.SearchKnowledgeRequest{Query: "配置查询"}); len(got.WikiHits) != 0 {
		t.Fatal(got)
	}
}

func TestSourceFilterRequiresActualClaim(t *testing.T) {
	s := example(t)
	doc, rules := productScopes(s)
	s.review(s.read("how/打印.md"), 0, "questioned")
	req := &retrieval.SearchKnowledgeRequest{Query: "ERR_002", Subject: "BI", Conditions: map[string]string{"edition": "6.1.4+", "deploy": "私有化"}, SourceId: rules.ID.String()}
	r := s.query(req)
	if len(r.WikiHits)+len(r.RawHits) != 0 {
		t.Fatal("a catalog is no evidence of this error", r)
	}
	req.SourceId = doc.ID.String()
	r = s.query(req)
	if len(r.WikiHits) != 1 || r.WikiHits[0].Authoritative || len(r.WikiHits[0].Support) == 0 || len(r.ResolvedSources) != 2 || r.WikiHits[0].SourceId != req.SourceId {
		t.Fatal("source filter lost the policy evidence", r)
	}
}

func TestProcedureRequiresPrecedingSteps(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "流程", SchemaKey: "runbook", Blocks: json.RawMessage(`[{"key":"use","title":"步骤","rule":"procedure"}]`)})
	s.source("配置变更", "## 步骤\n\n1. 调整前保存副本\n2. 调整后执行 CHECK_403", kind, nil)
	s.refresh("succeeded")
	const key = "runbook/配置变更.md"
	s.review(s.read(key), 1, "questioned")
	req := &retrieval.SearchKnowledgeRequest{Query: "调整"}
	res := s.query(req)
	if len(res.WikiHits) != 2 || res.WikiHits[1].StepNo != 2 || res.WikiHits[1].Authoritative {
		t.Fatal("step 2 appeared as an unconditional instruction", res)
	}
	s.review(s.read(key), 0, "questioned")
	res = s.query(req)
	if len(res.WikiHits) != 2 || res.WikiHits[0].Authoritative || res.WikiHits[1].Authoritative || res.WikiHits[0].Quality != "questioned" || res.WikiHits[1].Quality != "questioned" || res.WikiHits[0].StepNo != 1 {
		t.Fatal("procedure lost order or acquired authority from feedback", res)
	}
	res = s.query(&retrieval.SearchKnowledgeRequest{Query: "CHECK_403", TopK: 1})
	if len(res.WikiHits) != 0 || len(res.RawHits) != 1 || !strings.Contains(res.RawHits[0].Snippet, "CHECK_403") || res.RawHits[0].Authoritative {
		t.Fatal("the only error-code slot must preserve the original", res)
	}
	res = s.query(&retrieval.SearchKnowledgeRequest{Query: "CHECK_403", TopK: 2})
	if len(res.RawHits) != 1 || len(res.WikiHits) != 1 || res.WikiHits[0].StepNo != 2 || res.WikiHits[0].Authoritative {
		t.Fatal("step 2 appeared alone as an instruction", res)
	}
}

func TestWithdrawalRebuildsTitleFromSurvivingRecord(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "通报", SchemaKey: "events", Kind: "record"})
	a := s.source("内部编号 27A", "系统已恢复", kind, map[string]string{"event_id": "notice"})
	b := s.source("恢复公告", "系统已恢复", kind, map[string]string{"event_id": "notice"})
	s.refresh("succeeded")
	const key = "events/event-notice.md"
	if s.read(key).Title == b.Name {
		a, b = b, a
	}
	checkCall(t, s.deleteSource(s.Context(), a.ID))
	page := s.read(key)
	if page.Title != b.Name || len(page.SourceRefs) != 1 || !strings.HasPrefix(page.SourceRefs[0], b.ID.String()+"@") {
		t.Fatal("retained name or evidence of a withdrawn occurrence", page)
	}
	if s.refresh("succeeded").Changed != 0 {
		t.Fatal("surviving record was not stable")
	}
}
