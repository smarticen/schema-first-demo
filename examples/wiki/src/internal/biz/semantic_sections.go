package biz

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The selector returns a local block key only. A model cannot submit a
// paragraph, pick an anchor, attach an asset or change applicability.
// A failed choice is retained so compose rejects that entire page.
type sectionTask struct {
	ref, text string
	eligible  []string
}

type sectionGuide struct {
	selector *typeSelector
	pending  []sectionTask
	profiles map[string][]float64
	blocks   map[string]*section
	prior    map[string]map[string]storedSection
}

type storedSection struct{ key, rule string }

func instructed(t *blueprint) bool {
	return t != nil && slices.ContainsFunc(t.Blocks, func(b *section) bool {
		return strings.TrimSpace(b.Instructions) != ""
	})
}

// Headed documents already have an explicit layout. In particular, do
// not feed an unrecognised heading to a model to undo a block retirement.
func (p *publicationPlan) plainParagraphs(s Snapshot) []string {
	if s.Route != "" || len(s.Selection) != 0 || p.inventory == nil || strings.TrimSpace(s.Content) == "" {
		return nil
	}
	if !p.inventory.originalWithoutClaims(s) || !s.plainLayout() {
		return nil
	}
	parts := paragraphs(s.Content)
	for _, part := range parts {
		if isDeclaration(part) || containsMarkup(part) {
			return nil
		}
	}
	return parts
}

func (s Snapshot) plainLayout() bool {
	for key, value := range s.Attributes {
		if value == "" {
			continue
		}
		if key == "scopes" || key == "@values" || key == "@rules" || key == "@targets" && value != "[]" {
			return false
		}
		if strings.HasPrefix(key, "@scopes") || strings.HasPrefix(key, "@assertion.") || strings.HasPrefix(key, "@entry.") {
			return false
		}
	}
	_, header := literalHeader(s)
	return len(header) == 0
}

