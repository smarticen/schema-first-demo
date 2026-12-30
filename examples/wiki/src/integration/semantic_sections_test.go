package integration

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	gen "example.com/wiki/internal/biz"
)

func TestSectionPlacementKeepsOriginalAndPriorBinding(t *testing.T) {
	var requests atomic.Int32
	s := classifyingModel(t, func(text string) []float64 {
		requests.Add(1)
		switch text {
		case "症状\n错误信息", "导入表格时出现 ERR_ROW_12":
			return []float64{1, 0}
		case "处理\n执行顺序", "1. 选择工作表\n2. 检查列名":
			return []float64{0, 1}
		default:
			t.Errorf("unexpected model input %q", text)
			return nil
		}
	})
	t.Setenv("WIKI_SECTION_MIN", "0.75")
	kind := s.schema(&gen.MetaSchema{Title: "排障", SchemaKey: "help", Blocks: json.RawMessage(`[{"key":"symptom","title":"症状","rule":"summary","instructions":"错误信息","required":true},{"key":"fix","title":"处理","rule":"procedure","instructions":"执行顺序","required":true}]`)})
	src := s.source("表格导入", "1. 选择工作表\n2. 检查列名\n\n导入表格时出现 ERR_ROW_12", kind, nil)
	s.source("明确标题", "## 症状\n\n网络错误\n\n## 处理\n\n1. 检查网络", kind, nil)
	s.refresh("succeeded")
	got := s.read("help/表格导入.md")
	if len(got.Entries) != 3 || got.Entries[0].BlockKey != "symptom" || got.Entries[0].Text != "导入表格时出现 ERR_ROW_12" ||
		got.Entries[1].BlockKey != "fix" || got.Entries[1].StepNo != 1 || got.Entries[1].Text != "选择工作表" || got.Entries[2].StepNo != 2 || got.Entries[2].Text != "检查列名" {
		t.Fatalf("unexpected sections %+v", got)
	}
	before := make([]string, 0, len(got.Entries))
	for i, row := range got.Entries {
		want := []string{"#p2", "#p1", "#p1"}[i]
		if len(row.Evidence) != 1 || !strings.HasPrefix(row.Evidence[0], src.ID.String()+"@") || !strings.HasSuffix(row.Evidence[0], want) || len(row.Facts) != 0 {
			t.Fatalf("rewritten evidence: %+v", row)
		}
		before = append(before, row.Id)
	}
	if requests.Load() != 4 {
		t.Fatal("expected two profiles and two original paragraphs only", requests.Load())
	}
	t.Setenv("WIKI_SECTION_MIN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	run, err := s.work.Refresh(s.Context(), s.space, true, nil)
	checkCall(t, err)
	if run.State != "succeeded" {
		t.Fatal(run)
	}
	var after []string
	for _, row := range s.read("help/表格导入.md").Entries {
		after = append(after, row.Id)
	}
	if !slices.Equal(before, after) || requests.Load() != 4 {
		t.Fatal("rebuild changed assignments", before, after)
	}
}

func TestSectionPlacementNoPartialPublication(t *testing.T) {
	s := classifyingModel(t, func(text string) []float64 {
		switch text {
		case "资料\n合同资料", "采购合同":
			return []float64{1, 0}
		case "进度\n项目进度", "已确认":
			return []float64{0, 1}
		default:
			return []float64{1, 1}
		}
	})
	t.Setenv("WIKI_SECTION_MIN", "0.65")
	kind := s.schema(&gen.MetaSchema{Title: "订单", SchemaKey: "order", Blocks: json.RawMessage(`[{"key":"data","title":"资料","rule":"summary","instructions":"合同资料","required":true},{"key":"status","title":"进度","rule":"summary","instructions":"项目进度"}]`)})
	doc := s.source("春季订货", "采购合同\n\n已确认", kind, nil)
	s.refresh("succeeded")
	prior := s.generation()
	doc.Config["content"] = "采购合同\n\n暂不明确"
	s.saveAndSync(doc)
	run := s.refresh("failed")
	if s.generation() != prior || !strings.Contains(run.Reason, "第 2 段") {
		t.Fatal("published incomplete document", run)
	}
	doc.Config["content"] = "## 资料\n\n采购合同\n\n## 进度\n\n暂不明确"
	s.saveAndSync(doc)
	s.refresh("succeeded")
	page := s.read("order/春季订货.md")
	if len(page.Entries) != 2 || page.Entries[1].Text != "暂不明确" || page.Entries[1].BlockKey != "status" {
		t.Fatal(page)
	}
}

func TestSectionPlacementNativeCLIP(t *testing.T) {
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
	t.Setenv("WIKI_EMBED_BATCH_TIMEOUT", "4m")
	t.Setenv("WIKI_SECTION_MIN", "0.5")
	t.Setenv("WIKI_CLASSIFY_GAP", "0.05")
	s := example(t)
	kind := s.schema(&gen.MetaSchema{Title: "旅行记录", SchemaKey: "trip", Blocks: json.RawMessage(`[{"key":"coast","title":"海边景观","rule":"summary","instructions":"蓝色的大海和白色的沙滩","required":true},{"key":"snow","title":"冬季运动","rule":"summary","instructions":"雪山上的滑雪运动员","required":true}]`)})
	s.source("假期", "雪山上有一位滑雪运动员\n\n白色沙滩，蓝色大海", kind, nil)
	s.refresh("succeeded")
	page := s.read("trip/假期.md")
	if len(page.Entries) != 2 || page.Entries[0].BlockKey != "coast" || page.Entries[0].Text != "白色沙滩，蓝色大海" ||
		page.Entries[1].BlockKey != "snow" || page.Entries[1].Text != "雪山上有一位滑雪运动员" {
		t.Fatal(page)
	}
}
