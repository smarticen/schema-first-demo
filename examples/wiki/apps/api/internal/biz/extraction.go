package biz

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/samber/lo"
	"github.com/samber/lo/it"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

var heading = regexp.MustCompile(`^#{1,6}\s+(.+)$`)
var bullet = regexp.MustCompile(`^\s*(?:\d+[.、)]|[-*+])\s+`)
var placeholder = regexp.MustCompile(`(?i)\b(?:TODO|TBD)\b`)

type layout struct {
	lookup map[string]*section
	first  *section
}

func sections(t, old *blueprint) layout {
	l := layout{lookup: map[string]*section{}}
	if t == nil || len(t.Blocks) == 0 && (old == nil || len(old.Blocks) == 0) {
		l.first = &section{Rule: "summary"}
		return l
	}
	if b := lo.FirstOrEmpty(t.Blocks); b != nil && !b.Required && b.Rule == "summary" {
		l.first = b
	}
	// A retired title remains a boundary even if its block disappeared.
	historical := map[string][]string{}
	if old != nil {
		for _, b := range old.Blocks {
			title := normalized(b.Title)
			historical[b.Key] = append(historical[b.Key], title)
			l.lookup[title] = nil
		}
	}
	for _, b := range t.Blocks {
		l.lookup[normalized(b.Title)] = b
		for _, title := range historical[b.Key] {
			l.lookup[title] = b
		}
	}
	return l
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
	return slices.Collect(it.Compact(it.Map(strings.SplitSeq(text, "\n"), stepText)))
}

func stepText(line string) string {
	return strings.TrimSpace(bullet.ReplaceAllString(line, ""))
}

func mediaAnchor(snap Snapshot) string {
	return cmp.Or(snap.Attributes["asset_anchor"], "p1")
}

func sourceIdentity(s Snapshot, anchor string, index int) string {
	if key := s.Attributes["@entry."+anchor+"."+strconv.Itoa(index)]; key != "" {
		return s.pointer() + "/" + key
	}
	return ""
}

func paragraphEntries(snap Snapshot, block *section, paragraph, anchor string, scopes []*scope) ([]*entry, error) {
	pieces := parts(block, paragraph)
	key := snap.Attributes["@assertion."+anchor]
	if key != "" && len(pieces) != 1 {
		return nil, invalid("同一事实名称只能标记一个独立段落或条目")
	}
	ref := snap.ID + "@" + snap.Cursor + "#" + anchor
	entries := lo.Map(pieces, func(part string, i int) *entry {
		e := &entry{Text: part, Rule: block.Rule, BlockKey: block.Key, Quality: "quoted", Scopes: scopes,
			SourceIdentity: sourceIdentity(snap, anchor, i), AssertionKey: key, SectionTitle: block.Title,
			Evidence: []string{ref}, Support: []*wiki.EvidenceGroup{{Required: []string{ref}, Excerpt: part}}}
		if block.Rule == "procedure" {
			e.Title = firstLine(part)
		}
		return e
	})
	snap.attachMedia(anchor, entries)
	return entries, nil
}
