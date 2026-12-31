package biz

import (
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestTopicOriginsSeparateAutomaticAndDeclared(t *testing.T) {
	p := &publicationPlan{}
	implicit := Snapshot{ID: "doc", Route: "line", Name: "同名"}
	event := &blueprint{Id: "catalog", Kind: "record"}
	named := &blueprint{Id: "catalog", Kind: "entity", InstancePolicy: "free"}
	doc, _, _ := p.identify(named, implicit)
	row, _, _ := p.identify(event, implicit)
	declared := implicit
	declared.Attributes = map[string]string{"event_id": "doc#line"}
	manual, _, _ := p.identify(event, declared)
	seen := map[identity]bool{doc: true, row: true, manual: true}
	if len(seen) != 3 || topicSlugLabel(row.name) != topicSlugLabel(manual.name) {
		t.Fatal("same payload in distinct origins", seen)
	}
	for _, text := range []string{"document:doc#line", "event:doc#line", doc.name, row.name, manual.name, "E:document:doc#line"} {
		declared.Attributes["topic"] = text
		id, _, ok := p.identify(named, declared)
		if !ok || seen[id] {
			t.Fatal("entered text impersonated an automatic key", text, id)
		}
		seen[id] = true
	}
	if name := entityName("普通名称"); name != "普通名称" {
		t.Fatal("changed existing business key", name)
	}
}

func TestTopicOriginsRequireIdentityAtRedirectDestination(t *testing.T) {
	p := ordinaryTopic()
	r := p.registry["topic"]
	p.current["new"] = &candidate{page: &domain.WikiPage{PageKey: "new", TopicId: "other"}}
	p.redirects[r.Key] = "through"
	p.redirects["through"] = "new"
	if !p.missingPrior(r) {
		t.Fatal("another topic accepted through a redirect")
	}
	p.current["new"].page.TopicId = r.ID
	if p.missingPrior(r) {
		t.Fatal("valid continuation lost")
	}
	p.current["new"].page.Archived = true
	if !p.missingPrior(r) {
		t.Fatal("an archive substituted for a retained topic")
	}
}

func TestTopicOriginsCannotSplitASurvivingAlias(t *testing.T) {
	p := ordinaryTopic()
	old := p.old["guide/print.md"]
	p.byID["old"] = old
	c := &candidate{page: &domain.WikiPage{SchemaId: "guide"}, documents: []inputDocument{{
		snap: p.frozen["doc"], previous: Publication{ID: "old", Cursor: "version"},
	}}}
	if p.checkSourceTopics(c, "other") == nil {
		t.Fatal("silently switched subjects")
	}
	if err := p.checkSourceTopics(c, "topic"); err != nil {
		t.Fatal(err)
	}
	c.documents[0].snap.Cursor = "changed"
	if err := p.checkSourceTopics(c, "other"); err != nil {
		t.Fatal("explicit reclassification blocked", err)
	}
}

func TestTopicOriginsRetainReservationsDuringAbsence(t *testing.T) {
	p := ordinaryTopic()
	p.schema.published["guide"].InstanceList = "printer|打印机\nmonitor|显示器"
	p.registry["hidden"] = topicRow{"hidden", "guide", "monitor", "guide/monitor.md", false}
	p.current["guide/print.md"] = &candidate{page: p.old["guide/print.md"], previous: p.old["guide/print.md"]}
	for _, names := range []string{"printer|打印机|monitor|显示器", "printer|打印机|显示器\nmonitor"} {
		p.schema.queued["guide"].InstanceList = names
		if p.planTopics() == nil {
			t.Fatal("hidden reservation silently transferred", names)
		}
	}
	p.schema.queued["guide"].InstanceList = "printer|打印机\nscreen|monitor|显示器"
	if err := p.planTopics(); err != nil || p.nextRegistry["hidden"].Name != "screen" || p.nextRegistry["hidden"].Key != "guide/monitor.md" {
		t.Fatal("one-to-one rename lost the dormant registration", p.nextRegistry, err)
	}
}

func TestTopicOriginsImplicitDocumentReturningUnderACanonicalName(t *testing.T) {
	p := ordinaryTopic()
	p.registry["held"] = topicRow{"held", "guide", documentOrigin + "raw#line", "guide/held.md", false}
	lookup := map[identity]string{{"guide", documentOrigin + "raw#line"}: "held"}
	c := &candidate{schema: p.schema.queued["guide"], page: &domain.WikiPage{SchemaId: "guide", IdentityKey: "new"},
		documents: []inputDocument{{snap: Snapshot{ID: "raw", Route: "line"}}}}
	if id, err := p.returningDocument(c, "", lookup); err != nil || id != "held" {
		t.Fatal("returning source was rekeyed", id, err)
	}
	if _, err := p.returningDocument(c, "topic", lookup); err == nil {
		t.Fatal("two names now identify the same topic")
	}
	c.documents[0].snap.Route = "different"
	if id, err := p.returningDocument(c, "topic", lookup); err != nil || id != "topic" {
		t.Fatal("different route used held identity", id, err)
	}
}

func TestTopicOriginsSameSchemaRebuildComparesTheOriginalRelation(t *testing.T) {
	e := orderPlan(1)
	p := planFor("s", e)
	f := propertyByKey(e.queued["guide"], "item")
	snap := Snapshot{ID: "raw", Cursor: "v"}
	p.pointers["raw"] = Publication{ID: "guide", Cursor: "v"}
	p.byID["guide"] = &domain.WikiPage{SchemaId: "guide", SourceRefs: []string{"raw@v#p1"}, Attributes: map[string]string{"item": "old"},
		AttributeFacts: definitionJSON([]*wiki.AttributeFact{{Key: "item", Value: "old", Evidence: []string{"raw@v#field/item"}}})}
	p.old["old"] = &domain.WikiPage{PageKey: "old", TopicId: "a", SchemaId: "product"}
	p.current["old"] = &candidate{page: p.old["old"]}
	other := &candidate{page: &domain.WikiPage{PageKey: "new", TopicId: "b", SchemaId: "product", Title: "同名"}}
	p.current["new"] = other
	p.identity[identity{"product", "同名"}] = other
	if _, err := p.resolveRelation(snap, f, "同名"); err == nil {
		t.Fatal("newly declared subject took over an unchanged reference")
	}
	p.nextRegistry = topicRegistry{"a": {ID: "a", Schema: "product", Key: "old"}}
	if got, err := p.resolveRelation(snap, f, "a"); err != nil || got != "old" {
		t.Fatal("lost explicit reference", got, err)
	}
	snap.Cursor = "v2"
	if got, err := p.resolveRelation(snap, f, "同名"); err != nil || got != "new" {
		t.Fatal("a new original may select another owner", got, err)
	}
}

func TestTopicOriginsNamesIncludeEveryTitleAndPreferStableIDs(t *testing.T) {
	p := planFor("s", orderPlan(1))
	p.schema.queued["product"].InstanceList = "甲|北"
	f := propertyByKey(p.schema.queued["guide"], "item")
	p.nextRegistry = topicRegistry{}
	for id, title := range map[string]string{"a": "甲", "b": "甲", "c": "北"} {
		key := "catalog/" + id + ".md"
		p.current[key] = &candidate{page: &domain.WikiPage{PageKey: key, TopicId: id, SchemaId: "product", Title: title}}
		p.nextRegistry[id] = topicRow{ID: id, Key: key, Schema: "product"}
	}
	for _, label := range []string{"甲", "北"} {
		if _, err := p.relationTarget(f, label); err == nil {
			t.Fatal("ambiguous title or alias accepted", label)
		}
	}
	for _, label := range []string{"a", "catalog/a.md"} {
		got, err := p.relationTarget(f, label)
		if err != nil || got.page.TopicId != "a" {
			t.Fatal("exact selection lost", label, got, err)
		}
	}
}

func TestTopicOriginsHiddenReferencesNeverFallBackToDisplayNames(t *testing.T) {
	const id = "3e7757b2-6511-4d52-8f7f-c2560a5105bd"
	const other = "74061a80-1304-46c5-8e2c-b7f320a3c031"
	q := &searchSet{topicKeys: map[string]string{"b": "B"}, entities: map[string]*subjectValues{"B": {schema: &blueprint{Id: "product"}}},
		aliases: map[string][]string{id: {"B"}, other: {"B"}, "catalog/a.md": {"B"}, "北": {"B"}}}
	c := &factCatalog{topics: map[string]servingTopic{"b": {key: "B"}}, retired: map[string]bool{id: true}}
	f := &property{TargetType: "product"}
	for _, raw := range []string{id, other, "catalog/a.md"} {
		if q.factOwner(c, factKey{Owner: "b"}, raw) || q.sameSubject("B", raw) {
			t.Fatal("display name impersonated an unavailable reference", raw)
		}
		if _, err := q.entity(f, raw); err == nil {
			t.Fatal("raw owner accepted an unavailable reference", raw)
		}
	}
	q.topicKeys[id] = "A"
	q.entities["A"] = &subjectValues{schema: &blueprint{Id: "product"}}
	if !q.sameSubject("A", id) || q.factOwner(c, factKey{Owner: "b"}, id) || !q.sameSubject("B", "北") {
		t.Fatal("exact lookup or plain aliases broken")
	}
}
