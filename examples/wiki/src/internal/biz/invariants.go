package biz

import (
	"bytes"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"example.com/wiki/app/internal/vocabulary"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

func sameEntries(a, b json.RawMessage) bool { return bytes.Equal(a, b) }

func splitRef(ref string) (id, cursor, anchor string) {
	key, anchor, _ := strings.Cut(ref, "#")
	id, cursor, _ = strings.Cut(key, "@")
	return id, cursor, anchor
}

func (p *publicationPlan) verifyEntry(c *candidate, e *entry) error {
	if e.Id == "" || len(e.Evidence) == 0 || strings.TrimSpace(e.Text) == "" || placeholder.MatchString(e.Text) {
		return invalid("条目为空、含占位符或缺少证据")
	}
	if err := p.verifyGroups(e); err != nil {
		return err
	}
	checkText := !c.keep && !c.reusable()
	for _, ref := range e.Evidence {
		if err := p.verifyAnchor(ref, e.Text, checkText); err != nil {
			return err
		}
	}
	for _, row := range e.Scopes {
		for _, ref := range row.ContextEvidence {
			if err := p.verifyAnchor(ref, "", false); err != nil {
				return err
			}
		}
	}
	return p.checkMedia(e)
}

// The citation list is an index of the proof, not another way to create
// support. Check both directions to prevent orphaned or invented fragments.
func (p *publicationPlan) verifyGroups(e *entry) error {
	proof := make(map[string]bool, len(e.Evidence))
	for _, ref := range e.Evidence {
		if _, ok := proof[ref]; ok {
			return invalid("证据重复")
		}
		proof[ref] = false
	}
	if len(e.Support) == 0 {
		return invalid("缺少完整的证据组")
	}
	for _, g := range e.Support {
		if err := p.verifyGroup(g, proof); err != nil {
			return err
		}
	}
	for _, supported := range proof {
		if !supported {
			return invalid("引用没有归属的证据组")
		}
	}
	return nil
}

func (p *publicationPlan) verifyGroup(g *wiki.EvidenceGroup, proof map[string]bool) error {
	if g == nil || len(g.Required) == 0 || strings.TrimSpace(g.Excerpt) == "" {
		return invalid("证据组缺少片段或原文")
	}
	for _, ref := range g.Required {
		if _, ok := proof[ref]; !ok {
			return invalid("证据组引用了未登记的原文")
		}
		if err := p.verifyAnchor(ref, g.Excerpt, true); err != nil {
			return err
		}
		proof[ref] = true
	}
	return nil
}

func (p *publicationPlan) verifyAnchor(ref, text string, checkText bool) error {
	id, cursor, anchor := splitRef(ref)
	snap, ok := p.frozen[id]
	if snap.Cursor != cursor {
		snap, ok = p.history[id+"@"+cursor]
	}
	if !ok || anchor == "" {
		return invalid("引用不属于本次冻结的原稿")
	}
	excerpt, err := snap.Section(anchor)
	if err != nil {
		return invalid("原稿锚点不存在 " + anchor)
	}
	if checkText && !strings.Contains(excerpt, text) {
		return invalid("条目缺少直接原文证据 " + anchor)
	}
	return nil
}

func (p *publicationPlan) checkMedia(e *entry) error {
	for _, ref := range e.MediaRefs {
		id, cursor, _ := splitRef(mediaEvidence(ref))
		snap := p.frozen[id]
		if snap.Cursor != cursor {
			snap = p.history[id+"@"+cursor]
		}
		if !slices.Contains(e.Evidence, mediaEvidence(ref)) || !snap.supportsMedia(ref) {
			return invalid("媒体不属于该条目的原稿和锚点")
		}
	}
	if strings.Contains(e.Text, "wiki-asset://") || strings.Contains(e.Text, "[[cite:") {
		return invalid("正文不得自定义系统引用或媒体标识")
	}
	return nil
}

var internalLink = regexp.MustCompile(`\[\[(?:wiki:)?([^|\]\r\n]+)(?:\|([^\]\r\n]+))?\]\]`)
var markdownLink = regexp.MustCompile(`(!?)\[([^\[\]\n]*)\]\(([^()\s]+)\)`)
var fieldIllustration = regexp.MustCompile(`^/field/(sky|plants|water|birds|notes)-[1-3]\.svg$`)

// Resolve links over the final key set. A retired key can degrade to its
// original label. An unknown key must never silently become a valid citation.
func (p *publicationPlan) links(text string) (string, error) {
	if isDeclaration(text) {
		return text, nil
	}
	var problem error
	rewrite := func(raw, label string) string {
		key, _, _ := strings.Cut(raw, "#")
		key = strings.TrimSpace(key)
		if label == "" {
			label = key
		}
		dest := p.redirect(key)
		if p.current[dest] == nil {
			_, retired := p.redirects[key]
			if !retired && p.old[key] == nil {
				problem = invalid("站内链接没有目标 " + key)
			}
			return label
		}
		return "[[wiki:" + dest + "|" + label + "]]"
	}
	text = markdownLink.ReplaceAllStringFunc(text, func(m string) string {
		parts := markdownLink.FindStringSubmatch(m)
		path := parts[3]
		if parts[1] != "" {
			if !fieldIllustration.MatchString(path) {
				problem = invalid("请使用原稿绑定的媒体")
			}
			return m
		}
		if strings.HasPrefix(path, "#") {
			return m
		}
		if strings.Contains(path, ":") || strings.HasPrefix(path, "/") {
			return parts[2]
		}
		return rewrite(path, parts[2])
	})
	text = internalLink.ReplaceAllStringFunc(text, func(m string) string {
		parts := internalLink.FindStringSubmatch(m)
		return rewrite(parts[1], parts[2])
	})
	if strings.Contains(internalLink.ReplaceAllString(text, ""), "[[") {
		return "", invalid("站内链接格式无效")
	}
	return text, problem
}

// Compare the complete candidate population before filtering search results.
// A predicate named by the operator has space-wide identity. Heuristics such
// as a field label or step number are only meaningful inside one page.
type assertion struct {
	page      *candidate
	statement *entry
}

func (p *publicationPlan) adjudicate() {
	global := map[string][]assertion{}
	for _, key := range slices.Sorted(maps.Keys(p.current)) {
		c := p.current[key]
		if c.page.Archived {
			continue
		}
		local := map[string][]assertion{}
		steps := map[string]int{}
		for _, e := range c.entries {
			a := assertion{c, e}
			p.compare(local, assertionKey(e, steps), a)
			p.compare(global, e.AssertionKey, a)
		}
	}
	p.invalidateDependents()
}

func (p *publicationPlan) compare(groups map[string][]assertion, key string, a assertion) {
	if key == "" {
		return
	}
	for _, b := range groups[key] {
		if quotedText(a.statement) == quotedText(b.statement) || !overlap(a.statement.Scopes, b.statement.Scopes) {
			continue
		}
		evidence := slices.Concat(b.statement.Evidence, a.statement.Evidence)
		p.flagConflict(a, evidence)
		if a.page != b.page {
			p.flagConflict(b, evidence)
		} else {
			b.statement.Quality, b.statement.ReviewNote = "conflict", ""
		}
	}
	groups[key] = append(groups[key], a)
}

func (p *publicationPlan) flagConflict(a assertion, evidence []string) {
	a.statement.Quality, a.statement.ReviewNote = "conflict", ""
	c := a.page.page
	c.Quality = "conflict"
	p.issues = append(p.issues, &meta.GovernanceIssue{Kind: "conflict", SchemaId: c.SchemaId, PageKey: c.PageKey,
		Detail: "相同适用范围的原稿表述不一致，请核对引用", Evidence: evidence})
}

func (p *publicationPlan) invalidateDependents() {
	parents := map[string][]string{}
	var queue []string
	for key, c := range p.current {
		if c.page.Archived {
			continue
		}
		if c.page.Quality != "current" {
			queue = append(queue, key)
		}
		for _, link := range pageEdges(c.page, c.schema) {
			if link.Kind == "relation" {
				parents[link.To] = append(parents[link.To], key)
			}
		}
	}
	for len(queue) > 0 {
		target := queue[0]
		queue = queue[1:]
		for _, key := range parents[target] {
			c := p.current[key]
			if c.page.Quality == "current" {
				c.page.Quality = "pending"
				queue = append(queue, key)
			}
		}
	}
}

func assertionKey(e *entry, steps map[string]int) string {
	if len(e.Evidence) == 0 {
		return ""
	}
	id, _, _ := splitRef(e.Evidence[0])
	text := quotedText(e)
	if split := strings.IndexAny(text, ":：="); split > 0 && split < 120 {
		return e.BlockKey + ":" + normalized(text[:split])
	}
	if e.Rule == "items" {
		return ""
	}
	group := id + "#" + e.BlockKey
	steps[group]++
	return e.BlockKey + "#" + strconv.Itoa(steps[group])
}

func overlap(a, b []*scope) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	for _, left := range a {
		for _, right := range b {
			if scopesIntersect(left, right) {
				return true
			}
		}
	}
	return false
}
func scopesIntersect(a, b *scope) bool {
	if a.Subject != "" && b.Subject != "" && a.Subject != b.Subject {
		return false
	}
	for k, v := range a.Values {
		if a.Comparisons[k] != b.Comparisons[k] || a.Catalogs[k] != b.Catalogs[k] {
			continue
		}
		if scopeDomain(a, k).Compare(v, b.Values[k]) == vocabulary.Excluded {
			return false
		}
	}
	return true
}
