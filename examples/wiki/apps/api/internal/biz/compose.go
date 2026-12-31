package biz

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"github.com/samber/lo"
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
	// The frozen document set is shared by every entry on this page.
	c.reused = c.keep || c.reusable()
	if c.reused {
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
		if err := p.recordValues(c, doc.snap, fields, origins); err != nil {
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
	if c.reused {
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
	c.assignIDs(p.retiredEntries)
	return nil
}

func (c *candidate) reusable() bool {
	if c.previous == nil || len(c.oldEntries) == 0 || c.previous.Quality != "current" {
		return false
	}
	refs := lo.KeyBy(c.previous.SourceRefs, versionKey)
	pageID := c.previous.ID.String()
	return len(refs) == len(c.documents) && lo.EveryBy(c.documents, func(doc inputDocument) bool {
		return doc.reuse && doc.previous.ID == pageID && lo.HasKey(refs, doc.snap.ID+"@"+doc.snap.Cursor)
	})
}

func (c *candidate) reuse() error {
	c.page.Attributes = lo.Assign(c.previous.Attributes)
	c.page.Comparisons = maps.Clone(c.previous.Comparisons)
	c.page.AttributeFacts = c.previous.AttributeFacts
	if err := decodeProjection(c.page.AttributeFacts, &c.facts); err != nil {
		return err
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

// New observations and surviving observations after a withdrawal use the
// same merge rules. Keep conflicting scalars as evidence for validation.
func (p *publicationPlan) mergeFact(c *candidate, id string, fact *wiki.AttributeFact) {
	key, value := fact.Key, fact.Value
	old := c.page.Attributes[key]
	if old == "" || old == value {
		c.page.Attributes[key] = value
	} else if f := propertyByKey(c.schema, key); f.Multiple {
		c.page.Attributes[key] = mergeChoices(old, value)
	} else {
		c.page.Quality = "conflict"
		refs := []string{fact.Evidence[0]}
		if prior, ok := lo.Find(c.facts, func(f *wiki.AttributeFact) bool { return f.Key == key && f.Value == old }); ok {
			refs = slices.Concat(prior.Evidence, refs)
		}
		p.issues = append(p.issues, &meta.GovernanceIssue{Kind: "conflict", SchemaId: c.schema.Id, PageKey: c.page.PageKey, SourceId: id, Detail: "属性「" + f.Label + "」的原稿取值不一致", Evidence: refs})
	}
	c.facts = append(c.facts, fact)
}

func (c *candidate) mergeEntries(input []*entry) {
	for _, next := range input {
		target, ok := lo.Find(c.entries, func(old *entry) bool {
			return old.AssertionKey == next.AssertionKey && old.BlockKey == next.BlockKey && old.Text == next.Text && reflect.DeepEqual(old.Scopes, next.Scopes) && !sameDocument(old, next)
		})
		if !ok {
			c.entries = append(c.entries, next)
			continue
		}
		target.Evidence = append(target.Evidence, next.Evidence...)
		target.MediaRefs = append(target.MediaRefs, next.MediaRefs...)
		target.Support = append(target.Support, next.Support...)
	}
}

func sameDocument(a, b *entry) bool {
	return slices.ContainsFunc(a.Evidence, func(ref string) bool {
		id, _, _ := strings.Cut(ref, "@")
		return slices.ContainsFunc(b.Evidence, func(other string) bool { return strings.HasPrefix(other, id+"@") })
	})
}

// Explicit source keys survive a genuine correction. For unkeyed material
// reuse only an unambiguous, identical observation of the same source.
func (c *candidate) assignIDs(retired map[[2]string]bool) {
	used := map[string]bool{}
	for i, e := range c.entries {
		e.Id = c.priorID(e, used)
		if e.Id == "" {
			for salt := 0; ; salt++ {
				id := digest(fmt.Sprintf("%s:%s:%v:%d:%d", c.page.PageKey, e.BlockKey, e.Evidence, i, salt))[:20]
				if !used[id] && !retired[[2]string{c.page.PageKey, id}] {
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

func (p *publicationPlan) recordValues(c *candidate, s Snapshot, values, origins map[string]string) error {
	var overrides map[string]string
	if raw := s.Attributes["@rules"]; raw != "" {
		if err := strictSource([]byte(raw), &overrides); err != nil {
			return err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(values)) {
		p.mergeFact(c, s.ID, &wiki.AttributeFact{Key: key, Value: values[key], Comparison: overrides[key], Evidence: []string{fieldReference(s, key, origins)}})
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
	var blocks []*section
	if c.schema != nil && !c.keep {
		blocks = c.schema.Blocks
	}
	order := lo.SliceToMapI(blocks, func(b *section, i int) (string, int) { return b.Key, i })
	slices.SortStableFunc(c.entries, func(a, b *entry) int { return order[a.BlockKey] - order[b.BlockKey] })
	counts := map[string]int32{}
	for _, e := range c.entries {
		counts[e.BlockKey]++
		if e.Rule == "procedure" {
			e.StepNo = counts[e.BlockKey]
		}
	}
	for _, b := range blocks {
		if b.Required && counts[b.Key] == 0 {
			return invalid("缺少必填板块 " + b.Title)
		}
	}
	return nil
}

const declarationSummary = "原文声明 · 请按问题查看适用条件和完整依据"

func (c *candidate) render() {
	var body, refs []string
	titles := lo.SliceToMap(lo.FromPtr(c.schema).Blocks, func(b *section) (string, string) { return b.Key, b.Title })
	previous := ""
	for _, e := range c.entries {
		if title := titles[e.BlockKey]; title != "" {
			e.SectionTitle = title
			if previous != e.BlockKey {
				body = append(body, "## "+title)
			}
		}
		previous = e.BlockKey
		body = append(body, entryMarkdown(e))
		refs = append(refs, e.Evidence...)
	}
	c.page.MarkdownBody = strings.Join(body, "\n\n")
	c.page.Summary = ""
	if item, ok := lo.Find(c.entries, func(e *entry) bool { return !isDeclaration(e.Text) }); ok {
		c.page.Summary = firstLine(internalLink.ReplaceAllString(item.Text, "$2"))
	}
	if c.page.Summary == "" && len(c.entries) > 0 {
		c.page.Summary = declarationSummary
	}
	c.page.Entries = definitionJSON(c.entries)
	c.page.SourceRefs = refs
}

func firstLine(value string) string {
	line, _, _ := strings.Cut(value, "\n")
	runes := []rune(strings.TrimLeft(line, "# "))
	return string(runes[:min(len(runes), 180)])
}

func matchesAttributes(a, b *domain.WikiPage) bool {
	return maps.Equal(a.Attributes, b.Attributes) && maps.Equal(a.Comparisons, b.Comparisons) && sameEntries(a.AttributeFacts, b.AttributeFacts)
}

func matchesPage(a, b *domain.WikiPage) bool {
	return a != nil && a.Title == b.Title && a.MarkdownBody == b.MarkdownBody && a.Summary == b.Summary &&
		a.TopicId == b.TopicId && a.SchemaId == b.SchemaId && a.IdentityKey == b.IdentityKey && a.Archived == b.Archived && a.Quality == b.Quality &&
		matchesAttributes(a, b) && slices.Equal(a.SourceRefs, b.SourceRefs) && sameEntries(a.Entries, b.Entries)
}

func entryMarkdown(e *entry) string {
	line := e.Text
	if isDeclaration(e.Text) {
		line = declarationSummary
	}
	switch e.Rule {
	case "procedure":
		line = fmt.Sprintf("%d. %s", e.StepNo, line)
	case "items":
		line = "- " + line
	}
	return line
}
