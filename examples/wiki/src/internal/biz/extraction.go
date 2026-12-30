package biz

import (
	"regexp"
	"strconv"
	"strings"

	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

var heading = regexp.MustCompile(`^#{1,6}\s+(.+)$`)
var bullet = regexp.MustCompile(`^\s*(?:\d+[.、)]|[-*+])\s+`)
var placeholder = regexp.MustCompile(`(?i)\b(?:TODO|TBD)\b`)

type layout struct {
	lookup map[string]*section
	first  *section
}

func sections(t, old *blueprint) layout {
	l := layout{lookup: map[string]*section{}, first: &section{Rule: "summary"}}
	if t == nil {
		return l
	}
	if len(t.Blocks) == 0 && (old == nil || len(old.Blocks) == 0) {
		return l
	}
	if len(t.Blocks) > 0 && !t.Blocks[0].Required && t.Blocks[0].Rule == "summary" {
		l.first = t.Blocks[0]
	} else {
		l.first = nil
	}
	l.attachBlocks(t, old)
	return l
}

func (l layout) attachBlocks(t, old *blueprint) {
	if old != nil {
		for _, b := range old.Blocks {
			l.lookup[normalized(b.Title)] = nil
		}
	}
	for _, b := range t.Blocks {
		l.lookup[normalized(b.Title)] = b
		if old == nil {
			continue
		}
		for _, before := range old.Blocks {
			if before.Key == b.Key {
				l.lookup[normalized(before.Title)] = b
			}
		}
	}
}

func (p *publicationPlan) extractEntries(c *candidate, snap Snapshot, attrs map[string]string) ([]*entry, error) {
	layout := p.schema.ledger.attach(sections(c.schema, p.schema.published[c.page.SchemaId]), c.schema)
	block := layout.first
	var result []*entry
	for i, paragraph := range paragraphs(snap.Content) {
		anchor := "p" + strconv.Itoa(i+1)
		if isDeclaration(paragraph) {
			// Publish the original fence as a single quoted source location.
			// It cannot be split into a list of "steps" or interpreted as prose.
			if block != nil && snap.selected(anchor) {
				result = append(result, newDeclarationEntry(snap, block, anchor, paragraph))
			}
			continue
		}
		var err error
		block, paragraph, err = p.selectSection(layout, block, snap, anchor, paragraph)
		if err != nil {
			return nil, err
		}
		if !snap.selected(anchor) || block == nil || paragraph == "" {
			continue
		}
		scopes, err := p.resolver(c.schema).conditions(snap, attrs, anchor)
		if err != nil {
			return nil, err
		}
		entries, err := paragraphEntries(snap, block, paragraph, anchor, scopes)
		if err != nil {
			return nil, err
		}
		result = append(result, entries...)
	}
	return result, nil
}

func (l layout) selectBlock(block *section, text string) (*section, string) {
	first, rest, _ := strings.Cut(text, "\n")
	title := heading.FindStringSubmatch(strings.TrimSpace(first))
	if title == nil {
		return block, strings.TrimSpace(text)
	}
	if next, exists := l.lookup[normalized(title[1])]; exists {
		return next, strings.TrimSpace(rest)
	}
	return block, strings.TrimSpace(text)
}

func parts(block *section, text string) []string {
	if block.Rule == "summary" {
		return []string{text}
	}
	var result []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(bullet.ReplaceAllString(line, ""))
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

func mediaAnchor(snap Snapshot) string {
	if name := snap.Attributes["asset_anchor"]; name != "" {
		return name
	}
	return "p1"
}

func sourceIdentity(s Snapshot, anchor string, index int) string {
	if key := s.Attributes["@entry."+anchor+"."+strconv.Itoa(index)]; key != "" {
		return s.pointer() + "/" + key
	}
	return ""
}

func paragraphEntries(snap Snapshot, block *section, paragraph, anchor string, scopes []*scope) ([]*entry, error) {
	var entries []*entry
	pieces := parts(block, paragraph)
	key := snap.Attributes["@assertion."+anchor]
	if key != "" && len(pieces) != 1 {
		return nil, invalid("同一事实名称只能标记一个独立段落或条目")
	}
	for partIndex, part := range pieces {
		e := &entry{Text: part, Rule: block.Rule, BlockKey: block.Key, Quality: "quoted", Scopes: scopes,
			Evidence: []string{snap.ID + "@" + snap.Cursor + "#" + anchor}}
		e.SourceIdentity = sourceIdentity(snap, anchor, partIndex)
		e.AssertionKey = key
		e.SectionTitle = block.Title
		e.Support = []*wiki.EvidenceGroup{{Required: []string{e.Evidence[0]}, Excerpt: part}}
		if block.Rule == "procedure" {
			e.Title = firstLine(part)
		}
		e.MediaRefs = snap.entryMedia(anchor, pieces, partIndex)
		entries = append(entries, e)
	}
	return entries, nil
}
