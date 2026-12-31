package biz

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func inboundPreview(t *testing.T, e *evolution) (*inboundMerge, *meta.SchemaChange) {
	t.Helper()
	next := e.queued["product"]
	r := retirement{strategy: "merge", target: "other"}
	plan := e.inboundPlan(next, r)
	if plan == nil {
		t.Fatal("missing inbound merge")
	}
	staged := *e
	staged.queued = plan.types
	report := staged.preview(next, r)
	plan.report(e, report)
	return plan, report
}

func TestInboundMergeKeepsQuestionAndRequiresRangeReview(t *testing.T) {
	e := orderPlan(1)
	m, report := inboundPreview(t, e)
	if len(report.BlockedBy) > 0 || report.CoverageToken == "" || len(m.edits) != 3 {
		t.Fatalf("not reviewable %+v %+v", report, m.edits)
	}
	if propertyByKey(e.queued["guide"], "item").TargetType != "product" || len(e.queued["other"].Properties) != 0 {
		t.Fatal("mutated the prior target")
	}
	if !reflect.DeepEqual(m.types["other"].OrderedSets, e.queued["product"].OrderedSets) ||
		!reflect.DeepEqual(m.types["other"].Properties, e.queued["product"].Properties) {
		t.Fatal("lost dependencies")
	}
	e.queued = m.types
	delete(e.queued, "product")
	e.retired["product"] = retirement{"merge", "other"}
	if err := e.verifyCoverage(); err == nil || !strings.Contains(err.Error(), "待复核") {
		t.Fatalf("missing range review %v", err)
	}
	approveDraft(e)
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
	if err := e.verifyOwners(e.targetTopicTypes()); err != nil {
		t.Fatal(err)
	}
	if err := e.verifyOwners(e.topicTypes); err == nil {
		t.Fatal("owner remained behind")
	}
	c := e.queued["guide"]
	propertyByKey(c, "item").Multiple = false
	approveDraft(e)
	if e.verifyCoverage() == nil {
		t.Fatal("silently changed ownership field type")
	}
	propertyByKey(c, "item").Multiple = true
	propertyByKey(e.queued["other"], "choices").Multiple = false
	approveDraft(e)
	if e.verifyCoverage() == nil {
		t.Fatal("changed dynamic source after migration")
	}
}

func TestInboundMergeRequiresUniqueExitAndPreservedMeaning(t *testing.T) {
	for name, change := range map[string]func(*evolution){
		"wrong route":     func(e *evolution) { e.retired["product"] = retirement{"merge", "guide"} },
		"archive":         func(e *evolution) { e.retired["product"] = retirement{strategy: "archive"} },
		"silent":          func(e *evolution) { delete(e.retired, "product") },
		"inversion":       func(e *evolution) { e.queued["guide"].Questions[0].Meaning = "必须停用" },
		"changed axis":    func(e *evolution) { e.queued["guide"].Questions[0].AxisIds = nil },
		"changed primary": func(e *evolution) { e.queued["guide"].Questions[0].PrimaryField = "region" },
	} {
		t.Run(name, func(t *testing.T) {
			e := orderPlan(1)
			m, _ := inboundPreview(t, e)
			e.queued = m.types
			delete(e.queued, "product")
			e.retired["product"] = retirement{"merge", "other"}
			change(e)
			if e.validateTransition(e.queued, e.queued, true) == nil {
				t.Fatal("invalid transfer accepted")
			}
		})
	}
}

func TestInboundConflictsBlockBeforePreview(t *testing.T) {
	for name, change := range map[string]func(*evolution){
		"retired":   func(e *evolution) { e.ledger.retired = map[[3]string]bool{{"other", "property", "choices"}: true} },
		"old title": func(e *evolution) { e.ledger.properties = map[string]labelKeys{"other": {"choices": "old"}} },
		"same title": func(e *evolution) {
			e.queued["other"].Properties = []*property{{Key: "else", Label: "choices", ValueType: "text", ValuePolicy: "free"}}
		},
		"different semantics": func(e *evolution) {
			e.queued["other"].Properties = []*property{{Key: "choices", Label: "choices", ValueType: "text", ValuePolicy: "free"}}
		},
		"different order": func(e *evolution) { e.queued["other"].OrderedSets = orderFixture(2)["product"].OrderedSets },
		"different member": func(e *evolution) {
			e.queued["other"].OrderedSets = orderFixture(1)["product"].OrderedSets
			e.queued["other"].OrderedSets[0].Branches[0].Members[0].Label = "异义"
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := orderPlan(1)
			change(e)
			_, preview := inboundPreview(t, e)
			if len(preview.BlockedBy) == 0 || preview.CoverageToken != "" {
				t.Fatalf("allowed conflicting move %+v", preview)
			}
		})
	}
}

func TestInboundReceiptBindsPriorEdgesAndInputs(t *testing.T) {
	e := orderPlan(1)
	_, first := inboundPreview(t, e)
	_, second := inboundPreview(t, e)
	if first.CoverageToken == "" || first.CoverageToken != second.CoverageToken {
		t.Fatal("unstable preview")
	}
	e.inputs++
	_, stale := inboundPreview(t, e)
	if stale.CoverageToken == first.CoverageToken {
		t.Fatal("source changed")
	}
	e.inputs--
	same := orderFixture(1)["product"]
	e.queued["other"].Properties = same.Properties
	e.queued["other"].OrderedSets = same.OrderedSets
	m, owned := inboundPreview(t, e)
	if owned.CoverageToken == first.CoverageToken || owned.CoverageToken == "" ||
		len(m.edits) != 1 || m.edits[0].SlotKind != "relation" {
		t.Fatalf("lost original destination ownership %+v %+v", owned, m.edits)
	}
	current := m.types["guide"]
	current.Properties[0].Label = "保留同事的新名称"
	current.Title = "保留同事的新标题"
	if err := m.undo(m.edits[0]); err != nil {
		t.Fatal(err)
	}
	if current.Title != "保留同事的新标题" || current.Properties[0].Label != "保留同事的新名称" ||
		current.Properties[0].TargetType != "product" || !reflect.DeepEqual(m.types["other"].OrderedSets, same.OrderedSets) {
		t.Fatal("undo overwrote manual changes or independent sets")
	}
}

func TestInboundUndoProtectsPreparedEdits(t *testing.T) {
	m, _ := inboundPreview(t, orderPlan(1))
	pending := &inboundMerge{source: m.source, target: m.target, types: maps.Clone(m.types), changed: definitions{}}
	for _, row := range m.edits {
		if err := pending.undo(row); err != nil {
			t.Fatal(err)
		}
	}
	if len(pending.types["other"].OrderedSets) > 0 || len(pending.types["other"].Properties) > 0 ||
		propertyByKey(pending.types["guide"], "item").TargetType != "product" {
		t.Fatal("incomplete rollback")
	}
	if !slices.ContainsFunc(m.edits, func(x inboundEdit) bool { return x.SlotKind == "ordered_set" }) {
		t.Fatal("missing set")
	}
	for _, row := range m.edits {
		if row.SlotKind == "relation" {
			continue
		}
		pending = &inboundMerge{source: m.source, target: m.target, types: maps.Clone(m.types), changed: definitions{}}
		pending.edit("other").OrderedSets = orderFixture(2)["product"].OrderedSets
		pending.edit("other").Properties = []*property{{Key: "choices", Label: "new label"}}
		if pending.undo(row) == nil {
			t.Fatal("overwrote current edits", row.SlotKind)
		}
	}
}
