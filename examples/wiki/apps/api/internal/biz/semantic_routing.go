package biz

import (
	"cmp"
	"context"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	"github.com/samber/lo"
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
	gap := cmp.Or(strings.TrimSpace(os.Getenv("WIKI_CLASSIFY_GAP")), "0.08")
	return &typeSelector{model: deploymentEncoder(), minimum: positiveScore(value), gap: positiveScore(gap)}
}

func (r *typeSelector) configured() bool {
	return r.model != nil && r.minimum > 0 && r.gap > 0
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
	ids := lo.FilterKeys(p.schema.queued, func(_ string, t *blueprint) bool { return p.mayClassify(s, previous, t) })
	if len(ids) == 0 {
		return false
	}
	slices.Sort(ids)
	p.selector.pending = append(p.selector.pending, unclassified{s, ids, skip})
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
	cut, err := work.cut(ctx, p.space)
	if err != nil {
		return err
	}
	if cut.Generation != p.generation || cut.Inputs != p.inputs || cut.Permission != p.access {
		return invalid("归类期间原稿、发布或权限已改变，请重试")
	}
	return nil
}

func (p *publicationPlan) choices(ctx context.Context, work *Workspace, model *encoder) func([]sample) ([][]float64, error) {
	return func(inputs []sample) ([][]float64, error) {
		if err := p.checkSelection(ctx, work); err != nil {
			return nil, err
		}
		child, cancel := context.WithTimeout(ctx, model.batchTimeout)
		defer cancel()
		vectors, err := model.Embed(child, domain.EmbeddingSimilarity, inputs)
		if err != nil {
			return nil, invalid("自动归类暂不可用，原件已保留。请核对模型并重试")
		}
		return vectors, p.checkSelection(ctx, work)
	}
}

func encodeProfiles[T any](ctx context.Context, work *Workspace, p *publicationPlan, model *encoder, candidates map[string]T, text func(T) string) (map[string][]float64, error) {
	profiles := make(map[string][]float64, len(candidates))
	err := domain.BatchEmbeddings(ctx, slices.Sorted(maps.Keys(candidates)), func(key string) (sample, error) {
		return sample{Text: text(candidates[key])}, nil
	}, p.choices(ctx, work, model), func(key string, v []float64, _ int) error {
		profiles[key] = v
		return nil
	})
	return profiles, err
}

func (p *publicationPlan) applySelections(ctx context.Context, work *Workspace) error {
	r := p.selector
	if r == nil || len(r.pending) == 0 {
		return nil
	}
	if !r.configured() {
		return invalid("请配置归类模型、最低分和正数分差，或清空 WIKI_CLASSIFY_MIN 停用自动归类")
	}
	candidates := definitions{}
	for _, request := range r.pending {
		for _, id := range request.candidates {
			candidates[id] = p.schema.queued[id]
		}
	}
	profiles, err := encodeProfiles(ctx, work, p, r.model, candidates, func(t *blueprint) string {
		return t.Title + "\n" + t.Hint
	})
	if err != nil {
		return err
	}
	return domain.BatchEmbeddings(ctx, r.pending, func(u unclassified) (sample, error) {
		return sample{Text: u.snap.Name + "\n" + routingExcerpt(u.snap.Content)}, nil
	}, p.choices(ctx, work, r.model), func(u unclassified, v []float64, _ int) error {
		id, err := r.choose(u.candidates, profiles, v)
		if err != nil {
			return err
		}
		return p.placeSelection(u, id)
	})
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
	keys := []string{"@targets", "schema_id", "event_id", "topic", "@values", "@rules", "scopes", "@scopes"}
	return lo.EveryBy(keys, func(key string) bool { return s.Attributes[key] == "" }) && inv.originalWithoutClaims(s)
}

func (inv *inventory) originalWithoutClaims(s Snapshot) bool {
	doc := inv.docs[s.ID]
	return doc != nil && doc.revision == s.Cursor && !inv.invalid[s.ID] &&
		!doc.staged && !doc.marked && !doc.derived && doc.issue == "" && len(doc.rows) == 0
}