func containsMarkup(paragraph string) bool {
	for _, line := range strings.Split(paragraph, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") || strings.HasPrefix(strings.TrimSpace(line), "~~~") || strings.Contains(line, "```") {
			return true
		}
	}
	return false
}

var numberedInstruction = regexp.MustCompile(`^\s*\d+[.、)]\s+\S`)

// Only an explicit sequence of steps may become a procedure. Do not
// convert a warning, qualification or free-form note into an instruction.
func compatibleBlock(b *section, part string) bool {
	if b.Rule == "summary" {
		return true
	}
	for _, line := range strings.Split(part, "\n") {
		switch b.Rule {
		case "procedure":
			if !numberedInstruction.MatchString(line) {
				return false
			}
		case "items":
			if !bullet.MatchString(line) || strings.TrimSpace(bullet.ReplaceAllString(line, "")) == "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func newSectionGuide(t *blueprint, selector *typeSelector) *sectionGuide {
	g := &sectionGuide{selector: selector, blocks: map[string]*section{}, prior: map[string]map[string]storedSection{}}
	for _, b := range t.Blocks {
		g.blocks[b.Key] = b
	}
	return g
}

func (g *sectionGuide) previous(p *publicationPlan, t *blueprint, doc inputDocument) (map[string]storedSection, error) {
	pub := doc.previous
	if pub.ID == "" || pub.Cursor != doc.snap.Cursor || pub.Schema != t.Id {
		return nil, nil
	}
	if known, ok := g.prior[pub.ID]; ok {
		return known, nil
	}
	page := p.byID[pub.ID]
	if page == nil || page.Archived || page.SchemaId != t.Id {
		return nil, invalid("请核对原稿已发布的所属页面")
	}
	known, err := priorSections(page.Entries)
	if err == nil {
		g.prior[pub.ID] = known
	}
	return known, err
}

func priorSections(raw []byte) (map[string]storedSection, error) {
	var prior []*entry
	if len(raw) != 0 {
		if err := json.Unmarshal(raw, &prior); err != nil {
			return nil, err
		}
	}
	known := map[string]storedSection{}
	for _, e := range prior {
		if e == nil {
			return nil, invalid("无法识别原板块的引文")
		}
		for _, ref := range e.Evidence {
			next := storedSection{e.BlockKey, e.Rule}
			if old, ok := known[ref]; ok && old != next {
				next = storedSection{}
			}
			known[ref] = next
		}
	}
	return known, nil
}

func (g *sectionGuide) task(ref, text string) sectionTask {
	var eligible []string
	for _, key := range slices.Sorted(maps.Keys(g.blocks)) {
		if compatibleBlock(g.blocks[key], text) {
			eligible = append(eligible, key)
		}
	}
	return sectionTask{ref, text, eligible}
}

func (g *sectionGuide) collect(p *publicationPlan, t *blueprint, doc inputDocument) ([]sectionTask, error) {
	parts := p.plainParagraphs(doc.snap)
	if len(parts) == 0 {
		return nil, nil
	}
	known, err := g.previous(p, t, doc)
	if err != nil {
		return nil, err
	}
	var tasks []sectionTask
	for i, text := range parts {
		ref := doc.snap.ID + "@" + doc.snap.Cursor + "#p" + strconv.Itoa(i+1)
		if old, ok := known[ref]; ok {
			b := g.blocks[old.key]
			if b == nil || b.Rule != old.rule {
				if !instructed(t) && !instructed(p.schema.published[t.Id]) {
					continue
				}
				b = nil
			}
			p.sectionChoices[ref] = b
		} else if g.selector != nil && instructed(t) {
			tasks = append(tasks, g.task(ref, text))
		}
	}
	return tasks, nil
}

func (g *sectionGuide) vectors(ctx context.Context, work *Workspace, p *publicationPlan) error {
	if g.selector.model == nil || g.selector.minimum == 0 || g.selector.gap == 0 {
		return invalid("请配置板块归类模型、最低分和正数分差，或清空 WIKI_SECTION_MIN")
	}
	g.profiles = map[string][]float64{}
	for keys := range slices.Chunk(slices.Sorted(maps.Keys(g.blocks)), 8) {
		var inputs []sample
		for _, key := range keys {
			b := g.blocks[key]
			inputs = append(inputs, sample{Text: b.Title + "\n" + routingExcerpt(b.Instructions)})
		}
		vectors, err := p.encodeChoices(ctx, work, g.selector.model, inputs)
		if err != nil {
			return err
		}
		for i, key := range keys {
			g.profiles[key] = vectors[i]
		}
	}
	return nil
}

func (g *sectionGuide) assign(ctx context.Context, work *Workspace, p *publicationPlan, tasks []sectionTask) error {
	if len(tasks) == 0 {
		return nil
	}
	if g.profiles == nil {
		if err := g.vectors(ctx, work, p); err != nil {
			return err
		}
	}
	for batch := range slices.Chunk(tasks, 8) {
		var inputs []sample
		for _, task := range batch {
			inputs = append(inputs, sample{Text: routingExcerpt(task.text)})
		}
		vectors, err := p.encodeChoices(ctx, work, g.selector.model, inputs)
		if err != nil {
			return err
		}
		for i, task := range batch {
			key, err := g.selector.choose(task.eligible, g.profiles, vectors[i])
			if err != nil {
				return err
			}
			p.sectionChoices[task.ref] = g.blocks[key]
		}
	}
	return nil
}

func (p *publicationPlan) needsSections(t *blueprint, r *typeSelector) bool {
	if t == nil || len(t.Blocks) == 0 {
		return false
	}
	// Recover the exact assignment on rebuild even when the model has
	// subsequently been turned off or instructions have been removed.
	prior := p.schema.published[t.Id]
	return r != nil && instructed(t) || prior != nil && len(prior.Blocks) > 0
}

func (p *publicationPlan) applySectionHints(ctx context.Context, work *Workspace) error {
	selector := configuredSelector("WIKI_SECTION_MIN")
	guides := map[string]*sectionGuide{}
	p.sectionChoices = map[string]*section{}
	for _, id := range slices.SortedFunc(maps.Keys(p.identity), compareIdentity) {
		c := p.identity[id]
		t := c.schema
		if !p.needsSections(t, selector) {
			continue
		}
		if guides[t.Id] == nil {
			guides[t.Id] = newSectionGuide(t, selector)
		}
		if err := guides[t.Id].placeCandidate(ctx, work, p, c); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(guides)) {
		g := guides[id]
		if err := g.assign(ctx, work, p, g.pending); err != nil {
			return err
		}
	}
	return nil
}

func (g *sectionGuide) placeCandidate(ctx context.Context, work *Workspace, p *publicationPlan, c *candidate) error {
	for _, doc := range c.documents {
		if doc.previous.Cursor != doc.snap.Cursor && (g.selector == nil || !instructed(c.schema)) {
			continue
		}
		tasks, err := g.collect(p, c.schema, doc)
		if err != nil {
			return err
		}
		g.pending = append(g.pending, tasks...)
		if len(g.pending) >= 8 {
			if err = g.assign(ctx, work, p, g.pending); err != nil {
				return err
			}
			g.pending = nil
		}
	}
	return nil
}

func (p *publicationPlan) selectSection(l layout, block *section, s Snapshot, anchor, paragraph string) (*section, string, error) {
	ref := s.ID + "@" + s.Cursor + "#" + anchor
	if chosen, ok := p.sectionChoices[ref]; ok {
		if chosen == nil {
			return nil, "", invalid("无法确定第 " + strings.TrimPrefix(anchor, "p") + " 段所属板块，请在原文中补上板块标题再更新")
		}
		return chosen, paragraph, nil
	}
	if len(l.lookup) > 0 {
		block, paragraph = l.selectBlock(block, paragraph)
	}
	return block, paragraph, nil
}
