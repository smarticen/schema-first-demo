package integration

import (
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	source "example.com/wiki/internal/domain/contracts/source"
)

func previewScopeFields(s scenario, schema *domain.MetaSchema, fields []*meta.PropertyDef) *meta.SchemaChange {
	s.Helper()
	report, err := s.work.PreviewEvolution(s.Context(), &meta.PreviewEvolutionRequest{SpaceId: s.space,
		Proposed: &meta.MetaSchema{Id: schema.ID.String(), Version: schema.Version, Kind: schema.Kind, Title: schema.Title,
			SchemaKey: schema.SchemaKey, InstancePolicy: schema.InstancePolicy, Properties: fields}})
	checkCall(s.T, err)
	return report
}

func classifyScope(s scenario, raw *domain.Source, target *source.Classification) {
	s.Helper()
	revision, err := s.work.Read(s.Context(), s.space, raw.ID.String(), "")
	checkCall(s.T, err)
	_, err = s.work.ClassifyDocument(s.Context(), &source.ClassifyDocumentRequest{
		SpaceId: s.space, SourceId: raw.ID.String(), BaseVersion: revision.Cursor, Targets: []*source.Classification{target},
	})
	checkCall(s.T, err)
}

// The UI assigns fresh keys to existing singleton classifications when
// a second target is added. The text and conditions have not been revised.
func replacePlacementTargets(s scenario, raw *domain.Source, targets ...*source.Classification) {
	s.Helper()
	revision, err := s.work.Read(s.Context(), s.space, raw.ID.String(), "")
	checkCall(s.T, err)
	_, err = s.work.ClassifyDocument(s.Context(), &source.ClassifyDocumentRequest{
		SpaceId: s.space, SourceId: raw.ID.String(), BaseVersion: revision.Cursor, Targets: targets,
	})
	checkCall(s.T, err)
}

func TestTopicOriginsScopeNewPlacementKeyDoesNotEraseConditions(t *testing.T) {
	s := example(t)
	field := &meta.PropertyDef{Key: "area", Label: "地区", ValueType: "text", Applicability: true}
	fields := []*meta.PropertyDef{field}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides", Properties: encodeSchema(t, fields)})
	notes := s.schema(&domain.MetaSchema{Title: "备注", SchemaKey: "notes"})
	raw := s.source("双用途", "同一操作\n\n备注说明", guide, nil)
	s.refresh("succeeded")
	initial := s.read("guides/双用途.md")
	replacePlacementTargets(s, raw,
		&source.Classification{Key: "target_first", SchemaId: guide.ID.String(), Anchors: []string{"p1"}},
		&source.Classification{Key: "target_second", SchemaId: notes.ID.String(), Anchors: []string{"p2"}})
	field.Applicability = false
	if report := previewScopeFields(s, guide, fields); !strings.Contains(strings.Join(report.BlockedBy, " "), "地区") {
		t.Fatal("new transport key erased an inherited condition", report)
	}
	force := func(v string) {
		_, err := s.db.ExecContext(t.Context(), "UPDATE meta_schemas SET properties=? WHERE id=?", v, guide.ID.String())
		checkCall(t, err)
	}
	force(string(encodeSchema(t, fields)))
	if run := s.refresh("failed"); !strings.Contains(run.Reason, "地区") {
		t.Fatal("new route key bypassed the frozen continuity check", run)
	}
	force(string(guide.Properties))
	s.refresh("succeeded")
	if now := s.read(initial.PageKey); now.TopicId != initial.TopicId || now.Id != initial.Id || now.MarkdownBody != "同一操作" {
		t.Fatal("unique continuation did not inherit the original topic", now)
	}
	if extra := s.read("notes/双用途.md"); extra.TopicId == initial.TopicId || extra.MarkdownBody != "备注说明" {
		t.Fatal("the new classification received old evidence", extra)
	}
	s.refresh("succeeded")
	if s.read(initial.PageKey).TopicId != initial.TopicId {
		t.Fatal("identity changed on retry")
	}
}

