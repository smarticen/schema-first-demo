package biz

import (
	"context"
	"maps"
	"slices"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"
)

// The registry is independent of the set of currently readable pages.
// A merge can replace the page and address, but never its subject.
type topicRow struct {
	ID, Schema, Name, Key string
	Retired               bool
}
type topicRegistry map[string]topicRow

func loadTopics(ctx context.Context, db gen.Statements, space string) (topicRegistry, error) {
	rows := topicRegistry{}
	err := readRows(db.Q(ctx).TopicRegistry(ctx, space)).each(func(record queries.TopicRegistryRow) error {
		var t topicRow
		t.ID, t.Schema, t.Name, t.Key, t.Retired = record.TopicID, record.SchemaID, record.IdentityKey, record.PageKey, record.Retired != 0
		rows[t.ID] = t
		return nil
	})
	return rows, err
}

func (p *publicationPlan) loadRegistry(ctx context.Context, work *Workspace) error {
	registry, err := loadTopics(ctx, work.store, p.space)
	if err != nil {
		return err
	}
	p.registry = registry
	return nil
}

func (p *publicationPlan) reserveAddresses() {
	for _, r := range p.registry {
		// A tombstone has an empty destination, but is still a reservation.
		_, reserved := p.redirects[r.Key]
		if !r.Retired && r.Name != "" && p.old[r.Key] == nil && !reserved {
			p.byIdentity[identity{r.Schema, r.Name}] = r.Key
		}
	}
}

func (p *publicationPlan) planTopics() error {
	p.nextRegistry = maps.Clone(p.registry)
	if p.nextRegistry == nil {
		p.nextRegistry = topicRegistry{}
	}
	lookup, err := p.registerNames()
	if err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(p.current)) {
		c := p.current[key]
		if c.page.Archived {
			continue
		}
		id, err := p.inheritTopic(c, lookup)
		if err != nil {
			return err
		}
		if err := p.checkSourceTopics(c, id); err != nil {
			return err
		}
		c.page.TopicId = id
		p.nextRegistry[id] = topicRow{id, c.page.SchemaId, c.page.IdentityKey, key, false}
	}
	if err := p.completeTopics(); err != nil {
		return err
	}
	return p.validateTopics()
}

func (p *publicationPlan) inheritTopic(c *candidate, lookup map[identity]string) (string, error) {
	id := lookup[identity{c.page.SchemaId, c.page.IdentityKey}]
	if c.previous != nil && c.previous.TopicId != "" {
		id = c.previous.TopicId
	}
	id, err := p.mergedTopic(c, id)
	if err != nil {
		return "", err
	}
	id, err = p.returningDocument(c, id, lookup)
	if err != nil {
		return "", err
	}
	if id == "" {
		return uuid.NewString(), nil
	}
	r, ok := p.registry[id]
	if !ok || r.Retired {
		return "", invalid("退役主题不能复用")
	}
	if r.Schema != c.page.SchemaId && !p.mergedInto(r.Schema, c.page.SchemaId) {
		return "", invalid("主题只能迁移到明确指定的合并类型")
	}
	return id, nil
}

func (p *publicationPlan) mergedTopic(c *candidate, id string) (string, error) {
	for _, doc := range c.documents {
		old := p.byID[doc.previous.ID]
		if old == nil || old.TopicId == "" || old.SchemaId == c.page.SchemaId {
			continue
		}
		if !p.mergedInto(old.SchemaId, c.page.SchemaId) {
			continue
		}
		if id != "" && id != old.TopicId {
			return "", invalid("合并将覆盖另一个已登记主题，请先消歧")
		}
		id = old.TopicId
	}
	return id, nil
}

