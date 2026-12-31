package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	source "example.com/wiki/internal/domain/contracts/source"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

type scenario struct {
	*testing.T
	*fixture
	space string
}

func example(t *testing.T) scenario {
	t.Helper()
	f := newPublisher(t)
	space, err := f.deps.Space.CreateSpace(t.Context(), &domain.Space{Name: "Support", Slug: "support"})
	checkCall(t, err)
	return scenario{t, f, space.ID.String()}
}
func (s scenario) schema(item *domain.MetaSchema) *domain.MetaSchema {
	s.Helper()
	item.SpaceId = s.space
	var err error
	if item.ID.String() == "00000000-0000-0000-0000-000000000000" {
		item, err = s.createMetaSchema(s.Context(), item)
	} else {
		item, err = s.updateMetaSchema(s.Context(), item)
	}
	checkCall(s.T, err)
	return item
}
func (s scenario) source(name, body string, t *domain.MetaSchema, fields map[string]string) *domain.Source {
	s.Helper()
	if fields == nil {
		fields = map[string]string{}
	}
	if t != nil {
		fields["schema_id"] = t.ID.String()
	}
	fields["content"] = body
	raw, err := s.deps.Source.CreateSource(s.Context(), &domain.Source{Name: name, SpaceId: s.space, SourceType: "markdown", Config: fields})
	checkCall(s.T, err)
	return raw
}
func (s scenario) refresh(state string) biz.Run {
	s.Helper()
	run, err := s.work.Refresh(s.Context(), s.space, false, nil)
	checkCall(s.T, err)
	if run.State != state {
		s.Fatalf("want %s, refresh=%+v", state, run)
	}
	return run
}
func (s scenario) inspect() *meta.InspectGovernanceResponse {
	s.Helper()
	report, err := s.work.InspectGovernance(s.Context(), &meta.InspectGovernanceRequest{SpaceId: s.space})
	checkCall(s.T, err)
	return report
}
func (s scenario) pages() []*domain.WikiPage {
	s.Helper()
	pages, err := s.deps.WikiPage.ListWikiPages(s.Context(), aipquery.ListScope("space_id", s.space))
	checkCall(s.T, err)
	return pages
}
func (s scenario) read(key string) *wiki.WikiPage {
	s.Helper()
	page, err := s.work.ReadPublishedPage(s.Context(), &wiki.ReadPublishedPageRequest{SpaceId: s.space, PageKey: key})
	checkCall(s.T, err)
	return page
}
func (s scenario) retire(t *domain.MetaSchema, strategy, target string) error {
	s.Helper()
	_, err := s.work.RetireSchema(s.Context(), &meta.RetireSchemaRequest{SpaceId: s.space, Id: t.ID.String(), Version: t.Version, Strategy: strategy, TargetId: target})
	return err
}

func TestEvolutionNetDiffAndRetry(t *testing.T) {
	s := example(t)
	schema := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide", Blocks: json.RawMessage(`[{"key":"use","title":"步骤","rule":"procedure","required":true},{"key":"points","title":"提示","rule":"items"}]`)})
	raw := s.source("入门", "## 步骤\n\n1. 打开\n2. 确定\n\n## 提示\n\n- 保存", schema, nil)
	if report := s.inspect(); len(report.Published) != 0 || len(report.Pending) != 1 {
		t.Fatalf("unpublished: %+v", report)
	}
	s.refresh("succeeded")
	page := s.read("guide/入门.md")
	if len(page.Entries) != 3 || page.Entries[1].StepNo != 2 {
		t.Fatal(page)
	}
	schema.Title = "操作"
	schema = s.schema(schema)
	report := s.inspect()
	if report.Published[0].Title != "指南" || report.Pending[0].Strategy != "migrate" || report.Pending[0].PageCount != 1 {
		t.Fatal(report)
	}
	schema.Title = "指南"
	schema = s.schema(schema)
	if len(s.inspect().Pending) != 0 || s.refresh("succeeded").Changed != 0 {
		t.Fatal("A → B → A must be free")
	}
	schema.Properties = json.RawMessage(`[{"key":"team","value_type":"text"}]`)
	schema = s.schema(schema)
	if s.inspect().Pending[0].Strategy != "lazy" || s.refresh("succeeded").Changed != 0 {
		t.Fatal("optional addition recompiled")
	}
	schema.Properties = json.RawMessage(`[{"key":"team","value_type":"text","required":true}]`)
	schema = s.schema(schema)
	run := s.refresh("failed")
	report = s.inspect()
	if report.Published[0].Properties[0].Required || len(report.Pending) != 1 || s.read(page.PageKey).Version != page.Version {
		t.Fatal("mixed schema or page after failure")
	}
	raw.Config["team"] = "工具"
	_, err := s.deps.Source.UpdateSource(t.Context(), raw)
	checkCall(t, err)
	retry, n, err := s.work.Retry(t.Context(), run.ID)
	checkCall(t, err)
	if retry.State != "succeeded" || n != 1 || len(s.inspect().Pending) > 0 {
		t.Fatal(retry, n)
	}
	schema.Blocks = json.RawMessage(`[{"key":"points","title":"提示","rule":"items"},{"key":"use","title":"操作","rule":"procedure","required":true}]`)
	s.schema(schema)
	s.refresh("succeeded")
	updated := s.read(page.PageKey)
	if updated.Id != page.Id || updated.Entries[1].Id != page.Entries[0].Id || !strings.HasPrefix(updated.MarkdownBody, "## 提示") {
		t.Fatal(updated)
	}
}

