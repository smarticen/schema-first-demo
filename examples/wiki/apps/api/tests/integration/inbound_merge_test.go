package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func loadTarget(s scenario, t *domain.MetaSchema) *domain.MetaSchema {
	s.Helper()
	current, err := s.deps.MetaSchema.GetMetaSchema(s.Context(), t.ID)
	checkCall(s.T, err)
	return current
}

func confirmInbound(s scenario, from, to *domain.MetaSchema, token string) error {
	s.Helper()
	_, err := s.work.RetireSchema(s.Context(), &meta.RetireSchemaRequest{
		SpaceId: s.space, Id: from.ID.String(), Version: from.Version, Strategy: "merge", TargetId: to.ID.String(), MergeReview: token,
	})
	return err
}

func restoreInbound(s scenario, from *domain.MetaSchema) error {
	s.Helper()
	for _, c := range s.inspect().Pending {
		if c.SchemaId != from.ID.String() {
			continue
		}
		_, err := s.work.RetireSchema(s.Context(), &meta.RetireSchemaRequest{
			SpaceId: s.space, Id: from.ID.String(), Version: c.TargetVersion, Strategy: "restore",
		})
		return err
	}
	s.Fatal("missing pending retirement")
	return nil
}

func inboundReceipt(s scenario, from, to *domain.MetaSchema) string {
	s.Helper()
	report := previewBlueprintMerge(s, from, to)
	if len(report.BlockedBy) > 0 || report.CoverageToken == "" {
		s.Fatalf("missing merge receipt %+v", report)
	}
	return report.CoverageToken
}

func TestBlueprintInboundMergeReceiptAndUndo(t *testing.T) {
	s := example(t)
	a := s.schema(&domain.MetaSchema{Title: "旧会员卡", SchemaKey: "a"})
	b := s.schema(&domain.MetaSchema{Title: "新会员卡", SchemaKey: "b"})
	c := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "c"})
	s.source("周末卡", "周末凭证", a, nil)
	s.refresh("succeeded")
	if report := previewBlueprintMerge(s, a, b); report.CoverageToken != "" || len(report.BlockedBy) > 0 {
		t.Fatal(report)
	}
	link := &meta.PropertyDef{Key: "item", Label: "所属卡", ValueType: "relation", TargetType: a.ID.String()}
	c.Properties = encodeSchema(t, []*meta.PropertyDef{link})
	c = s.schema(c)
	if confirmInbound(s, a, b, "") == nil {
		t.Fatal("relation appeared after preview")
	}
	stale := inboundReceipt(s, a, b)
	c.Properties = json.RawMessage("[]")
	c = s.schema(c)
	if confirmInbound(s, a, b, stale) == nil {
		t.Fatal("relation disappeared after preview")
	}
	c.Properties = encodeSchema(t, []*meta.PropertyDef{link})
	c = s.schema(c)
	if confirmInbound(s, a, b, stale) == nil {
		t.Fatal("the same edge was re-created after preview")
	}
	token := inboundReceipt(s, a, b)
	checkCall(t, confirmInbound(s, a, b, token))
	c = loadTarget(s, c)
	var fields []*meta.PropertyDef
	checkCall(t, json.Unmarshal(c.Properties, &fields))
	if fields[0].TargetType != b.ID.String() {
		t.Fatal("missing rewire")
	}
	fields[0].Label = "会员卡类型"
	fields = append(fields, &meta.PropertyDef{Key: "other", Label: "额外关联", ValueType: "relation", TargetType: b.ID.String()})
	c.Title = "商户指南"
	c.Properties = encodeSchema(t, fields)
	c = s.schema(c)
	checkCall(t, restoreInbound(s, a))
	c = loadTarget(s, c)
	checkCall(t, json.Unmarshal(c.Properties, &fields))
	if c.Title != "商户指南" || fields[0].Label != "会员卡类型" || fields[0].TargetType != a.ID.String() || fields[1].TargetType != b.ID.String() {
		t.Fatal("manual change overwritten", fields)
	}
	s.refresh("succeeded")
}

