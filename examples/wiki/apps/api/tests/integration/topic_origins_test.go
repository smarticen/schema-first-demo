package integration

import (
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func TestTopicOriginsSeparateConflictingNames(t *testing.T) {
	s := example(t)
	thing := s.schema(&domain.MetaSchema{Title: "对象", SchemaKey: "objects"})
	record := s.schema(&domain.MetaSchema{Title: "变更记录", SchemaKey: "events", Kind: "record"})
	doc := s.source("自动主题", "只属于自动主题", thing, nil)
	event := s.source("自动记录", "只属于自动记录", record, nil)
	manual := s.source("手填记录", "只属于手填记录", record, map[string]string{"event_id": "R-2"})
	s.source("特殊名称", "手填业务名称", thing, map[string]string{"topic": "document:" + manual.ID.String()})
	s.refresh("succeeded")
	before := s.pages()
	if len(before) != 4 {
		t.Fatal(before)
	}
	s.source("手填碰巧同名", "另一份对象说明", thing, map[string]string{"topic": "document:" + doc.ID.String()})
	s.source("手填碰巧同号", "另一份原始记录", record, map[string]string{"event_id": event.ID.String()})
	s.refresh("succeeded")
	if pages := s.pages(); len(pages) != 6 {
		t.Fatal("automatic and explicit identities collided", pages)
	}
	for _, old := range before {
		got := s.read(old.PageKey)
		if got.Id != old.ID.String() || got.TopicId != old.TopicId || len(got.Entries) != 1 || len(got.Entries[0].Evidence) != 1 {
			t.Fatalf("lost registration or folded independent evidence for %s: %+v", old.Title, got)
		}
		var key string
		checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT identity_key FROM topic_registry WHERE space_id=? AND topic_id=?", s.space, old.TopicId).Scan(&key))
		if key == "" || key != got.IdentityKey || key != old.IdentityKey {
			t.Fatalf("display and registry disagree: %+v %s", got, key)
		}
	}
}

func TestTopicOriginsRecoverWithdrawnRegistration(t *testing.T) {
	s := example(t)
	schema := s.schema(&domain.MetaSchema{Title: "事件", SchemaKey: "events", Kind: "record"})
	raw := s.source("初次", "旧原件", schema, map[string]string{"event_id": "business:id"})
	s.refresh("succeeded")
	initial := s.pages()[0]
	checkCall(t, s.deleteSource(t.Context(), raw.ID))
	if len(s.pages()) != 0 {
		t.Fatal("withdrawn page still visible")
	}
	s.source("新原件", "续报", schema, map[string]string{"event_id": "business:id"})
	s.refresh("succeeded")
	if pages := s.pages(); len(pages) != 1 || pages[0].TopicId != initial.TopicId || pages[0].Title != "新原件" {
		t.Fatal("a temporary absence handed the topic to a new identity", pages)
	}
}

func previewAliases(s scenario, schema *domain.MetaSchema, aliases string) *meta.SchemaChange {
	s.Helper()
	change, err := s.work.PreviewEvolution(s.Context(), &meta.PreviewEvolutionRequest{
		SpaceId: s.space, Proposed: &meta.MetaSchema{Id: schema.ID.String(), Version: schema.Version, Kind: schema.Kind, SchemaKey: schema.SchemaKey,
			Title: schema.Title, InstancePolicy: schema.InstancePolicy, InstanceList: aliases},
	})
	checkCall(s.T, err)
	return change
}

func TestTopicOriginsAliasCollapseBlockedBeforeSave(t *testing.T) {
	s := example(t)
	schema := s.schema(&domain.MetaSchema{Title: "对象", SchemaKey: "objects", InstancePolicy: "strict", InstanceList: "甲\n乙"})
	s.source("甲", "甲的原稿", schema, nil)
	s.source("乙", "乙的原稿", schema, nil)
	s.refresh("succeeded")
	a, b := s.read("objects/甲.md"), s.read("objects/乙.md")
	change := previewAliases(s, schema, "甲|乙")
	detail := strings.Join(change.BlockedBy, " ")
	if !strings.Contains(detail, "甲") || !strings.Contains(detail, "乙") || change.PageCount != 2 {
		t.Fatal("no explicit collision impact", change)
	}
	schema.InstanceList = "甲|乙"
	if _, err := s.updateMetaSchema(t.Context(), schema); err == nil {
		t.Fatal("two published topics folded")
	}
	if len(s.inspect().Pending) != 0 || s.read(a.PageKey).TopicId != a.TopicId || s.read(b.PageKey).TopicId != b.TopicId {
		t.Fatal("unsafe alias edit modified committed output or pending goal")
	}
	// Independently enforce the same invariant during publication.
	_, err := s.db.ExecContext(t.Context(), "UPDATE meta_schemas SET instance_list=? WHERE id=?", schema.InstanceList, schema.ID.String())
	checkCall(t, err)
	s.refresh("failed")
	if s.read(a.PageKey).TopicId != a.TopicId || s.read(b.PageKey).TopicId != b.TopicId || len(s.inspect().Pending) != 1 {
		t.Fatal("post-save verification dropped the old page or discarded the pending change")
	}
}

func TestTopicOriginsAliasSwapCannotRetargetAnIncomingAssociation(t *testing.T) {
	s := example(t)
	products := s.schema(&domain.MetaSchema{Title: "产品", SchemaKey: "products", InstancePolicy: "strict", InstanceList: "甲|北\n乙|南"})
	owner := &meta.PropertyDef{Key: "owner", Label: "所属产品", ValueType: "relation", TargetType: products.ID.String(), Required: true}
	guides := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides", Properties: encodeSchema(t, []*meta.PropertyDef{owner})})
	s.source("甲", "甲的原稿", products, nil)
	s.source("乙", "乙的原稿", products, nil)
	origin := s.source("安装", "操作说明", guides, map[string]string{"owner": "北"})
	s.refresh("succeeded")
	before := s.read("products/甲.md")
	swap := "甲|南\n乙|北"
	change := previewAliases(s, products, swap)
	if detail := strings.Join(change.BlockedBy, " "); !strings.Contains(detail, "所属产品") || !strings.Contains(detail, "安装") {
		t.Fatal("incoming alias drift was not visible", change)
	}
	products.InstanceList = swap
	if _, err := s.updateMetaSchema(t.Context(), products); err == nil {
		t.Fatal("unchanged source was redirected to another product")
	}
	origin.Config["owner"] = before.TopicId
	s.saveAndSync(origin)
	s.refresh("succeeded")
	s.schema(products)
	s.refresh("succeeded")
	if got := s.read("guides/安装.md").Attributes["owner"]; got != before.PageKey {
		t.Fatal("explicit selection did not survive a safe alias update", got)
	}
}

func TestTopicOriginsAliasCannotClaimWithdrawnSubject(t *testing.T) {
	s := example(t)
	schema := s.schema(&domain.MetaSchema{Title: "对象", SchemaKey: "objects", InstancePolicy: "strict", InstanceList: "甲\n乙"})
	s.source("甲", "甲的原稿", schema, nil)
	raw := s.source("乙", "乙的原稿", schema, nil)
	s.refresh("succeeded")
	id := s.read("objects/乙.md").TopicId
	checkCall(t, s.deleteSource(t.Context(), raw.ID))
	if len(s.pages()) != 1 {
		t.Fatal("the withdrawn subject is still visible")
	}
	change := previewAliases(s, schema, "甲|乙")
	if detail := strings.Join(change.BlockedBy, " "); !strings.Contains(detail, "未发布") || strings.Contains(detail, "乙") {
		t.Fatal("hidden registration was either ignored or disclosed", change)
	}
	schema.InstanceList = "甲\n新名|乙"
	s.schema(schema)
	s.refresh("succeeded")
	s.source("乙", "恢复的原件", schema, nil)
	s.refresh("succeeded")
	for _, page := range s.pages() {
		if page.Title == "新名" && page.TopicId == id {
			return
		}
	}
	t.Fatal("unambiguous rename did not retain the withdrawn registration")
}

func TestTopicOriginsFullRefreshCannotRedirectAnUnchangedSource(t *testing.T) {
	s := example(t)
	product := s.schema(&domain.MetaSchema{Title: "产品", SchemaKey: "catalog"})
	owner := &meta.PropertyDef{Key: "owner", Label: "所属产品", ValueType: "relation", TargetType: product.ID.String(), Required: true}
	guide := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "guide", Properties: encodeSchema(t, []*meta.PropertyDef{owner})})
	s.source("甲", "最初的自动主题", product, nil)
	raw := s.source("安装", "属于最初的产品", guide, map[string]string{"owner": "甲"})
	s.refresh("succeeded")
	original := s.read("catalog/甲.md")
	installed := s.read("guide/安装.md")
	if installed.Attributes["owner"] != original.PageKey {
		t.Fatal("initial title was not resolved", installed)
	}
	s.source("另一款产品", "新产品有显式业务名", product, map[string]string{"topic": "甲"})
	run, err := s.work.Refresh(t.Context(), s.space, true, nil)
	checkCall(t, err)
	if run.State != "failed" || !strings.Contains(run.Reason, "所属产品") {
		t.Fatal("unchanged reference switched to a new topic when rebuilding", run)
	}
	if len(s.pages()) != 2 || s.read(installed.PageKey).Attributes["owner"] != original.PageKey || s.read(original.PageKey).TopicId != original.TopicId {
		t.Fatal("a rejected mapping replaced part of the previous release")
	}
	raw.Config["owner"] = original.TopicId
	s.saveAndSync(raw)
	run, err = s.work.Refresh(t.Context(), s.space, true, nil)
	checkCall(t, err)
	if run.State != "succeeded" || len(s.pages()) != 3 || s.read(installed.PageKey).Attributes["owner"] != original.PageKey {
		t.Fatal("explicit selection should allow both products", run)
	}
}