func TestTopicOriginsScopeAmbiguousSplitNeedsAnExplicitIdentity(t *testing.T) {
	s := example(t)
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide"})
	raw := s.source("双目标", "第一段\n\n第二段", guide, nil)
	s.refresh("succeeded")
	id := s.read("guide/双目标.md").TopicId
	a := &source.Classification{Key: "first", SchemaId: guide.ID.String(), Anchors: []string{"p1"}}
	b := &source.Classification{Key: "second", SchemaId: guide.ID.String(), Anchors: []string{"p2"}}
	replacePlacementTargets(s, raw, a, b)
	if run := s.refresh("failed"); !strings.Contains(run.Reason, "归类") {
		t.Fatal("split silently assigned to the first matching destination", run)
	}
	if pages := s.pages(); len(pages) != 1 || pages[0].TopicId != id {
		t.Fatal("failed split partly published", pages)
	}
	b.Topic = "独立说明"
	replacePlacementTargets(s, raw, a, b)
	s.refresh("succeeded")
	if first, extra := s.read("guide/双目标.md"), s.read("guide/独立说明.md"); first.TopicId != id || extra.TopicId == id || first.MarkdownBody != "第一段" || extra.MarkdownBody != "第二段" {
		t.Fatal("explicitly disambiguated destinations did not split safely", first, extra)
	}
}

func TestTopicOriginsScopeRoleCannotSilentlySelectAnotherEntity(t *testing.T) {
	s := example(t)
	product := s.schema(&domain.MetaSchema{Title: "产品", SchemaKey: "catalog"})
	service := s.schema(&domain.MetaSchema{Title: "服务", SchemaKey: "services"})
	left := &meta.PropertyDef{Key: "left", Label: "所属产品", ValueType: "relation", TargetType: product.ID.String(), Required: true, Applicability: true}
	right := &meta.PropertyDef{Key: "right", Label: "所属服务", ValueType: "relation", TargetType: service.ID.String(), Required: true}
	tier := &meta.PropertyDef{Key: "tier", Label: "等级", ValueType: "text", ValuePolicy: "strict", Options: "银卡\n金卡", Applicability: true}
	fields := []*meta.PropertyDef{left, right, tier}
	guide := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "guide", Properties: encodeSchema(t, fields)})
	s.source("同名", "产品正文", product, nil)
	s.source("同名", "服务正文", service, nil)
	raw := s.source("操作", "产品的操作", guide, map[string]string{"left": "同名", "right": "同名",
		"@scopes": `{"*":[{"subject":"同名","unrestricted":["tier"]}],"p1":[{}]}`})
	s.refresh("succeeded")
	a, b := s.read("catalog/同名.md"), s.read("services/同名.md")
	if got := s.read("guide/操作.md").Entries[0].Scopes[0].Subject; got != a.PageKey {
		t.Fatal("incorrect baseline owner", got)
	}
	left.Applicability, right.Applicability = false, true
	report := previewScopeFields(s, guide, fields)
	if reason := strings.Join(report.BlockedBy, " "); !strings.Contains(reason, "适用对象") || !strings.Contains(reason, "操作") {
		t.Fatal("missing actionable scope warning", report)
	}
	initial := guide.Properties
	guide.Properties = encodeSchema(t, fields)
	if _, err := s.updateMetaSchema(t.Context(), guide); err == nil {
		t.Fatal("a change of applicability field silently reassigned the step")
	}
	force := func(v string) {
		_, err := s.db.ExecContext(t.Context(), "UPDATE meta_schemas SET properties=? WHERE id=?", v, guide.ID.String())
		checkCall(t, err)
	}
	force(string(guide.Properties))
	s.refresh("failed")
	if got := s.read("guide/操作.md").Entries[0].Scopes[0].Subject; got != a.PageKey {
		t.Fatal("refresh changed the published owner", got)
	}
	force(string(initial))
	target := &source.Classification{SchemaId: guide.ID.String(), Values: map[string]string{"left": a.TopicId, "right": b.TopicId}}
	classifyScope(s, raw, target)
	s.schema(guide)
	s.refresh("succeeded")
	if got := s.read("guide/操作.md").Entries[0].Scopes[0].Subject; got != "" {
		t.Fatal("unknown owner inferred from the new page relation", got)
	}
	target.Conditions = []*source.ContextRow{{Anchor: "p1", Subject: b.TopicId, Unrestricted: []string{"tier"}}}
	classifyScope(s, raw, target)
	s.refresh("succeeded")
	if got := s.read("guide/操作.md").Entries[0].Scopes[0].Subject; got != b.PageKey {
		t.Fatal("freshly classified evidence not applied", got)
	}
}

