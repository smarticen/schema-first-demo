package biz

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"example.com/wiki/internal/domain"
	"github.com/samber/lo"
)

// The selector returns a local block key only. A model cannot submit a
// paragraph, pick an anchor, attach an asset or change applicability.
// A failed choice is retained so compose rejects that entire page.
type sectionTask struct {
	ref, text string
	eligible  []string
}

type sectionGuide struct {
	selector   *typeSelector
	instructed bool
	pending    []sectionTask
	profiles   map[string][]float64
	blocks     map[string]*section
	prior      map[string]map[string]storedSection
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
	if slices.ContainsFunc(parts, func(s string) bool { return isDeclaration(s) || containsMarkup(s) }) {
		return nil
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
	return slices.ContainsFunc(strings.Split(paragraph, "\n"), func(line string) bool {
		line = strings.TrimSpace(line)
		return strings.HasPrefix(line, "#") || strings.HasPrefix(line, "~~~") || strings.Contains(line, "```")
	})
}

var numberedInstruction = regexp.MustCompile(`^\s*\d+[.、)]\s+\S`)

// Only an explicit sequence of steps may become a procedure. Do not
// convert a warning, qualification or free-form note into an instruction.
func compatibleBlock(b *section, part string) bool {
	switch b.Rule {
	case "summary":
		return true
	case "procedure":
		return lo.EveryBy(strings.Split(part, "\n"), numberedInstruction.MatchString)
	case "items":
		return lo.EveryBy(strings.Split(part, "\n"), func(line string) bool {
			return bullet.MatchString(line) && strings.TrimSpace(bullet.ReplaceAllString(line, "")) != ""
		})
	}
	return false
}

func newSectionGuide(t *blueprint, selector *typeSelector) *sectionGuide {
	blocks := lo.KeyBy(t.Blocks, func(b *section) string { return b.Key })
	return &sectionGuide{selector: selector, instructed: instructed(t), blocks: blocks, prior: map[string]map[string]storedSection{}}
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
	if err := decodeProjection(raw, &prior); err != nil {
		return nil, err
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
	eligible := lo.FilterKeys(g.blocks, func(_ string, b *section) bool { return compatibleBlock(b, text) })
	slices.Sort(eligible)
	return sectionTask{ref, text, eligible}
}

func (g *sectionGuide) collect(p *publicationPlan, t *blueprint, doc inputDocument) error {
	parts := p.plainParagraphs(doc.snap)
	if len(parts) == 0 {
		return nil
	}
	known, err := g.previous(p, t, doc)
	if err != nil {
		return err
	}
	for i, text := range parts {
		ref := doc.snap.ID + "@" + doc.snap.Cursor + "#p" + strconv.Itoa(i+1)
		if old, ok := known[ref]; ok {
			b := g.blocks[old.key]
			if b == nil || b.Rule != old.rule {
				if !g.instructed && !instructed(p.schema.published[t.Id]) {
					continue
				}
				b = nil
			}
			p.sectionChoices[ref] = b
		} else if g.selector != nil && g.instructed {
			g.pending = append(g.pending, g.task(ref, text))
		}
	}
	return nil
}

func (g *sectionGuide) flush(ctx context.Context, work *Workspace, p *publicationPlan) error {
	tasks := g.pending
	if len(tasks) == 0 {
		return nil
	}
	g.pending = nil
	if g.profiles == nil {
		if !g.selector.configured() {
			return invalid("请配置板块归类模型、最低分和正数分差，或清空 WIKI_SECTION_MIN")
		}
		var err error
		g.profiles, err = encodeProfiles(ctx, work, p, g.selector.model, g.blocks, func(b *section) string {
			return b.Title + "\n" + routingExcerpt(b.Instructions)
		})
		if err != nil {
			return err
		}
	}
	return domain.BatchEmbeddings(ctx, tasks, func(task sectionTask) (sample, error) {
		return sample{Text: routingExcerpt(task.text)}, nil
	}, p.choices(ctx, work, g.selector.model), func(task sectionTask, v []float64, _ int) error {
		key, err := g.selector.choose(task.eligible, g.profiles, v)
		if err != nil {
			return err
		}
		p.sectionChoices[task.ref] = g.blocks[key]
		return nil
	})
}

func (p *publicationPlan) applySectionHints(ctx context.Context, work *Workspace) error {
	selector := configuredSelector("WIKI_SECTION_MIN")
	guides := map[string]*sectionGuide{}
	p.sectionChoices = map[string]*section{}
	for _, id := range slices.SortedFunc(maps.Keys(p.identity), compareIdentity) {
		c := p.identity[id]
		t := c.schema
		if t == nil || len(t.Blocks) == 0 {
			continue
		}
		if guides[t.Id] == nil {
			// Keep previous assignments even when classification is disabled.
			guides[t.Id] = newSectionGuide(t, selector)
		}
		g, prior := guides[t.Id], p.schema.published[t.Id]
		if (selector == nil || !g.instructed) && (prior == nil || len(prior.Blocks) == 0) {
			continue
		}
		if err := g.placeCandidate(ctx, work, p, c); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(guides)) {
		if err := guides[id].flush(ctx, work, p); err != nil {
			return err
		}
	}
	return nil
}

func (g *sectionGuide) placeCandidate(ctx context.Context, work *Workspace, p *publicationPlan, c *candidate) error {
	for _, doc := range c.documents {
		if doc.previous.Cursor != doc.snap.Cursor && (g.selector == nil || !g.instructed) {
			continue
		}
		if err := g.collect(p, c.schema, doc); err != nil {
			return err
		}
		if len(g.pending) >= domain.EmbeddingBatchSize {
			if err := g.flush(ctx, work, p); err != nil {
				return err
			}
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