func TestTopicOriginsInitialAmbiguousReferenceNeedsAnExplicitSelection(t *testing.T) {
	s := example(t)
	product := s.schema(&domain.MetaSchema{Title: "产品", SchemaKey: "catalog"})
	owner := &meta.PropertyDef{Key: "owner", Label: "所属产品", ValueType: "relation", TargetType: product.ID.String(), Required: true}
	guide := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "guide", Properties: encodeSchema(t, []*meta.PropertyDef{owner})})
	s.source("甲", "自动主题", product, nil)
	s.source("另一款产品", "手填名称", product, map[string]string{"topic": "甲"})
	s.refresh("succeeded")
	if len(s.pages()) != 2 {
		t.Fatal("two distinct products must exist")
	}
	wanted := s.pages()[0]
	doc := s.source("安装", "手册正文", guide, map[string]string{"owner": "甲"})
	run := s.refresh("failed")
	if !strings.Contains(run.Reason, "不同的主题") {
		t.Fatal("missing disambiguation", run)
	}
	doc.Config["owner"] = wanted.TopicId
	s.saveAndSync(doc)
	s.refresh("succeeded")
	if got := s.read("guide/安装.md").Attributes["owner"]; got != wanted.PageKey {
		t.Fatal("different topic", got)
	}
}

