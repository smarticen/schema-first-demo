package biz

import (
	"slices"
	"strings"

	gen "example.com/wiki/internal/biz"
)

// Business names are normalized to lower case. Reserve upper-case tags
// for the distinct origins of generated and explicitly named topics.
const (
	documentOrigin = "document:D:"
	entityOrigin   = "E:"
	eventOrigin    = "R:"
	declaredOrigin = "V:"
)

func entityName(label string) string {
	key := normalized(label)
	if strings.HasPrefix(key, "event:") || strings.HasPrefix(key, "document:") {
		return entityOrigin + key
	}
	return key
}

func recordName(s Snapshot) string {
	if id := strings.TrimSpace(s.Attributes["event_id"]); id != "" {
		return declaredOrigin + id
	}
	return eventOrigin + s.pointer()
}

// Address slugs may have the same spelling. Only tagged identity keys
// distinguish an automatically assigned event from a declared business ID.
func topicSlugLabel(key string) string {
	switch {
	case strings.HasPrefix(key, eventOrigin):
		return "event:" + strings.TrimPrefix(key, eventOrigin)
	case strings.HasPrefix(key, declaredOrigin):
		return "event:" + strings.TrimPrefix(key, declaredOrigin)
	default:
		return strings.TrimPrefix(key, entityOrigin)
	}
}

// The public key and title can change. An unchanged published observation
// cannot be assigned to a different topic by moving an alias between rows.
func (p *publicationPlan) checkSourceTopics(c *candidate, id string) error {
	for _, doc := range c.documents {
		old := p.byID[doc.previous.ID]
		if old == nil || old.Archived || old.SchemaId == "" || old.TopicId == "" {
			continue
		}
		if old.SchemaId == c.page.SchemaId && doc.previous.Cursor == doc.snap.Cursor && old.TopicId != id {
			return p.aliasConflict(old, c.page)
		}
	}
	return nil
}

func (p *publicationPlan) visibleTopic(page *gen.WikiPage) string {
	if page != nil && slices.Contains(p.schema.pages[page.SchemaId], page.PageKey) {
		return "「" + page.Title + "」"
	}
	return ""
}

func (p *publicationPlan) aliasConflict(old, next *gen.WikiPage) error {
	detail := p.visibleTopic(old)
	if other := p.visibleTopic(p.old[next.PageKey]); detail != "" && other != "" && other != detail {
		detail += "和" + other
	}
	return invalid("调整名称或别名会改绑已登记主题" + detail + "，请分别保留各自的名称，或先核对原稿归类")
}
