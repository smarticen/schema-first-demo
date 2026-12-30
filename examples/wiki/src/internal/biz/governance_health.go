package biz

import (
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/wiki/app/internal/connector"
	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	queries "example.com/wiki/internal/queries"
)

// Dynamic health findings share the inspection transaction with the published
// definitions. They must never be written back as facts or page revisions.
type healthReport struct {
	out      *meta.InspectGovernanceResponse
	reported map[string]bool
}

func (work *Workspace) collectHealth(ctx context.Context, space string, published definitions, out *meta.InspectGovernanceResponse) error {
	r := healthReport{out, map[string]bool{}}
	if err := readRows(work.store.Q(ctx).GovernanceConnectorProblems(ctx, space)).each(r.source); err != nil {
		return err
	}
	marked, err := work.store.Q(ctx).GovernanceHasFacts(ctx, space)
	if err != nil {
		return err
	}
	if marked {
		world, err := work.fullWorld(ctx, space, published)
		if err != nil {
			return err
		}
		r.declarations(world)
	}
	if err := readRows(work.store.Q(ctx).GovernanceRefreshProblems(ctx, space)).each(r.refresh); err != nil {
		return err
	}
	return r.stale(ctx, work.store, space)
}

func (r healthReport) source(row queries.GovernanceConnectorProblemsRow) error {
	var root, name, external, value, child, title string
	root, name, external, value, child, title = row.ID, row.Name, row.ExternalID, row.Detail, row.ID_2, row.Name_2
	p := storedProblem(external, value)
	issue := &meta.GovernanceIssue{Kind: p.Kind, SourceId: root}
	r.reported[root] = true
	if child != "" {
		issue.SourceId = child
		r.reported[child] = true
	}
	if title == "" {
		title = external
	}
	if title != "" {
		name += " · " + title
	}
	issue.Detail = name + " · " + p.Message
	r.out.Issues = append(r.out.Issues, issue)
	return nil
}

func (r healthReport) refresh(row queries.GovernanceRefreshProblemsRow) error {
	var id, name, category, cursor, state, parent string
	id, name, category, cursor, state, parent = row.ID, row.Name, row.SourceType, row.SyncCursor, row.State, row.Metadata
	// A manual retry can repair the connector without changing its cursor.
	// The live issue ledger, not an earlier run, describes a root.
	if r.reported[id] || (parent == "" && connector.Known(category)) {
		return nil
	}
	issue := &meta.GovernanceIssue{Kind: "refresh_error", SourceId: id, Detail: name + " · 上次更新未能处理这份原稿，请核对原文和内容结构"}
	if state == "partial" || cursor == "" {
		issue.Kind = syncProblem
		issue.Detail = name + " · 上次同步未完成，请检查来源后重试"
	}
	r.out.Issues = append(r.out.Issues, issue)
	return nil
}

func staleDays() int {
	days, err := strconv.Atoi(os.Getenv("WIKI_STALE_DAYS"))
	if err != nil || days < 1 || days > 36500 {
		return 90
	}
	return days
}

func (r healthReport) stale(ctx context.Context, db gen.Statements, space string) error {
	days := staleDays()
	cut := time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339Nano)
	return readRows(ops.SpaceID(space).GovernanceStale(ctx, db.Q(ctx), cut)).each(func(record queries.GovernanceStaleRow) error {
		issue := &meta.GovernanceIssue{Kind: "stale"}
		var title, updated string
		issue.PageKey = record.PageKey
		issue.SchemaId = record.SchemaID
		title = record.Title
		updated = record.UpdatedAt
		issue.Detail = fmt.Sprintf("%s · 超过 %d 天未更新，上次更新于 %s", title, days, strings.SplitN(updated, "T", 2)[0])
		r.out.Issues = append(r.out.Issues, issue)
		return nil
	})
}

func (r healthReport) declarations(w *factWorld) {
	for _, id := range slices.Sorted(maps.Keys(w.inv.docs)) {
		d := w.inv.docs[id]
		if !d.marked || d.derived || d.staged || d.issue == "" || r.reported[id] {
			continue
		}
		r.reported[id] = true
		r.out.Issues = append(r.out.Issues, &meta.GovernanceIssue{
			Kind: parseProblem, SourceId: id, Detail: declarationProblem(d.issue),
			Evidence: []string{id + "@" + d.revision},
		})
	}
	var candidates []string
	for id, rows := range w.now.Rows {
		if disagreement(rows) {
			candidates = append(candidates, id)
		}
	}
	slices.Sort(candidates)
	for _, id := range candidates {
		k := w.now.Rows[id][0].Key
		// The very same decision as a reader, across all active originals,
		// without a search filter or a snippet budget hiding a complete side.
		d := w.decide(k, factView{budget: math.MaxInt})
		if d.Status != "conflict" || len(d.Alternatives) < 2 {
			continue
		}
		topic := w.catalog.topics[k.Topic]
		values, refs := conflictSources(d.Alternatives)
		r.out.Issues = append(r.out.Issues, &meta.GovernanceIssue{
			Kind: "conflict", PageKey: topic.key, SchemaId: topic.schema,
			Detail:   conflictDetail(w.catalog.definitions[topic.schema], k, d) + " · " + values,
			Evidence: refs,
		})
	}
}

func conflictDetail(t *blueprint, k factKey, d *retrieve.FactDecision) string {
	parts := []string{d.TopicTitle, d.QuestionMeaning}
	if k.Owner != k.Topic {
		parts = append(parts, d.OwnerTitle)
	}
	switch k.Primary.Kind {
	case "text":
		parts = append(parts, k.Primary.Text)
	case "member":
		parts = append(parts, d.BranchLabel+" / "+d.MemberLabel)
	}
	for _, axis := range k.Axes {
		label := axis.Id
		if f := propertyByKey(t, axis.Id); f != nil && f.Label != "" {
			label = f.Label
		}
		parts = append(parts, label+" = "+axis.Value)
	}
	return strings.Join(parts, " · ")
}

// The original drawer numbers distinct anchors in order. Keep the full
// conjunction beside each value even if the two sides share a dependency.
func conflictSources(alternatives []*retrieve.FactAlternative) (string, []string) {
	var values, references []string
	numbers := map[string]string{}
	for _, a := range alternatives {
		var positions []string
		for _, ref := range a.Evidence {
			if numbers[ref] == "" {
				references = append(references, ref)
				numbers[ref] = strconv.Itoa(len(references))
			}
			positions = append(positions, numbers[ref])
		}
		values = append(values, "「"+a.Value+"」（原文 "+strings.Join(positions, "、")+"）")
	}
	return strings.Join(values, "，"), references
}
