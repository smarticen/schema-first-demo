package biz

import (
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	"testing"
)

func TestOldStepProjectionCannotReuseUnlocatedIllustration(t *testing.T) {
	s := Snapshot{ID: "a", Cursor: "v1", Content: "## 操作\n\n1. 打开\n2. 保存", Media: []mediaObject{{ID: "a", Anchor: "p2"}, {ID: "a~2", Anchor: "p2", Line: 2}}}
	makeRow := func() *scored {
		return &scored{id: 4, hit: &retrieve.SearchHit{StepNo: 1, Snippet: "打开", AssetIds: []string{"a@v1#p2", "a~2@v1#p2"}}, signals: signals{visual: 1, semantic: 1}}
	}
	open, save, original := makeRow(), makeRow(), makeRow()
	save.hit.StepNo, save.hit.Snippet = 2, "保存"
	original.hit.StepNo, original.hit.Snippet = 0, "1. 打开\n2. 保存"
	q := searchSet{mountScores: map[int64]map[string]float64{4: {"a@v1#p2": 1, "a~2@v1#p2": 0.7}}}
	q.checkStepMounts(s, []*scored{open, save, original})
	if len(open.hit.AssetIds) != 0 || open.visual != 0 || open.semantic != 0 {
		t.Fatal("unlocated mount affected another step", open)
	}
	for _, row := range []*scored{save, original} {
		if len(row.hit.AssetIds) != 1 || row.hit.AssetIds[0] != "a~2@v1#p2" || row.semantic != 0.7 {
			t.Fatal(row)
		}
	}
}
