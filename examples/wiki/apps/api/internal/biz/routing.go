package biz

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	"github.com/samber/lo"
	"github.com/samber/lo/it"
)

var slugSeparators = regexp.MustCompile(`[^\p{L}\d_-]+`)

func (p *publicationPlan) route(snap Snapshot, pub Publication) (*blueprint, bool, error) {
	if snap.SourceType == "library" && strings.TrimSpace(snap.Content) == "" {
		return nil, true, nil
	}
	if snap.Attributes["@targets"] == "[]" {
		return nil, false, nil
	}
	id := snap.Attributes["schema_id"]
	if id == "" {
		// Historical backfill is opt-in. New documents may use an unambiguous
		// type title, hint or listed entity; otherwise leave them unclassified.
		id = p.discover(snap, pub)
		if id == "" && snap.SourceType == "reference" {
			return nil, true, nil
		}
	}
	if id == "" {
		return nil, false, nil
	}
	seen := map[string]bool{}
	for p.schema.queued[id] == nil {
		if seen[id] {
			return nil, false, invalid("类型合并形成循环")
		}
		seen[id] = true
		old, ok := p.schema.retired[id]
		if !ok {
			return nil, false, invalid("找不到同空间的页面类型")
		}
		if old.strategy != "merge" {
			return nil, true, nil
		}
		id = old.target
	}
	return p.schema.queued[id], false, nil
}