func TestBlueprintInboundOrderedUndoAndReview(t *testing.T) {
	s := example(t)
	a := s.schema(&domain.MetaSchema{Title: "旧会员卡", SchemaKey: "a"})
	b := s.schema(&domain.MetaSchema{Title: "新会员卡", SchemaKey: "b"})
	s.source("周末卡", "周末凭证", a, nil)
	s.refresh("succeeded")
	owner := s.read("a/周末卡.md").TopicId
	a.OrderedSets = encodeSchema(t, []*meta.OrderedSet{ownerSet(owner, 1, "银卡", "金卡")})
	a = s.schema(a)
	link := &meta.PropertyDef{Key: "item", Label: "所属卡", ValueType: "relation", TargetType: a.ID.String(), Required: true}
	c := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "c",
		Properties: encodeSchema(t, []*meta.PropertyDef{link, gradeProperty(owner, 1, "item")}),
		Questions:  encodeSchema(t, []*meta.QuestionDef{{Id: "discount", Label: "折扣", Meaning: "可以参与折扣吗？", OwnerRelation: "item", PrimaryKind: "member", PrimaryField: "levels", OrderedSetId: "grades"}}),
	})
	s.source("说明", "使用须知", c, map[string]string{"item": "周末卡"})
	s.refresh("succeeded")
	checkCall(t, confirmInbound(s, a, b, inboundReceipt(s, a, b)))
	b = loadTarget(s, b)
	changed := ownerSet(owner, 1, "银卡", "金卡")
	changed.Label = "商户新名称"
	b.OrderedSets = encodeSchema(t, []*meta.OrderedSet{changed})
	b = s.schema(b)
	if err := restoreInbound(s, a); err == nil || !strings.Contains(err.Error(), "已有修改") {
		t.Fatal("manual edit silently lost", err)
	}
	if !strings.Contains(string(loadTarget(s, b).OrderedSets), "商户新名称") {
		t.Fatal("partial rollback")
	}
	b.OrderedSets = a.OrderedSets
	b = s.schema(b)
	approval(s, loadTarget(s, c))
	checkCall(t, restoreInbound(s, a))
	if loadTarget(s, c).CoverageReview != "" || string(loadTarget(s, b).OrderedSets) != "[]" {
		t.Fatal("stale review or transferred order survived undo")
	}
	a = loadTarget(s, a)
	b = loadTarget(s, b)
	checkCall(t, confirmInbound(s, a, b, inboundReceipt(s, a, b)))
	s.refresh("failed")
	if s.read("c/说明.md").Attributes["item"] != "a/周末卡.md" {
		t.Fatal("unreviewed link went live")
	}
	approval(s, loadTarget(s, c))
	s.refresh("succeeded")
	if s.read("c/说明.md").Attributes["item"] != "b/周末卡.md" || s.read("a/周末卡.md").TopicId != owner {
		t.Fatal("lost original relation")
	}
}

func TestBlueprintInboundDynamicClaimSurvivesTwoMerges(t *testing.T) {
	s := example(t)
	entity := s.schema(&domain.MetaSchema{Title: "平台", SchemaKey: "platform", Properties: json.RawMessage(`[{"key":"labels","value_type":"text","multiple":true,"required":true}]`)})
	link := &meta.PropertyDef{Key: "item", Label: "所属平台", ValueType: "relation", TargetType: entity.ID.String(), Required: true}
	series := &meta.PropertyDef{Key: "series", Label: "系列", ValueType: "text", RefRelationProp: "item.labels"}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide", Properties: encodeSchema(t, []*meta.PropertyDef{link, series}),
		Questions: json.RawMessage(`[{"id":"switch","label":"开关状态","primary_kind":"text","primary_field":"series","owner_relation":"item"}]`)})
	s.source("发行说明", "原始登记", entity, map[string]string{"topic": "A", "@values": `{"labels":["春季","秋季"]}`})
	s.refresh("succeeded")
	owner := s.read("platform/a.md").TopicId
	claim := strings.Replace(switchClaim("$page", "春季", "开"), "$topic", owner, 1)
	s.source("启用", factBlock(claim), guide, map[string]string{"item": "A", "series": "春季"})
	s.refresh("succeeded")
	query := switchRequest(s.read("guide/启用.md").TopicId, "春季")
	query.Fact.OwnerId = owner
	query.EvidenceBudget = 3
	s.decision(query, "certain", "开")
	for _, key := range []string{"second", "third"} {
		to := s.schema(&domain.MetaSchema{Title: key, SchemaKey: key})
		checkCall(t, confirmInbound(s, entity, to, inboundReceipt(s, entity, to)))
		s.refresh("succeeded")
		entity = loadTarget(s, to)
		if s.read("platform/a.md").TopicId != owner || s.read("guide/启用.md").Attributes["item"] != key+"/a.md" {
			t.Fatal("lost owner", key)
		}
		s.decision(query, "certain", "开")
	}
}