func TestTopicOriginsScopeChangingCatalogCannotTransferUnrestricted(t *testing.T) {
	s := example(t)
	fields := []*meta.PropertyDef{{Key: "delivery", Label: "供货地区", ValueType: "text"}, {Key: "consult", Label: "咨询地区", ValueType: "text"}}
	service := s.schema(&domain.MetaSchema{Title: "服务", SchemaKey: "services", Properties: encodeSchema(t, fields)})
	station := s.source("东站", "服务地区", service, map[string]string{"delivery": "华东", "consult": "华西"})
	owner := &meta.PropertyDef{Key: "service", Label: "所属服务", ValueType: "relation", TargetType: service.ID.String(), Required: true, Applicability: true}
	area := &meta.PropertyDef{Key: "area", Label: "地区", ValueType: "text", RefRelationProp: "service.delivery", Applicability: true}
	fields = []*meta.PropertyDef{owner, area}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides", Properties: encodeSchema(t, fields)})
	raw := s.source("查询", "查询 ERR_AREA_SCOPE", guide, map[string]string{"service": "东站",
		"@scopes": `{"p1":[{"subject":"东站","unrestricted":["area"]}]}`})
	s.refresh("succeeded")
	id := s.read("services/东站.md").TopicId
	verify := func(value, property string) {
		t.Helper()
		got := s.query(&retrieve.SearchKnowledgeRequest{Query: "ERR_AREA_SCOPE", Subject: id, Conditions: map[string]string{"area": value}})
		if property == "" {
			if len(got.WikiHits)+len(got.RawHits) != 0 {
				t.Fatal("an unrelated catalog supplied applicability", value, got)
			}
			return
		}
		if len(got.WikiHits) != 1 || len(got.RawHits) != 1 {
			t.Fatal("lost current supported result", value, got)
		}
		for _, h := range []*retrieve.SearchHit{got.WikiHits[0], got.RawHits[0]} {
			if h.Coverage != "covered" || len(h.Support) != 1 || !strings.Contains(strings.Join(h.Support[0].Required, " "), "#field/"+property) {
				t.Fatal("wrong catalog evidence", property, h)
			}
		}
	}
	verify("华东", "delivery")
	verify("华西", "")
	area.RefRelationProp = "service.consult"
	report := previewScopeFields(s, guide, fields)
	if detail := strings.Join(report.BlockedBy, " "); !strings.Contains(detail, "地区") || !strings.Contains(detail, "查询") {
		t.Fatal("missing source path warning", report)
	}
	guide.Properties = encodeSchema(t, fields)
	if _, err := s.updateMetaSchema(t.Context(), guide); err == nil {
		t.Fatal("unrestricted statement migrated to a different catalog")
	}
	station.Config["delivery"] = "华南"
	s.saveAndSync(station)
	s.refresh("succeeded")
	verify("华东", "")
	verify("华南", "delivery")
	verify("华西", "")
	target := &source.Classification{SchemaId: guide.ID.String(), Values: map[string]string{"service": id}}
	classifyScope(s, raw, target)
	s.schema(guide)
	s.refresh("succeeded")
	verify("华西", "")
	target.Conditions = []*source.ContextRow{{Anchor: "p1", Subject: id, Values: map[string]string{"area": "华西"}}}
	classifyScope(s, raw, target)
	s.refresh("succeeded")
	verify("华西", "consult")
	verify("华南", "")
}

