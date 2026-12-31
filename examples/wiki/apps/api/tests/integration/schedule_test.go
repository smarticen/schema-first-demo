package integration

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/wiki/internal/domain"
)

// Both due spaces must enter the model while the other is still waiting.
// A serialized tick or a cursor retained on the only connection deadlocks.
func TestScheduledSpacesShareCompilerParallelism(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	entered, proceed := make(chan string, 4), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(proceed) }) }
	defer release()
	base := classifyingModel(t, func(text string) []float64 {
		if strings.HasPrefix(text, "等待-") {
			select {
			case entered <- text:
			case <-ctx.Done():
			}
			select {
			case <-proceed:
			case <-ctx.Done():
			}
		}
		return []float64{1, 0}
	})
	f := base.fixture
	var apps []scenario
	for i, schedule := range []string{"* * * * *", "37 13 * * *", "manual", "38 13 * * *"} {
		space, err := f.deps.Space.CreateSpace(ctx, &domain.Space{Name: "待更新", Slug: fmt.Sprintf("scheduled-%d", i), RefreshSchedule: schedule})
		checkCall(t, err)
		s := scenario{t, f, space.ID.String()}
		apps = append(apps, s)
		s.schema(&domain.MetaSchema{Title: "文档", SchemaKey: "article"})
		s.source(fmt.Sprintf("等待-%d", i), "内容", nil, nil)
	}
	at := time.Date(2026, 9, 1, 13, 37, 51, 0, time.UTC)
	finished := make(chan struct{})
	go func() {
		f.work.Tick(ctx, at, nil)
		close(finished)
	}()
	barrier := map[string]bool{}
	for len(barrier) < 2 {
		select {
		case m := <-entered:
			barrier[m] = true
		case <-finished:
			t.Fatal("tick skipped due spaces", barrier)
		case <-ctx.Done():
			t.Fatal("only reached", barrier)
		}
	}
	if !barrier["等待-0\n内容"] || !barrier["等待-1\n内容"] {
		t.Fatal(barrier)
	}
	for range 3 {
		next, err := f.work.Refresh(ctx, apps[0].space, false, nil)
		checkCall(t, err)
		if next.State != "running" {
			t.Fatalf("second writer: %+v", next)
		}
	}
	release()
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for i, s := range apps {
		s.checkScheduledHistory(ctx, i, []int{2, 1, 0, 0}[i])
	}
}

func (s scenario) checkScheduledHistory(ctx context.Context, i, want int) {
	s.Helper()
	history, err := s.work.History(ctx, s.space, 10)
	checkCall(s.T, err)
	if len(history) != want {
		s.Fatalf("space %d: got %d runs, expected %d", i, len(history), want)
	}
	if len(s.pages()) != min(want, 1) {
		s.Fatal("wrong publication", i)
	}
	for _, r := range history {
		if r.State != "succeeded" {
			s.Fatalf("unexpected run %+v", r)
		}
	}
}
