package biz

import (
	"example.com/wiki/internal/domain"
	"testing"
)

func ordinaryTopic() *publicationPlan {
	old := &blueprint{Id: "guide", Title: "手册", Kind: "entity"}
	next := *old
	next.Properties = []*property{{Key: "optional", ValueType: "text"}}
	p := planFor("space", &evolution{queued: definitions{"guide": &next}, published: definitions{"guide": old}, retired: map[string]retirement{}})
	p.registry = topicRegistry{"topic": {"topic", "guide", "printer", "guide/print.md", false}}
	p.old["guide/print.md"] = &domain.WikiPage{SpaceId: p.space, PageKey: "guide/print.md", SchemaId: "guide", TopicId: "topic", IdentityKey: "printer", SourceRefs: []string{"doc@version#p1"}}
	p.frozen["doc"] = Snapshot{ID: "doc", Cursor: "version", Space: p.space, Content: "安装说明"}
	return p
}

func TestMissingOrdinaryTopicBlocksOptionalExtension(t *testing.T) {
	p := ordinaryTopic()
	if len(p.strategies) != 1 || p.strategies["guide"] != "lazy" {
		t.Fatal("expected an otherwise compatible extension", p.strategies)
	}
	if err := p.planTopics(); err == nil {
		t.Fatal("lost topic with only ordinary body text")
	}
	// An unrelated concurrent input must not make omission legal.
	p.frozen["extra"] = Snapshot{ID: "extra", Space: p.space, Cursor: "v2", Content: "新材料"}
	if err := p.planTopics(); err == nil {
		t.Fatal("unrelated input hid prior omission")
	}
	old := p.old["guide/print.md"]
	p.current[old.PageKey] = &candidate{page: old, previous: old, keep: true}
	if err := p.planTopics(); err != nil {
		t.Fatal(err)
	}
	if topic := p.nextRegistry["topic"]; topic.Key != old.PageKey || topic.Schema != old.SchemaId || topic.Retired {
		t.Fatal(topic)
	}
}

func TestMergeCannotOmitOrStealTopic(t *testing.T) {
	p := ordinaryTopic()
	target := &blueprint{Id: "next", Title: "新手册", Kind: "entity"}
	p.schema.queued = definitions{"next": target}
	p.schema.retired["guide"] = retirement{"merge", "next"}
	if err := p.planTopics(); err == nil {
		t.Fatal("accepted an incomplete merge")
	}
	old := p.old["guide/print.md"]
	p.byID["old"] = old
	c := &candidate{schema: target, page: &domain.WikiPage{PageKey: "next/print.md", SchemaId: "next", IdentityKey: "printer"}, documents: []inputDocument{{snap: p.frozen["doc"], previous: Publication{ID: "old"}}}}
	p.current[c.page.PageKey] = c
	if err := p.planTopics(); err != nil || c.page.TopicId != "topic" {
		t.Fatal("lost ID", c.page, err)
	}
	p.registry["other"] = topicRow{"other", "next", "printer", "next/previous.md", false}
	if err := p.planTopics(); err == nil {
		t.Fatal("two existing topics assigned to one page")
	}
	delete(p.registry, "other")
	c.previous = old
	p.schema.retired["guide"] = retirement{"merge", "different"}
	if err := p.planTopics(); err == nil {
		t.Fatal("topic reassigned outside declared merger")
	}
}
