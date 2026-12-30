package biz

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

type entry = wiki.KnowledgeEntry
type scope = wiki.Applicability

func (p *publicationPlan) prepare(c *candidate) error {
	if err := p.checkScopeChanges(c); err != nil {
		return err
	}
	if err := c.decodePrior(); err != nil {
		return err
	}
	if c.keep || c.reusable() {
		if err := p.checkReusedLinks(c); err != nil {
			return err
		}
		return c.reuse()
	}
	slices.SortFunc(c.documents, func(a, b inputDocument) int { return strings.Compare(a.snap.pointer(), b.snap.pointer()) })
	// Resolve per-entity rules before interpreting any value, independent of
	// source enumeration order.
	for _, doc := range c.documents {
		fields, err := inputFields(doc.snap)
		if err != nil {
			return err
		}
		if err = c.setComparisons(doc.snap, fields); err != nil {
			return err
		}
	}
	for _, doc := range c.documents {
		origins := map[string]string{}
		fields, err := p.extract(c, doc.snap, origins)
		if err != nil {
			return err
		}
		c.attrs = append(c.attrs, fields)
		p.mergeAttributes(c, doc.snap, fields, origins)
		if err := c.recordValues(doc.snap, fields, origins); err != nil {
			return err
		}
	}
	c.page.AttributeFacts = definitionJSON(c.facts)
	return nil
}

// Resolve dynamic domains after every entity has its ground values. This
// permits structural cycles without a recursive value definition.
func (p *publicationPlan) compose(c *candidate) error {
	if c.keep {
		return nil
	}
	if c.reusable() {
		return p.refreshScopes(c)
	}
	for i, doc := range c.documents {
		input, err := p.extractEntries(c, doc.snap, c.attrs[i])
		if err != nil {
			return err
		}
		c.mergeEntries(input)
	}
	if len(c.entries) == 0 {
		return invalid("没有可发布的有效证据")
	}
	c.assignIDs(p.retiredEntries[c.page.PageKey])
	return nil
}

func (c *candidate) reusable() bool {
	if c.previous == nil || len(c.oldEntries) == 0 || c.previous.Quality != "current" {
		return false
	}
	refs := distinctVersions(c.previous.SourceRefs)
	if len(refs) != len(c.documents) {
		return false
	}
	for _, doc := range c.documents {
		if !doc.reuse || doc.previous.ID != c.previous.ID.String() || !slices.Contains(refs, doc.snap.ID+"@"+doc.snap.Cursor) {
			return false
		}
	}
	return true
}

func (c *candidate) reuse() error {
	c.page.Attributes = maps.Clone(c.previous.Attributes)
	c.page.Comparisons = maps.Clone(c.previous.Comparisons)
	c.page.AttributeFacts = c.previous.AttributeFacts
	if len(c.page.AttributeFacts) > 0 {
		if err := json.Unmarshal(c.page.AttributeFacts, &c.facts); err != nil {
			return err
		}
	}
	if c.page.Attributes == nil {
		c.page.Attributes = map[string]string{}
	}
	for _, e := range c.oldEntries {
		var next entry
		if err := json.Unmarshal(definitionJSON(e), &next); err != nil {
			return err
		}
		if !c.keep {
			next.Text = quotedText(&next)
		}
		c.entries = append(c.entries, &next)
	}
	if len(c.entries) > 0 {
		return nil
	}
	// CitePage stores one exact reference per paragraph for manually
	// authored pages. Reuse those references in paragraph order.
	for i, text := range paragraphs(c.previous.MarkdownBody) {
		if i >= len(c.previous.SourceRefs) {
			return invalid("页面缺少段落证据")
		}
		ref := c.previous.SourceRefs[i]
		c.entries = append(c.entries, &entry{Id: digest(c.page.PageKey + ref)[:20], Text: text, Rule: "summary", Quality: "quoted", Evidence: []string{ref}, Support: []*wiki.EvidenceGroup{{Required: []string{ref}, Excerpt: text}}})
	}
	return nil
}