// An untyped source card is only a carrier. Explicit history expansion
// may give its material a new, typed topic. Keep its old registration
// separate and never let this exception authorize a typed migration.
func (p *publicationPlan) classifiedCarriers() map[string]bool {
	covered := map[string]bool{}
	for _, c := range p.current {
		if c.page.SchemaId == "" || c.page.Archived {
			continue
		}
		for _, doc := range c.documents {
			old := p.byID[doc.previous.ID]
			if old != nil && old.SchemaId == "" && old.IdentityKey == doc.snap.ID && p.mayClassify(doc.snap, doc.previous, c.schema) {
				covered[old.TopicId] = true
			}
		}
	}
	return covered
}

func (p *publicationPlan) completeTopics() error {
	classified := p.classifiedCarriers()
	for id, prior := range p.registry {
		if prior.Retired {
			continue
		}
		exit := p.schema.retired[prior.Schema]
		switch exit.strategy {
		case "archive", "delete":
			prior.Retired = true
			p.nextRegistry[id] = prior
		case "merge":
			next := p.nextRegistry[id]
			if next.Schema == exit.target {
				continue
			}
			if p.old[prior.Key] != nil {
				return invalid("合并遗漏已登记主题，请核对所有原稿")
			}
			// A hidden theme has no readable body to rebuild. Retain its
			// identity and transfer its registry row along the same edge.
			next.Schema = exit.target
			p.nextRegistry[id] = next
		default:
			if !classified[id] && p.missingPrior(prior) {
				return invalid("结构变化遗漏了未退役主题")
			}
		}
	}
	return nil
}

func (p *publicationPlan) missingPrior(r topicRow) bool {
	old := p.old[r.Key]
	if old == nil || old.Archived {
		return false
	}
	if dst := p.current[p.redirect(r.Key)]; dst != nil && !dst.page.Archived && dst.page.TopicId == r.ID {
		return false
	}
	for _, ref := range old.SourceRefs {
		id, cursor, _ := splitRef(ref)
		snap, ok := p.frozen[id]
		if ok && snap.Cursor == cursor && !p.skipped[id] {
			return true
		}
	}
	return len(old.SourceRefs) == 0
}

func (p *publicationPlan) validateTopics() error {
	if err := p.matchRegistry(); err != nil {
		return err
	}
	names := map[identity]bool{}
	types := map[string]string{}
	for id, t := range p.nextRegistry {
		if t.Retired {
			continue
		}
		name := identity{t.Schema, t.Name}
		if t.Name != "" && names[name] {
			return invalid("跨类型合并的主题存在同名歧义")
		}
		names[name] = true
		types[id] = t.Schema
	}
	return p.schema.verifyOwners(types)
}

func (p *publicationPlan) matchRegistry() error {
	seen := map[string]bool{}
	for _, c := range p.current {
		if c.page.Archived {
			continue
		}
		id := c.page.TopicId
		row, registered := p.nextRegistry[id]
		if !registered || id == "" || seen[id] || row.Retired || row.Key != c.page.PageKey || row.Schema != c.page.SchemaId {
			return invalid("页面主题标识缺失、退役或重复")
		}
		seen[id] = true
	}
	return nil
}

func (p *publicationPlan) persistTopics(ctx context.Context, db gen.Statements) error {
	for _, id := range slices.Sorted(maps.Keys(p.nextRegistry)) {
		before, ok := p.registry[id]
		t := p.nextRegistry[id]
		if t == before {
			continue
		}
		var err error
		switch {
		case t.Retired:
			err = ops.SpaceID(p.space).RetireTopic(ctx, db.Q(ctx), id)
		case !ok:
			err = db.Q(ctx).NewTopic(ctx, queries.NewTopicParams{
				SpaceID:     p.space,
				TopicID:     id,
				SchemaID:    t.Schema,
				IdentityKey: t.Name,
				PageKey:     t.Key,
			})
		default:
			err = db.Q(ctx).RenameTopic(ctx, queries.RenameTopicParams{
				SchemaID:    t.Schema,
				IdentityKey: t.Name,
				PageKey:     t.Key,
				SpaceID:     p.space,
				TopicID:     id,
			})
		}
		if err != nil {
			return err
		}
	}
	return nil
}