func productGuide(s scenario) (*domain.MetaSchema, *domain.MetaSchema) {
	s.Helper()
	product := s.schema(&domain.MetaSchema{Title: "产品", SchemaKey: "products", InstancePolicy: "strict", InstanceList: "FineBI|BI|商业智能\nFineReport|FR", Properties: json.RawMessage(`[{"key":"versions","value_type":"text","multiple":true,"required":true},{"key":"teams","value_type":"text","multiple":true}]`)})
	fields := fmt.Sprintf(`[{"key":"belongs","value_type":"relation","applicability":true,"target_type":%q,"required":true},
        {"key":"supports","value_type":"text","applicability":true,"ref_relation_prop":"belongs.versions"},
        {"key":"team","value_type":"text","ref_relation_prop":"belongs.teams","value_policy":"strict"}]`, product.ID.String())
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides", Properties: json.RawMessage(fields)})
	return product, guide
}

func TestDependencyValidationAndAliases(t *testing.T) {
	s := example(t)
	product, guide := productGuide(s)
	raw := s.source("查询", "ERR_002", guide, map[string]string{"belongs": "BI", "supports": "6.1.4+", "team": "乙"})
	s.source("FineBI", "商业智能", product, map[string]string{"@values": `{"versions":["6.0","6.1.4+","7.0"],"teams":["甲","乙"]}`})
	s.source("BI", "商业智能", product, map[string]string{"@values": `{"versions":["6.0","6.1.4+","7.0"],"teams":["甲","乙"]}`})
	s.source("未知产品", "待核实", product, nil)
	s.refresh("succeeded")
	if len(s.pages()) != 2 || len(s.inspect().Issues) != 1 {
		t.Fatal("strict suggestions must not block or create pages")
	}
	page := s.read("products/finebi.md")
	if len(page.Entries) != 1 || len(page.Entries[0].Evidence) != 2 {
		t.Fatal(page)
	}
	if err := s.retire(product, "delete", ""); err == nil || !strings.Contains(err.Error(), "必填关联") {
		t.Fatal("dependent type deleted", err)
	}
	bad := *product
	bad.Properties = json.RawMessage(`[]`)
	if _, err := s.updateMetaSchema(t.Context(), &bad); err == nil || !strings.Contains(err.Error(), "动态") {
		t.Fatal("removed dependent field", err)
	}
	current := s.read("guides/查询.md")
	if current.Attributes["belongs"] != page.PageKey {
		t.Fatal(current)
	}
	for key, value := range map[string]string{"supports": "6.2.4+", "team": "丙"} {
		before := raw.Config[key]
		raw.Config[key] = value
		_, err := s.deps.Source.UpdateSource(t.Context(), raw)
		checkCall(t, err)
		s.refresh("failed")
		raw.Config[key] = before
	}
}