func TestTopicOriginsScopeCannotSwapWithinUnchangedOwnerSet(t *testing.T) {
	s := example(t)
	product := s.schema(&domain.MetaSchema{Title: "产品", SchemaKey: "catalog", InstancePolicy: "strict", InstanceList: "甲|北\n乙|南"})
	owner := &meta.PropertyDef{Key: "owner", Label: "所属产品", ValueType: "relation", TargetType: product.ID.String(), Required: true, Multiple: true, Applicability: true}
	guide := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "guide", Properties: encodeSchema(t, []*meta.PropertyDef{owner})})
	s.source("甲", "甲的说明", product, nil)
	s.source("乙", "乙的说明", product, nil)
	doc := s.source("入门", "仅对甲适用", guide, map[string]string{"@values": `{"owner":["甲","乙"]}`, "@scopes": `{"p1":[{"subject":"北"}]}`})
	s.refresh("succeeded")
	a := s.read("catalog/甲.md")
	const swap = "甲|南\n乙|北"
	report := previewAliases(s, product, swap)
	if !strings.Contains(strings.Join(report.BlockedBy, " "), "适用对象") {
		t.Fatal("owner set hid scope drift", report)
	}
	setTarget := func(list string) {
		_, err := s.db.ExecContext(t.Context(), "UPDATE meta_schemas SET instance_list=? WHERE id=?", list, product.ID.String())
		checkCall(t, err)
	}
	setTarget(swap)
	s.refresh("failed")
	if got := s.read("guide/入门.md").Entries[0].Scopes[0].Subject; got != a.PageKey {
		t.Fatal("a reused page was reassigned", got)
	}
	setTarget(product.InstanceList)
	doc.Config["@scopes"] = `{"p1":[{"subject":"` + a.TopicId + `"}]}`
	s.saveAndSync(doc)
	s.refresh("succeeded")
	product.InstanceList = swap
	s.schema(product)
	s.refresh("succeeded")
	if got := s.read("guide/入门.md").Entries[0].Scopes[0].Subject; got != a.PageKey {
		t.Fatal("stable ID changed", got)
	}
}

func TestTopicOriginsFactFilterDoesNotFallBackToAnotherTitle(t *testing.T) {
	s := example(t)
	model := switchType(s)
	old := s.source("甲", "旧产品", model, nil)
	s.refresh("succeeded")
	first := s.read("settings/甲.md")
	s.source("新产品", factBlock(switchClaim("$page", "稳定", "支持")), model, map[string]string{"topic": first.TopicId})
	s.refresh("succeeded")
	var own string
	for _, page := range s.pages() {
		if page.TopicId != first.TopicId {
			own = page.TopicId
		}
	}
	if own == "" {
		t.Fatal("missing new topic")
	}
	q := switchRequest(own, "稳定")
	q.Subject = own
	s.decision(q, "certain", "支持")
	q.Subject = first.TopicId
	s.decision(q, "incomplete", "")
	checkCall(t, s.deleteSource(t.Context(), old.ID))
	s.decision(q, "incomplete", "")
	q.Subject = own
	s.decision(q, "certain", "支持")
}
