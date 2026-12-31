package biz

import (
	"context"
	"maps"
	"slices"

	"github.com/samber/lo"

	"example.com/wiki/internal/domain"
	ops "example.com/wiki/internal/operations"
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

func loadTopics(ctx context.Context, db domain.Statements, space string) (topicRegistry, error) {
	rows, err := db.Q(ctx).TopicRegistry(ctx, space)
	if err != nil {
		return topicRegistry{}, err
	}
	return lo.SliceToMap(rows, func(r queries.TopicRegistryRow) (string, topicRow) {
		return r.TopicID, topicRow{r.TopicID, r.SchemaID, r.IdentityKey, r.PageKey, r.Retired != 0}
	}), nil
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
	p.nextRegistry = lo.Assign(p.registry)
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
		if old == nil || old.TopicId == "" || old.SchemaId == c.page.SchemaId || !p.mergedInto(old.SchemaId, c.page.SchemaId) {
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
			if next.Schema != exit.target && p.old[prior.Key] != nil {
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

func (r topicRegistry) types() map[string]string {
	result := make(map[string]string, len(r))
	for id, t := range r {
		if !t.Retired {
			result[id] = t.Schema
		}
	}
	return result
}

func (p *publicationPlan) validateTopics() error {
	if err := p.matchRegistry(); err != nil {
		return err
	}
	names := map[identity]bool{}
	for _, t := range p.nextRegistry {
		if t.Retired {
			continue
		}
		name := identity{t.Schema, t.Name}
		if t.Name != "" && names[name] {
			return invalid("跨类型合并的主题存在同名歧义")
		}
		names[name] = true
	}
	return p.schema.verifyOwners(p.nextRegistry.types())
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

func (p *publicationPlan) persistTopics(ctx context.Context, db domain.Statements) error {
	for _, id := range slices.Sorted(maps.Keys(p.nextRegistry)) {
		before, ok := p.registry[id]
		t := p.nextRegistry[id]
		if t == before {
			continue
		}
		topic := ops.SpaceID(p.space).PageKey(t.Key).IdentityKey(t.Name).SchemaID(t.Schema).TopicID(id)
		var err error
		switch {
		case t.Retired:
			err = ops.SpaceID(p.space).RetireTopic(ctx, db.Q(ctx), id)
		case !ok:
			err = topic.NewTopic(ctx, db.Q(ctx))
		default:
			err = topic.RenameTopic(ctx, db.Q(ctx))
		}
		if err != nil {
			return err
		}
	}
	return nil
}
