package biz

import (
	"slices"
	"testing"
)

func TestSectionPlacementEligibleShapes(t *testing.T) {
	fixes := &section{Key: "fix", Rule: "procedure", Instructions: "执行步骤"}
	events := &section{Key: "events", Rule: "items"}
	notes := &section{Key: "notes", Rule: "summary"}
	g := newSectionGuide(&blueprint{Blocks: []*section{fixes, notes, events}}, nil)
	for text, want := range map[string][]string{
		"1. 打开\n2. 选择":   {"events", "fix", "notes"},
		"1. 打开\n完成前切勿退出": {"notes"},
		"注意事项":           {"notes"},
		"- 已下架\n- 已停售":   {"events", "notes"},
		"1. \n2. 保存":     {"notes"},
	} {
		if got := g.task("doc@1#p1", text); got.text != text || got.ref != "doc@1#p1" || !slices.Equal(got.eligible, want) {
			t.Fatal(text, got)
		}
	}
}

func TestSectionPlacementRejectsIneligibleInputs(t *testing.T) {
	doc := &originalDocument{revision: "1"}
	inv := &inventory{docs: map[string]*originalDocument{"src": doc}}
	p := publicationPlan{inventory: inv}
	s := Snapshot{ID: "src", Cursor: "1", Content: "含有原件的描述"}
	if len(p.plainParagraphs(s)) != 1 {
		t.Fatal("missing unstructured paragraph")
	}
	for _, edit := range []func(*Snapshot){
		func(r *Snapshot) { r.Cursor = "obsolete" },
		func(r *Snapshot) { r.Content = "## 原文标题\n\n正文" },
		func(r *Snapshot) { r.Content = "段落\n## 另一个标题\n\n正文" },
		func(r *Snapshot) { r.Content = "部门：市场部" },
		func(r *Snapshot) { r.Route = "selected" },
		func(r *Snapshot) { r.Selection = []string{"p1"} },
		func(r *Snapshot) { r.Attributes = map[string]string{"@targets": "[{}]"} },
		func(r *Snapshot) { r.Attributes = map[string]string{"@scopes.p1": "[]"} },
		func(r *Snapshot) { r.Attributes = map[string]string{"@assertion.p1": "异常"} },
		func(r *Snapshot) { r.Attributes = map[string]string{"@entry.p1.0": "pinned"} },
	} {
		r := s
		edit(&r)
		if len(p.plainParagraphs(r)) > 0 {
			t.Fatal("protected paragraph reached classifier", r)
		}
	}
	for _, next := range []originalDocument{{staged: true}, {marked: true}, {derived: true}, {issue: "incomplete"}, {rows: []occurrence{{}}}} {
		next.revision = "1"
		inv.docs["src"] = &next
		if len(p.plainParagraphs(s)) != 0 {
			t.Fatal("protected document reached classifier", next)
		}
	}
}

func TestSectionPlacementNeverBorrowsAnAnchor(t *testing.T) {
	got, err := priorSections([]byte(`[{"block_key":"a","rule":"summary","evidence":["d@v#p1","d@v#p2"]},{"block_key":"b","rule":"items","evidence":["d@v#p1"]}]`))
	if err != nil || got["d@v#p1"].key != "" || got["d@v#p2"].key != "a" {
		t.Fatal(got, err)
	}
	s := Snapshot{ID: "d", Cursor: "v"}
	manual := &section{Key: "manual"}
	chosen := &section{Key: "chosen"}
	p := publicationPlan{sectionChoices: map[string]*section{"d@v#p1": nil, "d@v#p2": chosen}}
	if _, _, err = p.selectSection(layout{}, manual, s, "p1", "原文"); err == nil {
		t.Fatal("silently reassigned an ambiguous paragraph")
	}
	b, text, err := p.selectSection(layout{}, manual, s, "p2", "原文")
	if err != nil || b != chosen || text != "原文" {
		t.Fatal(b, text, err)
	}
	s.Cursor = "other"
	b, text, err = p.selectSection(layout{}, manual, s, "p2", "新文字")
	if err != nil || b != manual || text != "新文字" {
		t.Fatal("borrowed a stale assignment", b, text, err)
	}
}
