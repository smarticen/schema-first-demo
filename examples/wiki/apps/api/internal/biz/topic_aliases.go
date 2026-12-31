package biz

import (
	"strings"
)

// A withdrawn projection has no addressable source route. Its registered
// business name still has an owner. Carry a unique rename, but refuse to
// split its aliases or assign its new name to a second registered topic.
type aliasEdit struct {
	names     map[string]string
	ambiguous map[string]bool
}

func (a aliasEdit) current(name string) string {
	if title := a.names[strings.TrimPrefix(name, entityOrigin)]; title != "" {
		return entityName(title)
	}
	return name
}

func (e *evolution) aliasEdits() map[string]aliasEdit {
	result := map[string]aliasEdit{}
	for id, old := range e.published {
		target := e.queued[id]
		if move := e.retired[id]; move.strategy == "merge" {
			target = e.queued[move.target]
		}
		if target == nil || old.Kind != "entity" || target.Kind != "entity" || !identityChanges(old.InstanceList, target.InstanceList) {
			continue
		}
		before, _ := dictionary(old.InstanceList)
		names, _ := dictionary(target.InstanceList)
		edit := aliasEdit{names, map[string]bool{}}
		for alias, prior := range before {
			from := entityName(prior)
			if now := names[alias]; now != "" && entityName(now) != edit.current(from) {
				edit.ambiguous[from] = true
			}
		}
		result[id] = edit
	}
	return result
}

func (p *publicationPlan) registerNames() (map[identity]string, error) {
	edits := p.schema.aliasEdits()
	lookup := map[identity]string{}
	for id, t := range p.nextRegistry {
		if t.Retired || t.Name == "" {
			continue
		}
		if edit, changed := edits[t.Schema]; changed && p.old[t.Key] == nil {
			if edit.ambiguous[t.Name] {
				return nil, invalid("别名会改绑当前未发布的已登记主题，请先恢复来源并核对原稿归类")
			}
			t.Name = edit.current(t.Name)
			p.nextRegistry[id] = t
		}
		key := identity{t.Schema, t.Name}
		if lookup[key] != "" {
			return nil, invalid("别名会合并两个已登记主题，其中有主题当前未发布。请先恢复来源并保留各自的名称")
		}
		lookup[key] = t.ID
	}
	return lookup, nil
}

// A previously implicit entity can gain a canonical name during a hold.
// The returning original still identifies its own document and route.
func (p *publicationPlan) returningDocument(c *candidate, id string, lookup map[identity]string) (string, error) {
	if c.schema == nil || c.schema.Kind != "entity" || strings.HasPrefix(c.page.IdentityKey, documentOrigin) {
		return id, nil
	}
	for _, doc := range c.documents {
		if strings.TrimSpace(doc.snap.Attributes["topic"]) != "" {
			continue
		}
		old := lookup[identity{c.page.SchemaId, documentOrigin + doc.snap.pointer()}]
		if old == "" || p.old[p.registry[old].Key] != nil {
			continue
		}
		if id != "" && id != old {
			return "", invalid("恢复的原稿与另一个已登记主题重名，请核对所属主题后再发布")
		}
		id = old
	}
	return id, nil
}
