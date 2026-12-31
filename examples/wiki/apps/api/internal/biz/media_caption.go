package biz

import (
	"slices"
	"strings"

	"github.com/samber/lo"
	"github.com/samber/lo/it"
)

func (s Snapshot) explicitCaption() string {
	anchor := mediaAnchor(s)
	mount, _ := lo.Find(s.Media, func(m mediaObject) bool { return m.ID == s.ID && m.Anchor == anchor })
	return mount.Caption
}

// Authenticated metadata only. Do not borrow the previous or next
// paragraph, a different image's label, or a structured declaration.
func (s Snapshot) caption() string {
	if text := s.explicitCaption(); text != "" {
		return text
	}
	anchor := mediaAnchor(s)
	body, err := s.Section(anchor)
	if err == nil && !strings.Contains(body, "\n") && !isDeclaration(body) && s.onlyMount(anchor) {
		return firstLine(body)
	}
	return "附图 · " + anchor
}

func (s Snapshot) onlyMount(anchor string) bool {
	// imageAt materializes the selected mount as Asset, so s.mediaRefs can
	// contain the same ID twice. A different ID makes the label ambiguous.
	return !slices.ContainsFunc(s.Media, func(m mediaObject) bool { return m.Anchor == anchor && m.ID != s.ID })
}

func multiStep(text string) bool {
	bullets := it.Filter(strings.SplitSeq(text, "\n"), bullet.MatchString)
	return it.NthOrEmpty(bullets, 1) != ""
}

// Numbered paragraphs may span more than one step. A paragraph-level
// attachment without line evidence remains available on the original,
// but cannot become an instruction for any one of the steps.
func (s Snapshot) paragraphMedia(anchor, text string) []string {
	if !multiStep(text) {
		return s.mediaRefs(anchor)
	}
	var refs []string
	for _, mount := range s.Media {
		if mount.Anchor == anchor && mount.Line > 0 {
			refs = append(refs, mount.ID+"@"+s.Cursor+"#"+anchor)
		}
	}
	return refs
}

// Resolve the original paragraph once, then assign each positioned
// attachment only to the matching line of the extracted procedure.
func (s Snapshot) attachMedia(anchor string, entries []*entry) {
	if len(entries) == 1 {
		entries[0].MediaRefs = s.paragraphMedia(anchor, entries[0].Text)
		return
	}
	if len(s.Media) == 0 || len(entries) == 0 {
		return
	}
	paragraph, err := s.Section(anchor)
	if err != nil {
		return
	}
	lines, header := procedureLines(paragraph)
	offset := len(lines) - len(entries)
	if offset != 0 && offset != header {
		return
	}
	for _, m := range s.Media {
		if m.Anchor != anchor || m.Line <= offset || m.Line > len(lines) {
			continue
		}
		e := entries[m.Line-1-offset]
		if stepText(lines[m.Line-1]) == e.Text {
			e.MediaRefs = append(e.MediaRefs, m.ID+"@"+s.Cursor+"#"+anchor)
		}
	}
}

// Older projections could repeat a single paragraph-level attachment
// on every step. A repeated original mount is at most reference material.
func removeAmbiguousMounts(entries []*entry) {
	owners := map[string]*entry{}
	for _, e := range entries {
		for _, ref := range e.MediaRefs {
			if prior, ok := owners[ref]; ok && prior != e {
				owners[ref] = nil // shared by distinct entries
			} else {
				owners[ref] = e
			}
		}
	}
	for _, e := range entries {
		e.MediaRefs = slices.DeleteFunc(e.MediaRefs, func(ref string) bool { return owners[ref] == nil })
	}
}