func TestBlueprintInboundShadowedOwnerFailsClosed(t *testing.T) {
	for _, when := range []string{"before", "after"} {
		t.Run(when, func(t *testing.T) {
			s := example(t)
			a := s.schema(&domain.MetaSchema{Title: "平台", SchemaKey: "a"})
			b := s.schema(&domain.MetaSchema{Title: "设备", SchemaKey: "b"})
			link := &meta.PropertyDef{Key: "item", Label: "所属平台", ValueType: "relation", TargetType: a.ID.String(), Required: true}
			guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide", Properties: encodeSchema(t, []*meta.PropertyDef{link})})
			s.source("同名", "第一份说明", a, nil)
			doc := s.source("启用", "请查看说明", guide, map[string]string{"item": "同名"})
			shadow := func() { s.source("登记表", "另一个主体", b, map[string]string{"topic": "同名"}) }
			if when == "before" {
				shadow()
			}
			s.refresh("succeeded")
			owner := s.read("a/同名.md").TopicId
			if when == "before" {
				report := previewBlueprintMerge(s, a, b)
				if !strings.Contains(strings.Join(report.BlockedBy, " "), "不同的主题") || report.CoverageToken != "" {
					t.Fatal("canonical name took over a title-only link", report)
				}
				doc.Config["item"] = "a/同名.md"
				s.saveAndSync(doc)
				s.refresh("succeeded")
				checkCall(t, confirmInbound(s, a, b, inboundReceipt(s, a, b)))
				s.refresh("succeeded")
				actual := s.read("guide/启用.md").Attributes["item"]
				if s.read(actual).TopicId != owner {
					t.Fatal("explicit page reference lost the owner")
				}
				return
			}
			checkCall(t, confirmInbound(s, a, b, inboundReceipt(s, a, b)))
			shadow()
			s.refresh("failed")
			if s.read("guide/启用.md").Attributes["item"] != "a/同名.md" || s.read("a/同名.md").TopicId != owner {
				t.Fatal("stale preview changed active owner")
			}
		})
	}
}

func TestBlueprintInboundChoiceRequiresOriginalEvidence(t *testing.T) {
	s := example(t)
	f := &meta.PropertyDef{Key: "choices", Label: "季节", ValueType: "text"}
	a := s.schema(&domain.MetaSchema{Title: "平台", SchemaKey: "a", Properties: encodeSchema(t, []*meta.PropertyDef{f})})
	b := s.schema(&domain.MetaSchema{Title: "设备", SchemaKey: "b"})
	link := &meta.PropertyDef{Key: "item", Label: "所属平台", ValueType: "relation", TargetType: a.ID.String(), Required: true}
	choice := &meta.PropertyDef{Key: "choice", Label: "适用季节", ValueType: "text", RefRelationProp: "item.choices"}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide", Properties: encodeSchema(t, []*meta.PropertyDef{link, choice})})
	raw := s.source("周末卡", "季节：春季\n\n周末凭证", a, nil)
	s.source("说明", "使用须知", guide, map[string]string{"item": "周末卡", "choice": "春季"})
	s.refresh("succeeded")
	f.Label = "可用季节"
	a.Properties = encodeSchema(t, []*meta.PropertyDef{f})
	a = s.schema(a)
	s.refresh("succeeded")
	if s.read("a/周末卡.md").Attributes["choices"] != "春季" {
		t.Fatal("original historical label not bound")
	}
	report := previewBlueprintMerge(s, a, b)
	if !strings.Contains(strings.Join(report.BlockedBy, " "), "无法从原稿") || report.CoverageToken != "" {
		t.Fatal("target silently lost dynamic choices", report)
	}
	raw.Config["choices"] = "春季"
	s.saveAndSync(raw)
	s.refresh("succeeded")
	checkCall(t, confirmInbound(s, a, b, inboundReceipt(s, a, b)))
	s.refresh("succeeded")
	if s.read("b/周末卡.md").Attributes["choices"] != "春季" {
		t.Fatal("explicit key lost")
	}
}
