package biz

import (
	"slices"
	"strings"
)

func (s Snapshot) explicitCaption() string {
	for _, mount := range s.Media {
		if mount.ID == s.ID && mount.Anchor == mediaAnchor(s) {
			return mount.Caption
		}
	}
	return ""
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
	for _, ref := range s.mediaRefs(anchor) {
		if id, _, _ := splitRef(ref); id != s.ID {
			return false
		}
	}
	return true
}

func multiStep(text string) bool {
	count := 0
	for line := range strings.SplitSeq(text, "\n") {
		if bullet.MatchString(line) {
			count++
		}
	}
	return count > 1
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

func (s Snapshot) entryMedia(anchor string, pieces []string, index int) []string {
	if len(pieces) == 1 {
		return s.paragraphMedia(anchor, pieces[0])
	}
	if len(s.Media) == 0 {
		return nil
	}
	paragraph, err := s.Section(anchor)
	if err != nil {
		return nil
	}
	lines := strings.Split(paragraph, "\n")
	offset := len(lines) - len(pieces)
	if offset != 0 && (offset != 1 || !heading.MatchString(strings.TrimSpace(lines[0]))) {
		return nil
	}
	line := index + 1 + offset
	if strings.TrimSpace(bullet.ReplaceAllString(lines[line-1], "")) != pieces[index] {
		return nil
	}
	var refs []string
	for _, mount := range s.Media {
		if mount.Anchor == anchor && mount.Line == line {
			refs = append(refs, mount.ID+"@"+s.Cursor+"#"+anchor)
		}
	}
	return refs
}

// Older projections could repeat a single paragraph-level attachment
// on every step. A repeated original mount is at most reference material.
func removeAmbiguousMounts(entries []*entry) {
	owners := map[string]*entry{}
	ambiguous := map[string]bool{}
	for _, e := range entries {
		for _, ref := range e.MediaRefs {
			if prior := owners[ref]; prior != nil && prior != e {
				ambiguous[ref] = true
			}
			owners[ref] = e
		}
	}
	if len(ambiguous) == 0 {
		return
	}
	for _, e := range entries {
		e.MediaRefs = slices.DeleteFunc(e.MediaRefs, func(ref string) bool { return ambiguous[ref] })
	}
}