func (p *publicationPlan) discover(snap Snapshot, pub Publication) string {
	if pub.Schema != "" {
		return pub.Schema
	}
	if known := p.deferredType(snap); known != "" {
		return known
	}
	var matches []string
	for _, t := range p.schema.queued {
		if !p.mayClassify(snap, pub, t) {
			continue
		}
		names, _ := dictionary(t.InstanceList)
		matched := names[normalized(snap.Name)] != "" || strings.Contains(snap.Name, t.Title)
		if t.Hint != "" && strings.Contains(snap.Name+"\n"+snap.Content, t.Hint) {
			matched = true
		}
		if matched {
			matches = append(matches, t.Id)
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	if len(matches) > 1 {
		p.issues = append(p.issues, &meta.GovernanceIssue{Kind: "ambiguous_type", SourceId: snap.ID, Detail: "多个类型匹配，请指定原稿的类型"})
	}
	return ""
}

// Even ignored references have an observation in the prior inventory.
// A different document being synchronized never enables historical backfill.
func (p *publicationPlan) mayClassify(snap Snapshot, pub Publication, t *blueprint) bool {
	if p.inventory == nil || p.inventory.prior == nil {
		return true
	}
	old := cmp.Or(p.inventory.prior.Sources[snap.ID], pub.Cursor)
	if old != snap.Cursor {
		return true
	}
	if todo, ok := p.inventory.prior.Deferred[snap.pointer()]; ok {
		return todo.Schema == t.Id
	}
	prior := p.schema.published[t.Id]
	return t.Backfill && (prior == nil || !prior.Backfill)
}

func topic(snap Snapshot) string {
	return cmp.Or(strings.TrimSpace(snap.Attributes["topic"]), strings.TrimSpace(snap.Name))
}

func (p *publicationPlan) identify(schema *blueprint, snap Snapshot) (identity, string, bool) {
	name := topic(snap)
	if schema == nil {
		return identity{"", snap.ID}, name, true
	}
	if schema.Kind == "record" {
		return identity{schema.Id, recordName(snap)}, name, true
	}
	names, _ := dictionary(schema.InstanceList)
	if canonical := names[normalized(name)]; canonical != "" {
		name = canonical
	} else if schema.InstancePolicy != "free" {
		p.issues = append(p.issues, &meta.GovernanceIssue{
			Kind: "pending_entity", SchemaId: schema.Id, SourceId: snap.ID, Detail: name,
			Evidence: []string{snap.ID + "@" + snap.Cursor + "#p1"},
		})
		if schema.InstancePolicy == "strict" {
			return identity{}, name, false
		}
	}
	if names[normalized(name)] == "" && strings.TrimSpace(snap.Attributes["topic"]) == "" {
		// Without a canonical name or an explicit business key, equal
		// display names remain different objects.
		return identity{schema.Id, documentOrigin + snap.pointer()}, name, true
	}
	return identity{schema.Id, entityName(name)}, name, true
}

func (p *publicationPlan) group(schema *blueprint, doc inputDocument) error {
	id, title, ok := p.identify(schema, doc.snap)
	if !ok {
		if doc.previous.ID != "" && p.schema.published[doc.previous.Schema] != nil {
			return invalid("已发布实体不符合收紧后的固定清单")
		}
		p.skipped[doc.snap.ID] = true
		return nil
	}
	if title == "" {
		return invalid("原稿缺少页面标题")
	}
	c := p.identity[id]
	if c == nil {
		page := &domain.WikiPage{Title: title, SchemaId: id.schema, IdentityKey: id.name, SpaceId: p.space, Attributes: map[string]string{}, Quality: "current"}
		c = &candidate{schema: schema, page: page}
		p.identity[id] = c
	} else if doc.snap.pointer() < c.documents[0].snap.pointer() {
		c.page.Title = title
		c.documents[0], doc = doc, c.documents[0]
	}
	c.documents = append(c.documents, doc)
	return nil
}

// Address inheritance is a decision about a complete publication, never
// about the first (or last) document encountered in a map.
func (p *publicationPlan) successors() map[string]*candidate {
	next := map[string]*candidate{}
	for _, c := range p.identity {
		for _, doc := range c.documents {
			old := p.byID[doc.previous.ID]
			if old == nil || old.Archived || newEvent(c, old) {
				continue
			}
			if seen, exists := next[old.PageKey]; exists && seen != c {
				next[old.PageKey] = nil
				continue
			}
			next[old.PageKey] = c
		}
	}
	return next
}

func compareIdentity(a, b identity) int {
	return cmp.Or(strings.Compare(a.schema, b.schema), strings.Compare(a.name, b.name))
}

// Exact identity has priority. A new canonical name can inherit the
// original page only when the old name is explicitly an alias.
func (p *publicationPlan) continuation(c *candidate, prior *domain.WikiPage) bool {
	if prior == nil || prior.SchemaId != c.page.SchemaId {
		return false
	}
	if prior.IdentityKey == "" {
		return normalized(prior.Title) == normalized(c.page.Title)
	}
	if c.schema == nil || c.schema.Kind != "entity" {
		return false
	}
	names, _ := dictionary(c.schema.InstanceList)
	return entityName(names[normalized(prior.Title)]) == c.page.IdentityKey
}

func (p *publicationPlan) pageKey(id identity, c *candidate, heirs map[*candidate]string) string {
	if old := cmp.Or(p.byIdentity[id], heirs[c]); old != "" {
		return old
	}
	if c.schema == nil {
		key := "sources/" + id.name
		if !lo.HasKey(p.redirects, key) && p.old[key] == nil {
			return key
		}
		return p.unused(key, "", id.name)
	}
	return p.availableKey(c.schema, id, c.page.Title)
}
func (p *publicationPlan) availableKey(schema *blueprint, id identity, title string) string {
	label := topicSlugLabel(id.name)
	if strings.HasPrefix(id.name, documentOrigin) {
		label = normalized(title)
	}
	slug := strings.Trim(slugSeparators.ReplaceAllString(label, "-"), "-")
	if slug == "" || len(slug) > 128 {
		slug = digest(id.name)[:24]
	}
	return p.unused(schema.SchemaKey+"/"+slug, ".md", id.name)
}

func (p *publicationPlan) unused(base, ext, name string) string {
	key := base + ext
	for salt := 0; ; salt++ {
		_, reserved := p.redirects[key]
		if !reserved && p.current[key] == nil && p.old[key] == nil {
			return key
		}
		key = base + "-" + digest(fmt.Sprintf("%s:%d", name, salt))[:12] + ext
	}
}

func (p *publicationPlan) preserve() {
	if err := p.bindPlacements(); err != nil {
		p.fail("", err)
		return
	}
	p.assignAddresses()
}

func (p *publicationPlan) assignAddresses() {
	next := p.successors()
	heirs := map[*candidate]string{}
	for _, key := range slices.Sorted(maps.Keys(next)) {
		c := next[key]
		if c != nil && heirs[c] == "" && p.continuation(c, p.old[key]) {
			heirs[c] = key
		}
	}
	for _, id := range slices.SortedFunc(maps.Keys(p.identity), compareIdentity) {
		c := p.identity[id]
		key := p.pageKey(id, c, heirs)
		if p.current[key] != nil {
			p.reject(c, invalid("页面身份冲突，请确认原稿类型与别名"))
			return
		}
		c.page.PageKey, c.previous = key, p.old[key]
		p.current[key] = c
	}
	for key, c := range next {
		if p.current[key] != nil {
			continue
		}
		// An ambiguous split, or a change of subject without an explicit
		// relationship, retires the old address and degrades its links.
		p.redirects[key] = ""
		if c != nil && (p.continuation(c, p.old[key]) || p.mergedInto(p.old[key].SchemaId, c.page.SchemaId)) {
			p.redirects[key] = c.page.PageKey
		}
	}
	p.preserveUnrouted()
	p.flattenRedirects()
}

func (p *publicationPlan) mergedInto(old, target string) bool {
	for hops := 0; hops < len(p.schema.retired); hops++ {
		m := p.schema.retired[old]
		if m.strategy != "merge" {
			break
		}
		old = m.target
		if old == target {
			return true
		}
	}
	return false
}

func (p *publicationPlan) flattenRedirects() {
	for key := range p.redirects {
		dst := p.redirect(key)
		if p.current[dst] == nil || dst == key {
			dst = ""
		}
		p.redirects[key] = dst
	}
}

func (p *publicationPlan) preserveUnrouted() {
	for key, old := range p.old {
		if _, moved := p.redirects[key]; p.current[key] != nil || moved {
			continue
		}
		r := p.schema.retired[old.SchemaId]
		if r.strategy == "delete" || r.strategy == "merge" {
			continue
		}
		if p.dropUnrouted(old, r) {
			continue
		}
		page := *old
		page.Archived = page.Archived || r.strategy == "archive"
		page.Attributes = maps.Clone(old.Attributes)
		c := &candidate{page: &page, previous: old, schema: p.archivedSchema(old), keep: true}
		p.current[key] = c
	}
}
func newEvent(c *candidate, old *domain.WikiPage) bool {
	return c.schema != nil && c.schema.Kind == "record" && old.SchemaId == c.schema.Id && old.IdentityKey != c.page.IdentityKey
}
func (p *publicationPlan) dropUnrouted(old *domain.WikiPage, r retirement) bool {
	if r.strategy == "archive" || old.Archived {
		return false
	}
	return slices.ContainsFunc(old.SourceRefs, func(ref string) bool {
		id, _, _ := strings.Cut(ref, "@")
		snap := p.frozen[id]
		return snap.Attributes["@targets"] != "" || p.skipped[id] && snap.SourceType != "reference"
	})
}

func (p *publicationPlan) redirect(key string) string {
	for hops := 0; p.redirects[key] != ""; hops++ {
		if hops >= len(p.redirects) {
			return ""
		}
		key = p.redirects[key]
	}
	return key
}

func versionKey(ref string) string {
	key, _, _ := strings.Cut(ref, "#")
	return key
}

// The iterator preserves first appearance. Citation order breaks ties between identical paragraphs.
func versionsInOrder(refs []string) []string {
	return slices.Collect(it.UniqMap(slices.Values(refs), versionKey))
}

func distinctVersions(refs []string) []string {
	keys := versionsInOrder(refs)
	slices.Sort(keys)
	return keys
}

func (c *candidate) decodePrior() error {
	if c.previous == nil {
		return nil
	}
	return decodeProjection(c.previous.Entries, &c.oldEntries)
}

// A partially committed import already selected a type. A model change
// must not drop its unfinished route for the same immutable observation.
func (p *publicationPlan) deferredType(snap Snapshot) string {
	if p.inventory == nil || p.inventory.prior == nil || p.inventory.prior.Sources[snap.ID] != snap.Cursor {
		return ""
	}
	return p.inventory.prior.Deferred[snap.pointer()].Schema
}
