package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"example.com/wiki/app/internal/criteria"
	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

// One space is selected at the transaction boundary. The wire selector
// contains the remaining five components of the unique fact identity.
type factKey struct {
	Topic    string            `json:"topic_id"`
	Question string            `json:"question_id"`
	Owner    string            `json:"owner_id"`
	Primary  *meta.Point       `json:"primary"`
	Axes     []*meta.Dimension `json:"axes,omitempty"`
}

func (k factKey) identity() string { return string(definitionJSON(k)) }

type factRecord struct {
	Key        factKey
	Value      string
	Occurrence string
	Joint      []string
	Needs      []factNeed
}
type evidenceSnapshot struct {
	// Remaining source routes at an initial-import checkpoint.
	Deferred map[string]deferredRoute `json:",omitempty"`
	Sources  map[string]string
	Pending  map[string]string
	Rows     map[string][]factRecord
	// The first expansion must survive more than one reviewed revision.
	Observed map[string][]*meta.Point
	// Preserve the original resolution of the local $page reference even when its topic retires.
	Bindings map[string]string
}

func newEvidence() *evidenceSnapshot {
	return &evidenceSnapshot{Sources: map[string]string{}, Pending: map[string]string{}, Rows: map[string][]factRecord{}, Observed: map[string][]*meta.Point{}, Bindings: map[string]string{}}
}

type servingTopic struct {
	schema, key, title string
	attrs              map[string]string
	facts              []*wiki.AttributeFact
}
type factCatalog struct {
	*criteria.Catalog
	topics      map[string]servingTopic
	carriers    map[string][]string
	retired     map[string]bool
	definitions definitions
}

func newFactCatalog(types definitions, registry topicRegistry) (*factCatalog, error) {
	checked, err := criteria.New(types)
	if err != nil {
		return nil, invalid(err.Error())
	}
	c := &factCatalog{checked, map[string]servingTopic{}, map[string][]string{}, map[string]bool{}, types}
	for id, t := range registry {
		c.retired[id] = t.Retired
	}
	return c, nil
}

func (c *factCatalog) addRef(ref, topic string) {
	if topic != "" {
		c.carriers[ref] = uniqueAppend(c.carriers[ref], topic)
	}
}

func (c *factCatalog) read(ctx context.Context, db gen.Statements, space string) error {
	byPage := map[string]string{}
	err := readRows(db.Q(ctx).ServingTopics(ctx, space)).each(func(record queries.ServingTopicsRow) error {
		var id, attrs, raw string
		var t servingTopic
		id = record.TopicID
		t.schema = record.SchemaID
		t.key = record.PageKey
		t.title = record.Title
		attrs = record.Attributes
		raw = record.AttributeFacts
		if err := json.Unmarshal([]byte(attrs), &t.attrs); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &t.facts); err != nil {
			return err
		}
		c.topics[id] = t
		byPage[t.key] = id
		return nil
	})
	if err != nil {
		return err
	}
	return readRows(db.Q(ctx).PublishedReferences(ctx, space)).each(func(record queries.PublishedReferencesRow) error {
		c.addRef(record.SourceID+"@"+record.Cursor+"#"+record.Anchor, byPage[record.PageKey])
		return nil
	})
}

func (c *factCatalog) checkOwner(k factKey) error {
	t, ok := c.topics[k.Topic]
	if !ok {
		return invalid("主题未发布或身份不明")
	}
	def, ok := c.Question(k.Question)
	if !ok || c.Schema(k.Question) != t.schema {
		return invalid("问题未登记到声明指定的主题类型")
	}
	if def.OwnerRelation == "" {
		if k.Topic != k.Owner {
			return invalid("问题所属对象须为主题自身")
		}
		return nil
	}
	owner, ok := c.topics[k.Owner]
	field := propertyByKey(c.definitions[t.schema], def.OwnerRelation)
	if !ok || field == nil || owner.schema != field.TargetType || !slices.Contains(choices(t.attrs[def.OwnerRelation]), owner.key) {
		return invalid("问题声明的所属对象与当前实际关联不符")
	}
	return nil
}

func (c *factCatalog) normalize(k factKey) (factKey, error) {
	if err := c.checkOwner(k); err != nil {
		return k, err
	}
	axes, err := c.Normalize(k.Question, k.Owner, k.Primary, k.Axes)
	if err != nil {
		return k, invalid(err.Error())
	}
	k.Axes = axes
	return k, c.checkQuestionValues(k)
}

func (o occurrence) identity() string {
	return string(definitionJSON([]any{declarationParser, o.Joint[0], o.Index}))
}

func (c *factCatalog) locate(o occurrence, pinned string) (factKey, error) {
	d := o.Statement
	key := factKey{d.Topic, d.Question, d.Owner, d.Primary, d.Axes}
	if key.Topic == "$page" && pinned != "" {
		key.Topic = pinned
	}
	if key.Topic == "$page" {
		carriers := c.carriers[o.Joint[0]]
		if len(carriers) != 1 {
			key.Topic = ""
			return key, invalid("请为声明指定唯一的稳定主题")
		}
		key.Topic = carriers[0]
	}
	if key.Owner == "$topic" {
		key.Owner = key.Topic
	}
	return key, nil
}