func TestRetirementsAndStableLinks(t *testing.T) {
	for _, mode := range []string{"archive", "delete", "merge"} {
		t.Run(mode, func(t *testing.T) {
			s := example(t)
			old := s.schema(&domain.MetaSchema{Title: "旧", SchemaKey: "old"})
			target := s.schema(&domain.MetaSchema{Title: "新", SchemaKey: "new"})
			s.source("Cloud", "说明", old, nil)
			s.source("Index", "见 [[wiki:old/cloud.md|云图]]。", target, nil)
			s.refresh("succeeded")
			id := ""
			if mode == "merge" {
				id = target.ID.String()
			}
			checkCall(t, s.retire(old, mode, id))
			if len(s.inspect().Pending) != 1 || s.read("old/cloud.md").Archived {
				t.Fatal("early retirement")
			}
			s.refresh("succeeded")
			checkRetirement(t, s, mode)
			s.refresh("succeeded")
		})
	}
}

func TestRecordRevisionAndInvalidOutput(t *testing.T) {
	s := example(t)
	rec := s.schema(&domain.MetaSchema{Title: "复盘", SchemaKey: "event", Kind: "record"})
	raw := s.source("停机", "开始时间 09:00", rec, nil)
	s.refresh("succeeded")
	first := s.pages()[0]
	for _, text := range []string{"TODO", "[[wiki:elsewhere/123.md|未创建]]", "![截图](https://example.org/p.png)", "[[cite:raw:foo#p9]]"} {
		raw.Config["content"] = text
		_, err := s.deps.Source.UpdateSource(t.Context(), raw)
		checkCall(t, err)
		s.refresh("failed")
	}
	raw.Config["content"] = "开始时间 10:00"
	_, err := s.deps.Source.UpdateSource(t.Context(), raw)
	checkCall(t, err)
	s.refresh("succeeded")
	rows := s.pages()
	if len(rows) != 1 || rows[0].ID != first.ID || rows[0].Version <= first.Version {
		t.Fatal(rows)
	}
	s.source("停机", "另一次停机", rec, nil)
	s.refresh("succeeded")
	if len(s.pages()) != 2 {
		t.Fatal("different events merged")
	}
}

func TestSeveralEventsFromOneDocument(t *testing.T) {
	s := example(t)
	rec := s.schema(&domain.MetaSchema{Title: "事故", SchemaKey: "incidents", Kind: "record", Properties: json.RawMessage(`[{"key":"region","value_type":"text","applicability":true}]`)})
	raw := s.source("会议纪要", "区域停机\n\n恢复链接", nil, nil)
	revision := s.saveAndSync(raw)
	req := &source.ClassifyDocumentRequest{SpaceId: s.space, SourceId: raw.ID.String(), BaseVersion: revision, Targets: []*source.Classification{
		{Key: "first", EventId: "A", SchemaId: rec.ID.String(), Topic: "机房", Values: map[string]string{"region": "上海"}, Anchors: []string{"p1"}},
		{Key: "next", EventId: "B", SchemaId: rec.ID.String(), Topic: "机房", Values: map[string]string{"region": "杭州"}, Anchors: []string{"p2"}},
	}}
	saved, err := s.work.ClassifyDocument(t.Context(), req)
	checkCall(t, err)
	if _, err = s.work.ClassifyDocument(t.Context(), req); err == nil {
		t.Fatal("stale metadata revision accepted")
	}
	s.refresh("succeeded")
	if len(s.pages()) != 2 {
		t.Fatal("did not produce two independent event pages")
	}
	a, b := s.read("incidents/event-A.md"), s.read("incidents/event-B.md")
	if a.Id == b.Id || a.MarkdownBody != "区域停机" || b.MarkdownBody != "恢复链接" || len(b.AttributeFacts) != 1 {
		t.Fatalf("%+v, %+v", a, b)
	}
	evidence := b.AttributeFacts[0].Evidence[0]
	_, anchor, _ := strings.Cut(evidence, "#")
	snap, err := s.work.Read(t.Context(), s.space, raw.ID.String(), saved.Version)
	checkCall(t, err)
	field, err := snap.Section(anchor)
	checkCall(t, err)
	if field != "杭州" {
		t.Fatal(field)
	}
	if got := s.query(&retrieval.SearchKnowledgeRequest{Query: "停机", Conditions: map[string]string{"region": "杭州"}}); len(got.WikiHits)+len(got.RawHits) != 0 {
		t.Fatal("crossed event boundary", got)
	}
	if s.refresh("succeeded").Changed != 0 {
		t.Fatal("idempotence failed")
	}
	req.BaseVersion = saved.Version
	req.Targets = req.Targets[1:]
	_, err = s.work.ClassifyDocument(t.Context(), req)
	checkCall(t, err)
	s.refresh("succeeded")
	if len(s.pages()) != 1 || s.read(b.PageKey).Id != b.Id {
		t.Fatal("retained or recreated event")
	}
	if _, err = s.work.ReadPublishedPage(t.Context(), &wiki.ReadPublishedPageRequest{SpaceId: s.space, PageKey: a.PageKey}); err == nil {
		t.Fatal("retired event survived")
	}
}
func TestSameTitleIsNotIdentity(t *testing.T) {
	s := example(t)
	schema := s.schema(&domain.MetaSchema{Title: "文档", SchemaKey: "articles"})
	s.source("报价", "甲公司", schema, nil)
	s.source("报价", "乙公司", schema, nil)
	s.refresh("succeeded")
	pages := s.pages()
	if len(pages) != 2 || pages[0].PageKey == pages[1].PageKey || pages[0].IdentityKey == pages[1].IdentityKey {
		t.Fatal(pages)
	}
}

