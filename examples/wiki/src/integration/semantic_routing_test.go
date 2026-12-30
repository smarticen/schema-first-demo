package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/wiki/app/internal/biz"
	gen "example.com/wiki/internal/biz"
)

func classifyingModel(t *testing.T, reply func(string) []float64) scenario {
	t.Helper()
	// Build the fixture without the background search indexer. It uses
	// the same deployment encoder and can legitimately encode any raw
	// document. Here we observe only the compiler's classification calls.
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Inputs []struct{ Text string } }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "input", http.StatusBadRequest)
			return
		}
		var batch [][]float64
		for _, row := range input.Inputs {
			if v := reply(row.Text); v != nil {
				batch = append(batch, v)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"vectors": batch})
	}))
	t.Cleanup(server.Close)
	t.Setenv("WIKI_EMBED_URL", server.URL)
	t.Setenv("WIKI_EMBED_MODEL", "routing")
	t.Setenv("WIKI_EMBED_BATCH_TIMEOUT", "2m")
	t.Setenv("WIKI_CLASSIFY_MIN", "0.7")
	t.Setenv("WIKI_CLASSIFY_GAP", "0.07")
	return s
}

func TestSemanticRoutingRespectsIdentityAndLiteralEvidence(t *testing.T) {
	var calls atomic.Int32
	s := classifyingModel(t, func(text string) []float64 {
		calls.Add(1)
		switch {
		case strings.HasPrefix(text, "故障排查\n"):
			return []float64{1, 0}
		case strings.HasPrefix(text, "采购参考\n"):
			return []float64{0, 1}
		case strings.HasPrefix(text, "服务中止\n"):
			return []float64{0.98, 0.02}
		case strings.HasPrefix(text, "存疑\n"):
			return []float64{1, 1}
		default:
			t.Errorf("protected or explicit input reached classifier %q", text)
			return nil
		}
	})
	guide := s.schema(&gen.MetaSchema{Title: "故障排查", SchemaKey: "errors", Hint: "诊断和修复"})
	purchase := s.schema(&gen.MetaSchema{Title: "采购参考", SchemaKey: "buy", Hint: "订单流程"})
	// The fence index may select this regular sentence for verification.
	// It remains ordinary text and can still receive a type suggestion.
	s.source("服务中止", "应用启动时显示 E003。另见 ares-facts 说明里的 ~~~ 示例。", nil, nil)
	s.source("服务中止", "重建后显示 E004", nil, nil)
	s.source("存疑", "成功后关闭窗口", nil, nil)
	s.source("已选", "不能改写", purchase, nil)
	s.source("采购参考目录", "按标题归类", nil, nil)
	s.source("故障排查与采购参考", "两个字面候选", nil, nil)
	s.refresh("succeeded")
	keys := map[string]bool{}
	plain, exact := 0, 0
	for _, p := range s.pages() {
		switch p.SchemaId {
		case guide.ID.String():
			keys[p.PageKey] = true
			if p.Title != "服务中止" || !strings.HasPrefix(p.IdentityKey, "document:") {
				t.Fatal(p)
			}
			if r := s.read(p.PageKey); len(r.Entries) != 1 || len(r.Entries[0].Evidence) != 1 || !strings.HasPrefix(r.Entries[0].Text, "应用启动时显示 E003") && !strings.HasPrefix(r.Entries[0].Text, "重建后显示 E004") {
				t.Fatal("evidence changed", r)
			}
		case purchase.ID.String():
			exact++
		case "":
			plain++
		}
	}
	if len(keys) != 2 || exact != 2 || plain != 2 || calls.Load() != 5 {
		t.Fatalf("placements=%v, exact=%d, abstained=%d, encoded=%d", keys, exact, plain, calls.Load())
	}
	s.refresh("succeeded")
	if calls.Load() != 5 {
		t.Fatal("an unchanged document was classified twice")
	}
}

