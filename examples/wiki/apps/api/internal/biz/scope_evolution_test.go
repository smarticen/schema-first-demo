package biz

import (
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestTopicOriginsScopeRekeyRequiresUniqueDestinationAndUnusedIdentity(t *testing.T) {
	p := planFor("s", orderPlan(1))
	prior := &domain.WikiPage{PageKey: "C", SchemaId: "guide", TopicId: "guide-a", IdentityKey: documentOrigin + "raw"}
	old := Snapshot{Space: "s", ID: "raw", Cursor: "v1", Content: "步骤一\n\n步骤二"}
	a, b := old, old
	a.Route, a.Cursor, a.Selection = "left", "v2", []string{"p1"}
	b.Route, b.Cursor, b.Selection = "right", "v2", []string{"p2"}
	base := p.makePlacement(old, prior, nil)
	left := p.makePlacement(a, &domain.WikiPage{SchemaId: "guide", IdentityKey: documentOrigin + a.pointer()}, nil)
	right := p.makePlacement(b, &domain.WikiPage{SchemaId: "guide", IdentityKey: documentOrigin + b.pointer()}, nil)
	if p.pairPlacements([]scopePlacement{base}, []scopePlacement{left, right}) == nil {
		t.Fatal("a raw slot split without naming the new topic")
	}
	key := identity{"guide", left.page.IdentityKey}
	p.byIdentity[key] = "reserved"
	if p.pairPlacements([]scopePlacement{base}, []scopePlacement{left}) == nil {
		t.Fatal("a previously reserved identity was reused")
	}
	delete(p.byIdentity, key)
	foreign := left
	foreign.snap.Space = "other"
	if err := p.pairPlacements([]scopePlacement{base}, []scopePlacement{foreign}); err != nil || len(p.priorPlacements) != 0 {
		t.Fatal("a different space participated in matching", err)
	}
	if err := p.pairPlacements([]scopePlacement{base}, []scopePlacement{left}); err != nil || p.priorPlacements[a.pointer()].pointer() != old.pointer() {
		t.Fatal("unambiguous continuation was not bound", err)
	}
}

func TestTopicOriginsScopeRoleChecksEveryContinuingRow(t *testing.T) {
	e := orderPlan(1)
	p := planFor("s", e)
	before, after := e.published["guide"], e.queued["guide"]
	old := &property{Key: "left", Label: "关联产品", ValueType: "relation", TargetType: "product", Applicability: true}
	next := &property{Key: "right", Label: "关联方案", ValueType: "relation", TargetType: "other", Applicability: true}
	before.Properties, after.Properties = []*property{old}, []*property{next}
	p.pointers["raw#slot"] = Publication{ID: "guide", Cursor: "v"}
	p.byID["guide"] = &domain.WikiPage{PageKey: "C", SchemaId: "guide", SourceRefs: []string{"raw@v#p1"}, Attributes: map[string]string{"left": "A"},
		AttributeFacts: definitionJSON([]*wiki.AttributeFact{{Key: "left", Value: "A", Evidence: []string{"raw@v#field/slot/left"}}})}
	p.old["A"] = &domain.WikiPage{PageKey: "A", TopicId: "product-a", SchemaId: "product", Title: "同名"}
	p.old["D"] = &domain.WikiPage{PageKey: "D", TopicId: "other-d", SchemaId: "other", Title: "同名"}
	for key, page := range p.old {
		p.current[key] = &candidate{page: page}
	}
	raw := Snapshot{ID: "raw", Cursor: "v", Route: "slot", Attributes: map[string]string{"left": "同名", "right": "同名"}}
	for _, row := range []string{
		`{"*":[{"subject":"同名"}]}`,
		`{"*":[{"subject":"同名","unrestricted":["tier"]}],"p1":[{}]}`,
		`{"p1":[{},{"subject":"同名","unknown":["tier"]}]}`,
		`{"p1":[{"subject":"同名","values":{"tier":"银卡"}}]}`,
	} {
		raw.Attributes["@scopes"] = row
		if err := p.checkScopeLayout(raw, after); err == nil {
			t.Fatal("transferred a continuing scope to a different topic", row)
		}
	}
	p.history["raw@v"] = Snapshot{ID: "raw", Cursor: "v", Route: "slot", Content: "原来的操作说明", Attributes: raw.Attributes}
	raw.Cursor = "corrected"
	if err := p.checkScopeLayout(raw, after); err != nil {
		t.Fatal("a newly classified source must be validated as new evidence", err)
	}
	raw.Cursor = "v"
	next.TargetType = "product"
	if err := p.checkScopeLayout(raw, after); err != nil {
		t.Fatal("same stable topic, different field", err)
	}
	delete(raw.Attributes, "right")
	if err := p.checkScopeLayout(raw, after); err == nil {
		t.Fatal("new field did not actually link this topic")
	}
	raw.Attributes["right"] = "同名"
	before.Properties = nil
	if err := p.checkScopeLayout(raw, after); err == nil {
		t.Fatal("unresolved historical label acquired a new owner")
	}
}

func TestTopicOriginsScopeCursorAloneCannotReleaseOldStatements(t *testing.T) {
	p := planFor("s", orderPlan(1))
	p.pointers["raw#slot"] = Publication{ID: "guide", Cursor: "v1"}
	p.byID["guide"] = &domain.WikiPage{SchemaId: "guide"}
	before, after := p.schema.published["guide"], p.schema.queued["guide"]
	before.Properties = []*property{{Key: "area", ValueType: "text", Applicability: true, RefRelationProp: "service.delivery"}}
	after.Properties = []*property{{Key: "area", ValueType: "text", Applicability: true, RefRelationProp: "service.consult"}}
	old := Snapshot{Space: "s", ID: "raw", Cursor: "v1", Content: "步骤一\n\n其他说明", Attributes: map[string]string{
		"@targets": `[{"key":"slot","schema_id":"guide","anchors":["p1"],"conditions":[{"anchor":"p1","unrestricted":["area","tier"]}]}]`,
	}}
	p.history["raw@v1"] = old
	now := Snapshot{Space: "s", ID: "raw", Route: "slot", Cursor: "v2", Name: "新标题", Content: "修改过的说明\n\n步骤一",
		Selection: []string{"p2"}, Attributes: map[string]string{"@scopes": `{"*":[{"values":{"tier":"金卡"},"unrestricted":["area"]}]}`}}
	if err := p.checkScopeLayout(now, after); err == nil {
		t.Fatal("title, position, other paragraph or another field waived the declaration")
	}
	now.Attributes["@scopes"] = `{"p2":[{"values":{"area":"华西"}}]}`
	if err := p.checkScopeLayout(now, after); err != nil {
		t.Fatal("a new declaration was not allowed to be checked", err)
	}
	now.Attributes["@scopes"] = `{"p2":[{"unrestricted":["area"]}]}`
	now.Content = "修改过的说明\n\n新步骤"
	if err := p.checkScopeLayout(now, after); err != nil {
		t.Fatal("a genuinely revised paragraph was not allowed", err)
	}
	old.Space = "elsewhere"
	p.history["raw@v1"] = old
	if err := p.checkScopeLayout(now, after); err == nil {
		t.Fatal("trusted foreign evidence")
	}
	delete(p.history, "raw@v1")
	if err := p.checkScopeLayout(now, after); err == nil {
		t.Fatal("missing approved history silently authorized migration")
	}
}

func TestTopicOriginsScopeDeclaredAxisKeepsItsOriginalPath(t *testing.T) {
	p := planFor("s", orderPlan(1))
	p.pointers["raw"] = Publication{ID: "guide", Cursor: "v"}
	p.byID["guide"] = &domain.WikiPage{SchemaId: "guide"}
	before, after := p.schema.published["guide"], p.schema.queued["guide"]
	old := &property{Key: "edition", Label: "服务范围", ValueType: "text", Applicability: true, RefRelationProp: "service.delivery"}
	next := *old
	before.Properties = []*property{old}
	after.Properties = []*property{&next}
	raw := Snapshot{ID: "raw", Cursor: "v", Attributes: map[string]string{}}
	for _, declaration := range []string{
		`{"*":[{"unrestricted":["edition"]}]}`,
		`{"p1":[{"unknown":["edition"]}]}`,
		`{"p1":[{"values":{"edition":"华东"}}]}`,
		`{"*":[{"values":{"edition":"华东"}}]}`,
	} {
		raw.Attributes["@scopes"] = declaration
		for _, ref := range []string{"service.consult", "alternate.delivery", ""} {
			next.RefRelationProp = ref
			if err := p.checkScopeLayout(raw, after); err == nil {
				t.Fatal("silently substituted a declared catalog", ref, declaration)
			}
		}
		next.ValueType = "date"
		if err := p.checkScopeLayout(raw, after); err == nil {
			t.Fatal("reinterpreted text as a date", declaration)
		}
		next = *old
		next.Label = "调整显示名"
		if err := p.checkScopeLayout(raw, after); err != nil {
			t.Fatal("display-only edit affected condition identity", err)
		}
	}
	next.RefRelationProp = "service.consult"
	raw.Attributes["@scopes"] = `{"p1":[{"values":{"other":"东站"}}]}`
	if err := p.checkScopeLayout(raw, after); err != nil {
		t.Fatal("unrelated axis was incorrectly frozen", err)
	}
}

func TestTopicOriginsScopeOmissionIsNotUnconditional(t *testing.T) {
	p := planFor("s", orderPlan(1))
	p.pointers["raw"] = Publication{ID: "guide", Cursor: "v"}
	p.byID["guide"] = &domain.WikiPage{SchemaId: "guide"}
	before, after := p.schema.published["guide"], p.schema.queued["guide"]
	owner := &property{Key: "left", ValueType: "relation", TargetType: "product", Applicability: true}
	axis := &property{Key: "tier", Label: "等级", ValueType: "text", Applicability: true}
	raw := Snapshot{ID: "raw", Cursor: "v", Attributes: map[string]string{}}
	for _, row := range []string{"", `{"p1":[{}]}`, `{"p1":[{"subject":""}]}`, `{"*":[{"unrestricted":["tier"]}]}`, `{"*":[{"unknown":["tier"]}]}`} {
		raw.Attributes["@scopes"] = row
		before.Properties = []*property{owner, axis}
		after.Properties = []*property{axis}
		if err := p.checkScopeLayout(raw, after); err == nil {
			t.Fatal("removed owner from an unknown row", row)
		}
		after.Properties = []*property{owner}
		if err := p.checkScopeLayout(raw, after); err == nil {
			t.Fatal("removed an old axis", row)
		}
		before.Properties = []*property{axis}
		after.Properties = []*property{axis, owner}
		if err := p.checkScopeLayout(raw, after); err != nil {
			t.Fatal("adding an unfilled owner should only narrow", row, err)
		}
	}
}