// A declared singleton is handled as a closed singleton for subsequent
// revisions as well. Reordering is checked against the original member ID.
func singleton(owner string, p *meta.Point) []*meta.OrderedRange {
	endpoint := &meta.RangeBound{Mode: "closed", MemberId: p.MemberId, OwnerId: owner, SetId: p.SetId, BranchId: p.BranchId, Revision: p.Revision}
	return []*meta.OrderedRange{{OwnerId: owner, SetId: p.SetId, BranchId: p.BranchId, Revision: p.Revision, Lower: endpoint, Upper: endpoint}}
}
func (c *factCatalog) points(o occurrence, k factKey, previous []*meta.Point) ([]*meta.Point, error) {
	ranges := o.Statement.Ranges
	if len(ranges) == 0 {
		if k.Primary == nil {
			return nil, invalid("缺少明确的主条件")
		}
		if k.Primary.Kind != "member" || len(previous) == 0 {
			return []*meta.Point{k.Primary}, nil
		}
		ranges = singleton(k.Owner, k.Primary)
	}
	if len(previous) > 0 {
		return c.RebaseObserved(k.Owner, ranges, previous)
	}
	return c.Expand(k.Owner, ranges)
}

func (c *factCatalog) project(o occurrence, prior, next *evidenceSnapshot) (string, error) {
	id := o.identity()
	k, err := c.locate(o, prior.Bindings[id])
	if err != nil {
		return k.Topic, err
	}
	next.Bindings[id] = k.Topic
	if c.retired[k.Topic] {
		return k.Topic, nil
	}
	if _, exists := c.topics[k.Topic]; !exists {
		if _, registered := c.retired[k.Topic]; registered {
			return k.Topic, invalid("已登记的主题暂时没有可用页面")
		}
		return "", invalid("来源声明指向未登记或不可定位的主题")
	}
	original := prior.Observed[id]
	points, err := c.points(o, k, original)
	if err != nil {
		return k.Topic, err
	}
	var batch []factRecord
	for _, pt := range points {
		k.Primary = pt
		key, err := c.normalize(k)
		if err != nil {
			return k.Topic, err
		}
		needs, err := c.dependencies(key)
		if err != nil {
			return k.Topic, err
		}
		batch = append(batch, factRecord{key, o.Statement.Value, id, o.Joint, needs})
	}
	if len(original) == 0 {
		original = points
	}
	next.Observed[id] = original
	for _, r := range batch {
		index := r.Key.identity()
		next.Rows[index] = append(next.Rows[index], r)
	}
	return k.Topic, nil
}

func (inv *inventory) project(c *factCatalog) (*evidenceSnapshot, error) {
	next := newEvidence()
	maps.Copy(next.Pending, inv.held)
	var first error
	for _, id := range slices.Sorted(maps.Keys(inv.docs)) {
		d := inv.docs[id]
		next.Sources[id] = d.revision
		if d.issue != "" {
			next.Pending[""] = d.issue
			first = invalid(d.issue)
			continue
		}
		for _, o := range d.rows {
			topic, err := c.project(o, inv.prior, next)
			if err == nil {
				continue
			}
			next.Pending[topic] = "声明的条件或身份待核对"
			if first == nil {
				first = invalid(fmt.Sprintf("%s · %s", o.Anchor, err))
			}
		}
	}
	if inv.omitted(c, next) && first == nil {
		first = invalid("仍然有效的声明没有完成迁移")
	}
	return next, first
}

// An omission must not make a conflict disappear. Every still-live
// occurrence and original member needs a destination in the new cut.
func (r factRecord) retainedKey() string {
	k := r.Key
	if k.Primary != nil && k.Primary.Kind == "member" {
		pt := *k.Primary
		pt.Revision = 0
		k.Primary = &pt
	}
	return string(definitionJSON([]any{r.Occurrence, k, r.Value, r.Joint}))
}

func (inv *inventory) omitted(c *factCatalog, next *evidenceSnapshot) bool {
	seen := map[string]bool{}
	for _, rows := range next.Rows {
		for _, r := range rows {
			seen[r.retainedKey()] = true
		}
	}
	blocked := false
	for _, rows := range inv.prior.Rows {
		for _, row := range rows {
			if c.retired[row.Key.Topic] || !inv.current(row.Joint) || seen[row.retainedKey()] {
				continue
			}
			next.Pending[row.Key.Topic] = "尚有有效原文未完成映射"
			blocked = true
		}
	}
	return blocked
}

func (p *publicationPlan) compileEvidence() error {
	cat, err := newFactCatalog(p.schema.queued, p.nextRegistry)
	if err != nil {
		return err
	}
	for _, v := range p.current {
		if v.page.Archived {
			continue
		}
		t := v.page
		cat.topics[t.TopicId] = servingTopic{t.SchemaId, t.PageKey, t.Title, t.Attributes, v.facts}
		for _, e := range v.entries {
			for _, ref := range e.Evidence {
				cat.addRef(ref, t.TopicId)
			}
		}
	}
	cat.dropSuperseded(p.inventory)
	p.ledger, err = p.inventory.project(cat)
	return err
}