func checkRetirement(t *testing.T, s scenario, mode string) {
	t.Helper()
	text := s.read("new/index.md").MarkdownBody
	switch mode {
	case "archive":
		if !s.read("old/cloud.md").Archived || !strings.Contains(text, "old/cloud.md") {
			t.Fatal(text)
		}
	case "delete":
		if text != "见 云图。" || len(s.pages()) != 1 {
			t.Fatal(text)
		}
	case "merge":
		if s.read("old/cloud.md").PageKey != "new/cloud.md" || !strings.Contains(text, "new/cloud.md") {
			t.Fatal(text)
		}
	}

}

func TestSplitCannotStealAddress(t *testing.T) {
	s := example(t)
	schema := s.schema(&domain.MetaSchema{Title: "项目", SchemaKey: "project"})
	a := s.source("北", "准备事项", schema, map[string]string{"topic": "部署"})
	b := s.source("南", "准备事项", schema, map[string]string{"topic": "部署"})
	s.source("索引", "阅读 [[wiki:project/部署.md|部署文档]]。", schema, nil)
	s.refresh("succeeded")
	old := s.read("project/部署.md")
	for _, doc := range []*domain.Source{a, b} {
		doc.Config["topic"] = doc.Name
		_, err := s.deps.Source.UpdateSource(t.Context(), doc)
		checkCall(t, err)
	}
	s.refresh("succeeded")
	if _, err := s.work.ReadPublishedPage(t.Context(), &wiki.ReadPublishedPageRequest{SpaceId: s.space, PageKey: old.PageKey}); err == nil {
		t.Fatal("ambiguous former topic led to one arbitrary successor")
	}
	if s.read("project/索引.md").MarkdownBody != "阅读 部署文档。" || s.read("project/北.md").Id == s.read("project/南.md").Id {
		t.Fatal("split left a misleading link or collapsed the two targets")
	}
	s.source("新项目", "新的材料", schema, map[string]string{"topic": "部署"})
	s.refresh("succeeded")
	if _, err := s.work.ReadPublishedPage(t.Context(), &wiki.ReadPublishedPageRequest{SpaceId: s.space, PageKey: old.PageKey}); err == nil {
		t.Fatal("a retired address was recycled")
	}
}

func TestRenameByExplicitAliasKeepsAddress(t *testing.T) {
	s := example(t)
	schema := s.schema(&domain.MetaSchema{Title: "设备", SchemaKey: "equipment", InstancePolicy: "strict", InstanceList: "旧名|旧设备"})
	s.source("旧设备", "说明", schema, nil)
	s.refresh("succeeded")
	page := s.read("equipment/旧名.md")
	schema.InstanceList = "新名|旧名|旧设备"
	s.schema(schema)
	s.refresh("succeeded")
	if got := s.read(page.PageKey); got.Id != page.Id || got.Title != "新名" || got.PageKey != page.PageKey {
		t.Fatal("explicit alias lost stable identity", got)
	}
}