func (p *publicationPlan) mergeAttributes(c *candidate, snap Snapshot, attrs, origins map[string]string) {
	for _, key := range slices.Sorted(maps.Keys(attrs)) {
		val := attrs[key]
		old := c.page.Attributes[key]
		if old == "" || old == val {
			c.page.Attributes[key] = val
			continue
		}
		f := propertyByKey(c.schema, key)
		switch {
		case f.Multiple:
			c.page.Attributes[key] = mergeChoices(old, val)
		default:
			c.page.Quality = "conflict"
			p.attributeConflict(c, f, snap.ID, []string{fieldReference(snap, key, origins)})
		}
	}
}

func (p *publicationPlan) attributeConflict(c *candidate, f *property, id string, refs []string) {
	for _, fact := range c.facts {
		if fact.Key == f.Key && fact.Value == c.page.Attributes[f.Key] {
			refs = slices.Concat(fact.Evidence, refs)
			break
		}
	}
	p.issues = append(p.issues, &meta.GovernanceIssue{Kind: "conflict", SchemaId: c.schema.Id, PageKey: c.page.PageKey, SourceId: id, Detail: "属性「" + f.Label + "」的原稿取值不一致", Evidence: refs})
}

func (c *candidate) mergeEntries(input []*entry) {
	for _, next := range input {
		found := slices.IndexFunc(c.entries, func(old *entry) bool {
			return old.AssertionKey == next.AssertionKey && old.BlockKey == next.BlockKey && old.Text == next.Text && reflect.DeepEqual(old.Scopes, next.Scopes) && !sameDocument(old, next)
		})
		if found == -1 {
			c.entries = append(c.entries, next)
			continue
		}
		target := c.entries[found]
		target.Evidence = append(target.Evidence, next.Evidence...)
		target.MediaRefs = append(target.MediaRefs, next.MediaRefs...)
		target.Support = append(target.Support, next.Support...)
	}
}

func sameDocument(a, b *entry) bool {
	for _, ref := range a.Evidence {
		id, _, _ := strings.Cut(ref, "@")
		for _, other := range b.Evidence {
			if strings.HasPrefix(other, id+"@") {
				return true
			}
		}
	}
	return false
}

// Explicit source keys survive a genuine correction. For unkeyed material
// reuse only an unambiguous, identical observation of the same source.
func (c *candidate) assignIDs(retired map[string]bool) {
	used := map[string]bool{}
	for i, e := range c.entries {
		e.Id = c.priorID(e, used)
		if e.Id == "" {
			for salt := 0; ; salt++ {
				id := digest(fmt.Sprintf("%s:%s:%v:%d:%d", c.page.PageKey, e.BlockKey, e.Evidence, i, salt))[:20]
				if !used[id] && !retired[id] {
					e.Id = id
					break
				}
			}
		}
		used[e.Id] = true
	}
}
func (c *candidate) priorID(e *entry, used map[string]bool) string {
	var matched string
	for _, old := range c.oldEntries {
		if used[old.Id] || old.BlockKey != e.BlockKey {
			continue
		}
		if e.SourceIdentity != "" && old.SourceIdentity == e.SourceIdentity {
			return old.Id
		}
		if quotedText(e) != quotedText(old) || !sameDocument(old, e) {
			continue
		}
		if matched != "" {
			return ""
		}
		matched = old.Id
	}
	return matched
}