func TestTopicOriginsScopeAxisNeedsAllAffectedOriginals(t *testing.T) {
	s := example(t)
	f := &meta.PropertyDef{Key: "area", Label: "地区", ValueType: "text", Applicability: true}
	fields := []*meta.PropertyDef{f}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides", Properties: encodeSchema(t, fields)})
	empty := s.source("缺失", "没有交代地区", guide, nil)
	all := s.source("已明确", "定义范围内不限", guide, map[string]string{"@scopes": `{"p1":[{"unrestricted":["area"]}]}`})
	s.refresh("succeeded")
	f.Applicability = false
	if report := previewScopeFields(s, guide, fields); !strings.Contains(strings.Join(report.BlockedBy, " "), "地区") || report.PageCount != 2 {
		t.Fatal("silent removal of a condition", report)
	}
	change := &source.Classification{SchemaId: guide.ID.String()}
	empty.Tags = []string{"已整理"}
	s.saveAndSync(empty)
	classifyScope(s, all, change)
	if report := previewScopeFields(s, guide, fields); !strings.Contains(strings.Join(report.BlockedBy, " "), "缺失") {
		t.Fatal("a tag or a correction to another document erased a requirement", report)
	}
	// Simulate a target saved by a previous client. The actual publication
	// must use the exact historical observation, not just its old cursor.
	force := func(v string) {
		_, err := s.db.ExecContext(t.Context(), "UPDATE meta_schemas SET properties=? WHERE id=?", v, guide.ID.String())
		checkCall(t, err)
	}
	force(string(encodeSchema(t, fields)))
	if run := s.refresh("failed"); !strings.Contains(run.Reason, "地区") {
		t.Fatal("missing frozen scope diagnosis", run)
	}
	force(string(guide.Properties))
	empty.Config["content"] = "原文已修订，操作明确适用于全部地区"
	s.saveAndSync(empty)
	if report := previewScopeFields(s, guide, fields); len(report.BlockedBy) > 0 {
		t.Fatal("new source revisions cannot retire the old restriction", report)
	}
	guide.Properties = encodeSchema(t, fields)
	s.schema(guide)
	s.refresh("succeeded")
	if pages := s.pages(); len(pages) != 2 {
		t.Fatal("scope correction lost the existing pages", pages)
	}
}

