package biz

import (
	"context"
	"errors"
	"slices"
	"testing"

	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

type withdrawalTrace struct {
	queries.Querier
	calls []string
	fail  int
	cause error
}

func (q *withdrawalTrace) record(call string) error {
	q.calls = append(q.calls, call)
	if len(q.calls) == q.fail {
		return q.cause
	}
	return nil
}

func (q *withdrawalTrace) ClearRawSearch(_ context.Context, a queries.ClearRawSearchParams) error {
	return q.record("raw:" + a.SpaceID + "/" + a.Subject)
}
func (q *withdrawalTrace) ClearShares(_ context.Context, a queries.ClearSharesParams) error {
	return q.record("shares:" + a.SpaceID + "/" + a.SourceID)
}
func (q *withdrawalTrace) ClearRoutes(_ context.Context, id string) error {
	return q.record("routes:" + id)
}
func (q *withdrawalTrace) ClearPointer(_ context.Context, id string) error {
	return q.record("pointer:" + id)
}

func TestWithdrawalStepsStopAtFirstError(t *testing.T) {
	want := []string{"raw:room/item", "shares:room/item", "routes:item", "pointer:item"}
	for fail := 0; fail <= len(want); fail++ {
		trace := &withdrawalTrace{fail: fail}
		n := len(want)
		if fail != 0 {
			trace.cause = errors.New("write failed")
			n = fail
		}
		w := withdrawal{publicationPlan: &publicationPlan{space: "room"}}
		err := w.withdrawSource(t.Context(), trace, "item")
		if err != trace.cause || !slices.Equal(trace.calls, want[:n]) {
			t.Fatalf("failure at %d: calls %v, err %v", fail, trace.calls, err)
		}
	}
}

type operationLookup struct {
	queries.Querier
	arg queries.RevisionParams
}

func (q *operationLookup) Revision(_ context.Context, arg queries.RevisionParams) (queries.RevisionRow, error) {
	q.arg = arg
	return queries.RevisionRow{SourceID: arg.ID, Cursor: arg.Revision}, nil
}

func TestScopedRevisionUsesNamedKeys(t *testing.T) {
	q := &operationLookup{}
	row, err := ops.SpaceID("room").ID("source").Revision(t.Context(), q, "revision")
	if err != nil || q.arg.SpaceID != "room" || row.SourceID != "source" || row.Cursor != "revision" {
		t.Fatalf("revision argument %+v result %+v error %v", q.arg, row, err)
	}
}

func TestProjectionChecksCountsAndWithholdsRawProblems(t *testing.T) {
	const max = 1<<31 - 1
	summary, err := ops.ProjectSpaceSummaries(queries.SpaceSummariesRow{Count: max})
	if err != nil || summary.Members != max {
		t.Fatalf("max member count = %+v, %v", summary, err)
	}
	for _, n := range []int64{max + 1, -max - 2} {
		if out, err := ops.ProjectFrequentEntities(queries.FrequentEntitiesRow{N: n}); err == nil || out != nil {
			t.Fatalf("unexpected result for %d references: %+v, %v", n, out, err)
		}
	}
	issue, err := ops.ProjectVisibleConnectorIssues(queries.VisibleConnectorIssuesRow{
		ExternalID: "doc", Detail: "private upstream detail", UpdatedAt: "now",
	})
	if err != nil || issue.ExternalId != "doc" || issue.Updated != "now" || issue.Reason != "" {
		t.Fatalf("unfiltered connector problem = %+v, %v", issue, err)
	}
}
