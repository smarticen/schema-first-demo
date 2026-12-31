package biz

import (
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"

	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestBlueprintPreviewRejectsStaleEditsAndKeepsReadableErrors(t *testing.T) {
	target := &blueprint{Id: "manual", SchemaKey: "manual", Title: "手册", Kind: "entity", Version: 3, InstancePolicy: "free"}
	e := &evolution{queued: definitions{target.Id: target}}
	stale := *target
	stale.Version = 2
	for _, move := range []retirement{{}, {strategy: "merge", target: "other"}, {strategy: "delete"}} {
		if _, err := e.previewTarget(&stale, move); !errors.IsConflict(err) || !strings.Contains(problemMessage(err), "重新预览") {
			t.Fatalf("stale target unexpectedly accepted: %v", err)
		}
	}
	original, err := e.previewTarget(&blueprint{Id: target.Id}, retirement{strategy: "archive"})
	if err != nil || original != target {
		t.Fatalf("identity-only preview failed: %v", err)
	}
	broken := *target
	broken.InstancePolicy = "strict"
	report := e.preview(&broken, retirement{})
	if len(report.BlockedBy) != 1 || report.BlockedBy[0] != "请填写实体清单" {
		t.Fatal(report.BlockedBy)
	}
	if text := problemMessage(blocked(report)); text != report.BlockedBy[0] {
		t.Fatalf("nested transport error %q", text)
	}
}

func TestWithdrawalPreviewRespectsIndependentProofGroups(t *testing.T) {
	w := &withdrawal{
		publicationPlan: planFor("space", &evolution{}),
		blocked:         map[string]bool{"held": true},
		lost:            map[string]bool{"held": true, "readable": true},
		affected:        map[string]bool{"a": true, "b": true, "c": true},
		counts:          map[string]int32{"a": 1, "b": 1, "c": 1},
	}
	a, b := "held@v#p1", "readable@v#p2"
	joint := &entry{Evidence: []string{a, b}, Support: []*wiki.EvidenceGroup{{Required: []string{a, b}}}}
	if w.visibleEntry(joint) {
		t.Fatal("revealed a joint proof with a held document")
	}
	joint.Support = append(joint.Support, &wiki.EvidenceGroup{Required: []string{b}})
	if !w.visibleEntry(joint) {
		t.Fatal("hid the accessible independent group")
	}
	w.old["a"] = &domain.WikiPage{ID: uuid.New(), Title: "受限", SourceRefs: []string{a}}
	w.old["b"] = &domain.WikiPage{Title: "可能来自受限原件", SourceRefs: []string{a, b}}
	w.old["c"] = &domain.WikiPage{Title: "普通页", SourceRefs: []string{b}}
	out := &source.PreviewWithdrawalResponse{}
	w.visibleImpact(out, map[string]bool{w.old["a"].ID.String(): true})
	if out.Pages != 2 || out.Entries != 2 || len(out.AffectedTitles) != 1 || out.AffectedTitles[0] != "普通页" {
		t.Fatal(out)
	}
}
