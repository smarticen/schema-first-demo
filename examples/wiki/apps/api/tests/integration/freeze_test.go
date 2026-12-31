package integration

import (
	"context"

	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
	"example.com/wiki/internal/biz"
)

// Stop just AFTER release of the input transaction. Tests can run a second
// real transaction without a production-only test hook, a sleep or SQL lock.
type freezeKey struct{}
type freezeBarrier struct {
	domain.Statements
	armed    atomic.Bool
	snapshot chan struct{}
	resume   chan struct{}
}

type freezeQueries struct{ queries.Querier }

func (g *freezeBarrier) Q(ctx context.Context) queries.Querier {
	return freezeQueries{g.Statements.Q(ctx)}
}

func (q freezeQueries) PageReviews(ctx context.Context, spaceID string) ([]queries.PageReviewsRow, error) {
	if mark, ok := ctx.Value(freezeKey{}).(*bool); ok {
		*mark = true
	}
	return q.Querier.PageReviews(ctx, spaceID)
}

func (g *freezeBarrier) InTx(ctx context.Context, fn func(context.Context) error) error {
	mark := false
	err := g.Statements.InTx(ctx, func(tx context.Context) error { return fn(context.WithValue(tx, freezeKey{}, &mark)) })
	if err != nil || !mark || !g.armed.CompareAndSwap(true, false) {
		return err
	}
	close(g.snapshot)
	select {
	case <-g.resume:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func freezeScenario(t *testing.T) (scenario, *freezeBarrier) {
	t.Helper()
	f := newTestData(t)
	g := &freezeBarrier{Statements: f.deps.Statements, snapshot: make(chan struct{}), resume: make(chan struct{})}
	f.deps.Statements = g
	f.work = biz.Build(f.deps).(*biz.Workspace)
	withPublisher(t, f)
	space, err := f.deps.Space.CreateSpace(t.Context(), &domain.Space{Name: "冻结批次", Slug: "cut"})
	checkCall(t, err)
	return scenario{t, f, space.ID.String()}, g
}
func (g *freezeBarrier) during(s scenario, expected string, operation func()) biz.Run {
	s.Helper()
	g.armed.Store(true)
	type result struct {
		r   biz.Run
		err error
	}
	finished := make(chan result, 1)
	go func() { r, err := s.work.Refresh(s.Context(), s.space, false, nil); finished <- result{r, err} }()
	release := sync.OnceFunc(func() { close(g.resume) })
	defer release()
	select {
	case <-g.snapshot:
	case reply := <-finished:
		s.Fatal("did not freeze", reply.r, reply.err)
	case <-time.After(90 * time.Second):
		s.Fatal("no frozen snapshot")
	}
	operation()
	release()
	reply := <-finished
	checkCall(s.T, reply.err)
	if reply.r.State != expected {
		s.Fatalf("expected %s got %+v", expected, reply.r)
	}
	return reply.r
}

func TestFrozenDefinitionPreservesNewSave(t *testing.T) {
	for _, result := range []string{"succeeded", "failed", "retired"} {
		t.Run(result, func(t *testing.T) {
			s, g := freezeScenario(t)
			props := json.RawMessage(`[{"key":"team","value_type":"text"}]`)
			typ := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "doc", Properties: props})
			s.source("安装", "原始说明", typ, nil)
			s.refresh("succeeded")
			before := s.generation()
			typ.Title = "新版指南"
			switch result {
			case "failed":
				typ.Properties = json.RawMessage(`[{"key":"team","value_type":"text","required":true}]`)
			case "retired":
				typ.Properties = json.RawMessage(`[]`)
			}
			typ = s.schema(typ)
			want := "succeeded"
			if result == "failed" {
				want = "failed"
			}
			g.during(s, want, func() {
				typ.Title = "指南"
				typ.Properties = props
				s.schema(typ)
				if len(s.inspect().Pending) != 0 {
					t.Fatal("target not restored during compilation")
				}
			})
			s.checkFrozenTarget(result, before)
		})
	}
}