func TestSemanticRoutingMissingCompetitorCannotWin(t *testing.T) {
	var omit atomic.Bool
	omit.Store(true)
	s := classifyingModel(t, func(text string) []float64 {
		if strings.HasPrefix(text, "手册\n") {
			if omit.Load() {
				return nil
			}
			return []float64{0, 1}
		}
		return []float64{1, 0}
	})
	s.schema(&gen.MetaSchema{Title: "手册", SchemaKey: "manual"})
	guide := s.schema(&gen.MetaSchema{Title: "技术支持", SchemaKey: "support"})
	doc := s.source("启动中止", "启动发生 E001", nil, nil)
	s.refresh("failed")
	if len(s.pages()) != 0 {
		t.Fatal("incomplete comparison published")
	}
	src, err := s.deps.Source.GetSource(t.Context(), doc.ID)
	checkCall(t, err)
	if src.SyncCursor == "" {
		t.Fatal("missing raw observation")
	}
	omit.Store(false)
	s.refresh("succeeded")
	if pages := s.pages(); len(pages) != 1 || pages[0].SchemaId != guide.ID.String() {
		t.Fatal(pages)
	}
}

func TestSemanticRoutingConcurrentRevision(t *testing.T) {
	entered, leave := make(chan struct{}), make(chan struct{})
	var wait, release sync.Once
	unblock := func() { release.Do(func() { close(leave) }) }
	defer unblock()
	s := classifyingModel(t, func(text string) []float64 {
		if strings.Contains(text, "旧段落") {
			wait.Do(func() { close(entered) })
			<-leave
		}
		return []float64{1, 0}
	})
	s.schema(&gen.MetaSchema{Title: "手册", SchemaKey: "manual"})
	doc := s.source("实例", "旧段落", nil, nil)
	ctx, cancel := context.WithTimeout(s.Context(), 90*time.Second)
	defer cancel()
	type outcome struct {
		run biz.Run
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		r, err := s.work.Refresh(ctx, s.space, false, nil)
		done <- outcome{r, err}
	}()
	select {
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case early := <-done:
		t.Fatal("model was bypassed", early)
	case <-entered:
	}
	fresh, err := s.deps.Source.GetSource(ctx, doc.ID)
	checkCall(t, err)
	fresh.Config["content"] = "新的原稿"
	_, err = s.deps.Source.UpdateSource(ctx, fresh)
	checkCall(t, err)
	_, _, err = s.work.Sync(ctx, doc.ID.String(), false)
	checkCall(t, err)
	unblock()
	select {
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case r := <-done:
		checkCall(t, r.err)
		if r.run.State != "failed" || !strings.Contains(r.run.Reason, "归类期间") || len(s.pages()) != 0 {
			t.Fatalf("late selection survived: %+v", r.run)
		}
	}
	s.refresh("succeeded")
	if got := s.read("manual/实例.md"); len(got.Entries) != 1 || got.Entries[0].Text != "新的原稿" {
		t.Fatal(got)
	}
}

func TestSemanticRoutingNativeCLIP(t *testing.T) {
	endpoint := os.Getenv("WIKI_TEST_CLIP_URL")
	if endpoint == "" {
		t.Skip("set WIKI_TEST_CLIP_URL to the reference encoder")
	}
	model := os.Getenv("WIKI_TEST_CLIP_MODEL")
	if model == "" {
		model = "cn-clip-b16-v1-1e714f39979de72da95299fb"
	}
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", endpoint)
	t.Setenv("WIKI_EMBED_MODEL", model)
	t.Setenv("WIKI_EMBED_BATCH_TIMEOUT", "3m")
	t.Setenv("WIKI_CLASSIFY_MIN", "0.5")
	t.Setenv("WIKI_CLASSIFY_GAP", "0.05")
	s := example(t)
	sea := s.schema(&gen.MetaSchema{Title: "海边景观", SchemaKey: "sea", Hint: "蓝色的大海和白色的沙滩"})
	snow := s.schema(&gen.MetaSchema{Title: "冬季运动", SchemaKey: "snow", Hint: "雪山上的滑雪运动员"})
	s.source("蓝色海岸", "白色沙滩，蓝色大海", nil, nil)
	s.source("滑雪比赛", "雪山上有一位滑雪运动员", nil, nil)
	s.refresh("succeeded")
	if pages := s.pages(); len(pages) != 2 {
		t.Fatal(pages)
	}
	for _, p := range s.pages() {
		want := map[string]string{"蓝色海岸": sea.ID.String(), "滑雪比赛": snow.ID.String()}
		if p.SchemaId == "" || p.SchemaId != want[p.Title] {
			t.Fatal(p)
		}
	}
}
