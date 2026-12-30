package biz

import (
	"context"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// Classification is opt-in even on installations using a retrieval encoder.
// Scores only choose between existing types. The model cannot supply a
// canonical identity, field, condition, source text, anchor or fact.
type typeSelector struct {
	model        *encoder
	minimum, gap int
	pending      []unclassified
}

type unclassified struct {
	snap       Snapshot
	candidates []string
	skip       bool
}

const million = 1_000_000

func typeSelection() *typeSelector {
	return configuredSelector("WIKI_CLASSIFY_MIN")
}

func configuredSelector(threshold string) *typeSelector {
	value := strings.TrimSpace(os.Getenv(threshold))
	if value == "" {
		return nil
	}
	gap := strings.TrimSpace(os.Getenv("WIKI_CLASSIFY_GAP"))
	if gap == "" {
		gap = "0.08"
	}
	return &typeSelector{model: deploymentEncoder(), minimum: positiveScore(value), gap: positiveScore(gap)}
}

func positiveScore(value string) int {
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || !(number > 0 && number <= 1) {
		return 0
	}
	return int(math.Round(number * million))
}

// Explicit selections, facts, copies, already placed documents and
// ambiguous literal matches must never be resolved by similarity.
func (p *publicationPlan) queueSelection(s Snapshot, previous Publication, skip bool) bool {
	if p.selector == nil || previous.ID != "" || previous.Schema != "" || s.Route != "" || strings.TrimSpace(s.Content) == "" {
		return false
	}
	if !p.inventory.ordinaryText(s) {
		return false
	}
	u := unclassified{snap: s, skip: skip}
	for _, id := range slices.Sorted(maps.Keys(p.schema.queued)) {
		if p.mayClassify(s, previous, p.schema.queued[id]) {
			u.candidates = append(u.candidates, id)
		}
	}
	if len(u.candidates) == 0 {
		return false
	}
	p.selector.pending = append(p.selector.pending, u)
	return true
}

// The sorted IDs are assigned locally to an ordered batch of embeddings.
// Empty or truncated batches cannot exclude a competing type from the vote.
// Integer comparisons match Governance.Assistance, including exact ties.
func (r *typeSelector) choose(ids []string, profiles map[string][]float64, doc []float64) (string, error) {
	best, runnerUp := -million-1, -million-1
	var id string
	for _, key := range ids {
		vector := profiles[key]
		if len(vector) == 0 || len(doc) != len(vector) {
			return "", invalid("归类模型未完整返回候选向量")
		}
		score := int(math.Round(cosine(vector, doc) * million))
		if score > best {
			id, best, runnerUp = key, score, best
		} else {
			runnerUp = max(runnerUp, score)
		}
	}
	if best < r.minimum || best-runnerUp < r.gap {
		return "", nil
	}
	return id, nil
}

// Never hold a database transaction across a model request. Recheck each
// outgoing batch, and again after the response and at the actual commit.
func (p *publicationPlan) checkSelection(ctx context.Context, work *Workspace) error {
	if err := work.check(ctx, p.space); err != nil {
		return err
	}
	var generation, inputs, permissions int64
	cutEpochsRow, err := work.store.Q(ctx).CutEpochs(ctx, p.space)
	if err != nil {
		return err
	}
	generation = cutEpochsRow.Generation
	inputs = cutEpochsRow.InputGeneration
	permissions = cutEpochsRow.PermissionEpoch
	if generation != p.generation || inputs != p.inputs || permissions != p.access {
		return invalid("归类期间原稿、发布或权限已改变，请重试")
	}
	return nil
}

func (p *publicationPlan) encodeChoices(ctx context.Context, work *Workspace, model *encoder, inputs []sample) ([][]float64, error) {
	if err := p.checkSelection(ctx, work); err != nil {
		return nil, err
	}
	child, cancel := context.WithTimeout(ctx, model.batchTimeout)
	defer cancel()
	vectors, err := model.encode(child, inputs)
	if err != nil {
		return nil, invalid("自动归类暂不可用，原件已保留。请核对模型并重试")
	}
	return vectors, p.checkSelection(ctx, work)
}

func (p *publicationPlan) typeVectors(ctx context.Context, work *Workspace) (map[string][]float64, error) {
	profiles := map[string][]float64{}
	for _, request := range p.selector.pending {
		for _, id := range request.candidates {
			profiles[id] = nil
		}
	}
	for batch := range slices.Chunk(slices.Sorted(maps.Keys(profiles)), 8) {
		var inputs []sample
		for _, id := range batch {
			t := p.schema.queued[id]
			inputs = append(inputs, sample{Text: t.Title + "\n" + t.Hint})
		}
		vectors, err := p.encodeChoices(ctx, work, p.selector.model, inputs)
		if err != nil {
			return nil, err
		}
		for i, id := range batch {
			profiles[id] = vectors[i]
		}
	}
	return profiles, nil
}

func (p *publicationPlan) applySelections(ctx context.Context, work *Workspace) error {
	r := p.selector
	if r == nil || len(r.pending) == 0 {
		return nil
	}
	if r.model == nil || r.minimum == 0 || r.gap == 0 {
		return invalid("请配置归类模型、最低分和正数分差，或清空 WIKI_CLASSIFY_MIN 停用自动归类")
	}
	profiles, err := p.typeVectors(ctx, work)
	if err != nil {
		return err
	}
	for batch := range slices.Chunk(r.pending, 8) {
		if err := p.selectBatch(ctx, work, profiles, batch); err != nil {
			return err
		}
	}
	return nil
}

func (p *publicationPlan) selectBatch(ctx context.Context, work *Workspace, profiles map[string][]float64, batch []unclassified) error {
	var inputs []sample
	for _, u := range batch {
		s := u.snap
		inputs = append(inputs, sample{Text: s.Name + "\n" + routingExcerpt(s.Content)})
	}
	vectors, err := p.encodeChoices(ctx, work, p.selector.model, inputs)
	if err != nil {
		return err
	}
	for i, u := range batch {
		id, err := p.selector.choose(u.candidates, profiles, vectors[i])
		if err != nil {
			return err
		}
		if err = p.placeSelection(u, id); err != nil {
			return err
		}
	}
	return nil
}

func routingExcerpt(text string) string {
	const limit = 2048
	n := 0
	for i := range text {
		if n == limit {
			return text[:i]
		}
		n++
	}
	return text
}

func (p *publicationPlan) placeSelection(u unclassified, id string) error {
	if id == "" {
		p.issues = append(p.issues, &meta.GovernanceIssue{Kind: "ambiguous_type", SourceId: u.snap.ID, Detail: "归类证据不足，请指定原稿的页面类型"})
		if u.skip {
			p.skipped[u.snap.ID] = true
			return nil
		}
	}
	return p.group(p.schema.queued[id], inputDocument{snap: u.snap})
}

func (inv *inventory) ordinaryText(s Snapshot) bool {
	for _, key := range []string{"@targets", "schema_id", "event_id", "topic", "@values", "@rules", "scopes", "@scopes"} {
		if s.Attributes[key] != "" {
			return false
		}
	}
	return inv.originalWithoutClaims(s)
}

func (inv *inventory) originalWithoutClaims(s Snapshot) bool {
	doc := inv.docs[s.ID]
	return doc != nil && doc.revision == s.Cursor && !inv.invalid[s.ID] &&
		!doc.staged && !doc.marked && !doc.derived && doc.issue == "" && len(doc.rows) == 0
}