func (s scenario) checkFrozenTarget(result string, before int64) {
	s.Helper()
	report := s.inspect()
	if len(report.Published) != 1 {
		s.Fatal("lost published schema", report)
	}
	if result == "failed" {
		if s.generation() != before || report.Published[0].Title != "指南" || len(report.Pending) > 0 {
			s.Fatal("failed cut overwrote latest save", report)
		}
		s.refresh("succeeded")
		if s.generation() <= before {
			s.Fatal("retry without a net edit was dropped")
		}
		return
	}
	if report.Published[0].Title != "新版指南" || len(report.Pending) != 1 || report.Pending[0].Title != "指南" {
		s.Fatal("frozen cut overwrote subsequent target", report)
	}
	if result == "retired" {
		if len(report.Pending[0].BlockedBy) == 0 {
			s.Fatal("removed field identity silently revived", report)
		}
		s.refresh("failed")
		if len(s.inspect().Published[0].Properties) > 0 {
			s.Fatal("retired field became active")
		}
		return
	}
	s.refresh("succeeded")
	if active := s.inspect(); active.Published[0].Title != "指南" || len(active.Pending) != 0 {
		s.Fatal(active)
	}
}

func TestWithdrawalAfterFreezeNeverPublishes(t *testing.T) {
	s, g := freezeScenario(t)
	typ, doc, id := s.textQuestion()
	typ.Title = "下一版"
	s.schema(typ)
	g.during(s, "failed", func() {
		checkCall(t, s.deleteSource(t.Context(), doc.ID))
		if _, err := s.work.Read(t.Context(), s.space, doc.ID.String(), ""); err == nil {
			t.Fatal("source survived loss")
		}
	})
	if _, err := s.work.ReadPublishedPage(t.Context(), &wiki.ReadPublishedPageRequest{SpaceId: s.space, PageKey: "settings/打印.md"}); err == nil {
		t.Fatal("old page returned after stale worker finished")
	}
	if d := s.query(switchRequest(id, "R2")).Decision; d == nil || d.Status == "certain" || d.Value != "" {
		t.Fatal(d)
	}
	if live := s.inspect(); live.Published[0].Title != "设置" || len(live.Pending) != 1 {
		t.Fatal("stale batch replaced definitions", live)
	}
}

func TestReorderCannotMaskTighterEnum(t *testing.T) {
	s := example(t)
	typ := s.schema(&domain.MetaSchema{Title: "步骤", SchemaKey: "docs",
		Blocks:     json.RawMessage(`[{"key":"first","title":"先决条件","rule":"items"},{"key":"second","title":"检查","rule":"items"}]`),
		Properties: json.RawMessage(`[{"key":"region","value_type":"text","value_policy":"strict","options":"东\n西"}]`)})
	doc := s.source("准备", "## 先决条件\n\n- 开机\n\n## 检查\n\n- 灯亮", typ, map[string]string{"region": "东"})
	s.refresh("succeeded")
	old := s.read("docs/准备.md")
	typ.Blocks = json.RawMessage(`[{"key":"second","title":"检查","rule":"items"},{"key":"first","title":"先决条件","rule":"items"}]`)
	typ.Properties = json.RawMessage(`[{"key":"region","value_type":"text","value_policy":"strict","options":"西"},{"key":"notes","value_type":"text"}]`)
	s.schema(typ)
	impact := s.inspect().Pending
	if len(impact) != 1 || impact[0].Strategy != "rebuild" || !strings.Contains(strings.Join(impact[0].Warnings, ""), "顺序") {
		t.Fatalf("incomplete preview: %s", jsonString(impact))
	}
	s.refresh("failed")
	if got := s.read(old.PageKey); got.Version != old.Version || got.MarkdownBody != old.MarkdownBody {
		t.Fatal("mixed order after failure")
	}
	doc.Config["region"] = "西"
	s.saveAndSync(doc)
	s.refresh("succeeded")
	if next := s.read(old.PageKey); next.Attributes["region"] != "西" || !strings.HasPrefix(next.MarkdownBody, "## 检查") || next.TopicId != old.TopicId {
		t.Fatal(next)
	}
}