// A normal edit hides the old listing until publication. Comparing a new
// revision with its authorized predecessor cannot restore that listing.
func TestTopicOriginsScopeRequiresAuthorizedReplacements(t *testing.T) {
	s := example(t)
	f := &meta.PropertyDef{Key: "area", Label: "地区", ValueType: "text", Applicability: true}
	fields := []*meta.PropertyDef{f}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides", Properties: encodeSchema(t, fields)})
	doc := s.source("旧标题不得显示", "仅改名保留此段", guide, nil)
	s.refresh("succeeded")
	old, err := s.work.Read(t.Context(), s.space, doc.ID.String(), "")
	checkCall(t, err)
	f.Applicability = false
	doc.Name = "当前可读文件"
	s.saveAndSync(doc)
	preview := func() string {
		t.Helper()
		report := previewScopeFields(s, guide, fields)
		text := strings.Join(report.BlockedBy, " ")
		if report.PageCount != 0 || len(report.ReviewPageKeys)+len(report.ImpactedPageKeys) != 0 || strings.Contains(text, old.Name) {
			t.Fatal("hidden page disclosed in a scope preview", report)
		}
		return text
	}
	if reason := preview(); !strings.Contains(reason, "地区") || !strings.Contains(reason, doc.Name) {
		t.Fatal("renaming an original excused an unchanged condition", reason)
	}
	doc.Config["content"] = "已经修订的适用说明"
	head := s.saveAndSync(doc)
	if reason := preview(); reason != "" {
		t.Fatal("authorized correction rejected", reason)
	}
	alias := &meta.MetaSchema{Id: guide.ID.String(), Version: guide.Version, SchemaKey: guide.SchemaKey,
		Kind: guide.Kind, Title: guide.Title, InstancePolicy: "suggested", InstanceList: "新主题", Properties: fields}
	report, err := s.work.PreviewEvolution(t.Context(), &meta.PreviewEvolutionRequest{SpaceId: s.space, Proposed: alias})
	checkCall(t, err)
	if reason := strings.Join(report.BlockedBy, " "); !strings.Contains(reason, "同步后重试") || strings.Contains(reason, old.Name) {
		t.Fatal("a corrected scope also authorized identity edits", report)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := s.db.ExecContext(t.Context(), sql, args...)
		checkCall(t, err)
	}
	blocked := func() {
		t.Helper()
		if reason := preview(); !strings.Contains(reason, "同步后重试") || strings.Contains(reason, doc.Name) {
			t.Fatal("incomplete or unauthorized source did not block anonymously", reason)
		}
	}
	id := doc.ID.String()
	exec("INSERT INTO source_obligations VALUES(?,?,?,'','input','','')", s.space, id, id)
	blocked()
	exec("DELETE FROM source_obligations WHERE space_id=? AND source_id=?", s.space, id)
	parent := s.source("连接器", "父级记录", nil, nil)
	exec("INSERT INTO connector_items VALUES(?,'doc',?,'remote','','page','active')", parent.ID.String(), id)
	exec("INSERT INTO source_obligations VALUES(?,?,'doc','','access:review','','')", s.space, parent.ID.String())
	blocked()
	exec("DELETE FROM source_obligations WHERE space_id=? AND source_id=?", s.space, parent.ID.String())
	exec("UPDATE sources SET status=2 WHERE id=?", id)
	blocked()
	exec("UPDATE sources SET status=1,sync_cursor='missing' WHERE id=?", id)
	blocked()
	exec("UPDATE sources SET sync_cursor=? WHERE id=?", head, id)
	if reason := preview(); reason != "" {
		t.Fatal("recovered revision remained blocked", reason)
	}
	exec("DELETE FROM source_metadata WHERE source_id=? AND cursor=?", id, old.Cursor)
	blocked()
}

func TestTopicOriginsScopeMixedReplacements(t *testing.T) {
	s := example(t)
	f := &meta.PropertyDef{Key: "area", Label: "地区", ValueType: "text", Applicability: true}
	fields := []*meta.PropertyDef{f}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides", Properties: encodeSchema(t, fields)})
	first := s.source("文件甲", "第一项操作", guide, map[string]string{"topic": "共同标题"})
	second := s.source("文件乙", "第二项操作", guide, map[string]string{"topic": "共同标题"})
	s.refresh("succeeded")
	f.Applicability = false
	first.Config["content"] = "第一项操作已修订"
	s.saveAndSync(first)
	check := func(want string) {
		t.Helper()
		report := previewScopeFields(s, guide, fields)
		reason := strings.Join(report.BlockedBy, " ")
		if !strings.Contains(reason, want) || want == "" && reason != "" {
			t.Fatalf("wanted %q, got %+v", want, report)
		}
	}
	check("地区")
	second.Config["content"] = "第二项操作已修订"
	s.saveAndSync(second)
	check("")
	_, err := s.db.ExecContext(t.Context(), "INSERT INTO source_obligations VALUES(?,?,?,'','input','','')",
		s.space, second.ID.String(), second.ID.String())
	checkCall(t, err)
	check("同步后重试")
}