func (c *candidate) recordValues(s Snapshot, values, origins map[string]string) error {
	var overrides map[string]string
	if raw := s.Attributes["@rules"]; raw != "" {
		if err := strictSource([]byte(raw), &overrides); err != nil {
			return err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(values)) {
		c.facts = append(c.facts, &wiki.AttributeFact{Key: key, Value: values[key], Comparison: overrides[key], Evidence: []string{fieldReference(s, key, origins)}})
	}
	return nil
}

func (p *publicationPlan) refreshScopes(c *candidate) error {
	resolver := p.resolver(c.schema)
	for _, e := range c.entries {
		for _, row := range e.Scopes {
			if err := resolver.bind(row); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *publicationPlan) finish(c *candidate) error {
	if len(c.entries) == 0 {
		return invalid("没有可发布的结论")
	}
	if err := p.checkAttributes(c); err != nil {
		return err
	}
	if err := c.order(); err != nil {
		return err
	}
	for _, e := range c.entries {
		if err := p.verifyEntry(c, e); err != nil {
			return err
		}
		text, err := p.links(e.Text)
		if err != nil {
			return err
		}
		e.Text = text
		if c.page.Quality != "current" && e.Quality != "conflict" {
			e.Quality, e.ReviewNote = "quoted", ""
		} else if !c.keep {
			p.reviews[[2]string{c.page.PageKey, e.Id}].apply(e)
		}
	}
	c.render()
	return nil
}

func (c *candidate) order() error {
	order := map[string]int{}
	counts := map[string]int32{}
	if c.schema != nil && !c.keep {
		for i, b := range c.schema.Blocks {
			order[b.Key] = i
		}
	}
	slices.SortStableFunc(c.entries, func(a, b *entry) int { return order[a.BlockKey] - order[b.BlockKey] })
	for _, e := range c.entries {
		counts[e.BlockKey]++
		if e.Rule == "procedure" {
			e.StepNo = counts[e.BlockKey]
		}
	}
	if c.schema != nil && !c.keep {
		for _, b := range c.schema.Blocks {
			if b.Required && counts[b.Key] == 0 {
				return invalid("缺少必填板块 " + b.Title)
			}
		}
	}
	return nil
}

func (c *candidate) render() {
	var body, refs []string
	titles := map[string]string{}
	if c.schema != nil {
		for _, b := range c.schema.Blocks {
			titles[b.Key] = b.Title
		}
	}
	previous := ""
	for _, e := range c.entries {
		if titles[e.BlockKey] != "" {
			e.SectionTitle = titles[e.BlockKey]
		}
		if previous != e.BlockKey && titles[e.BlockKey] != "" {
			body = append(body, "## "+titles[e.BlockKey])
		}
		previous = e.BlockKey
		line := entryMarkdown(e)
		body = append(body, line)
		refs = append(refs, e.Evidence...)
	}
	c.page.MarkdownBody = strings.Join(body, "\n\n")
	c.page.Summary = ""
	for _, item := range c.entries {
		if !isDeclaration(item.Text) {
			c.page.Summary = firstLine(internalLink.ReplaceAllString(item.Text, "$2"))
			break
		}
	}
	if c.page.Summary == "" && len(c.entries) > 0 {
		c.page.Summary = "原文声明 · 请按问题查看适用条件和完整依据"
	}
	c.page.Entries = definitionJSON(c.entries)
	c.page.SourceRefs = refs
}

func firstLine(value string) string {
	line, _, _ := strings.Cut(value, "\n")
	runes := []rune(strings.TrimLeft(line, "# "))
	return string(runes[:min(len(runes), 180)])
}

func matchesAttributes(a, b *gen.WikiPage) bool {
	return maps.Equal(a.Attributes, b.Attributes) && maps.Equal(a.Comparisons, b.Comparisons) && sameEntries(a.AttributeFacts, b.AttributeFacts)
}

func matchesPage(a, b *gen.WikiPage) bool {
	return a != nil && a.Title == b.Title && a.MarkdownBody == b.MarkdownBody && a.Summary == b.Summary &&
		a.TopicId == b.TopicId && a.SchemaId == b.SchemaId && a.IdentityKey == b.IdentityKey && a.Archived == b.Archived && a.Quality == b.Quality &&
		matchesAttributes(a, b) && slices.Equal(a.SourceRefs, b.SourceRefs) && sameEntries(a.Entries, b.Entries)
}

func entryMarkdown(e *entry) string {
	line := e.Text
	if isDeclaration(e.Text) {
		line = "原文声明 · 请按问题查看适用条件和完整依据"
	}
	switch e.Rule {
	case "procedure":
		line = fmt.Sprintf("%d. %s", e.StepNo, line)
	case "items":
		line = "- " + line
	}
	return line
}
