package migration

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
)

func numberedField(name, kind string, n int32) codegen.ResourceField {
	f, _ := codegen.NewResourceField(name, kind)
	f.Number = n
	return f
}
func numberedResource(table string, fields ...codegen.ResourceField) *codegen.ResourceSpec {
	return &codegen.ResourceSpec{Table: table, ResourceType: "demo.example/" + table, SoftDelete: true, Fields: fields}
}

func TestNumberedEvolutionScopesAndRetiresTags(t *testing.T) {
	one := numberedField("hours", "int32", 5)
	two := numberedField("title", "string", 1)
	member := numberedResource("members", numberedField("code", "string", 5))
	first := Project("postgres", []*codegen.ResourceSpec{member, numberedResource("tasks", one, two)})
	changed := numberedField("estimated_hours", "int64", 5)
	resources := []*codegen.ResourceSpec{numberedResource("tasks", two, changed), member}
	next := Project(first.Driver, resources)
	plan, err := Evolve(first, &next, resources)
	if err != nil {
		t.Fatal(err)
	}
	before, err := plan.prefix(first.Driver)
	if err != nil || before != `ALTER TABLE "tasks" RENAME COLUMN "hours" TO "estimated_hours";
ALTER TABLE "tasks" ALTER COLUMN "estimated_hours" TYPE BIGINT;
` {
		t.Fatalf("unexpected rename/widen %q %v", before, err)
	}
	if plan.NeedsReview(first.Driver, []byte(before)) || !plan.NeedsReview(first.Driver, []byte(before+"DROP TABLE members;")) {
		t.Fatal("an explained rename cannot mask unexpected destructive SQL")
	}
	deleteOne := []*codegen.ResourceSpec{numberedResource("tasks", two), member}
	deleted := Project(next.Driver, deleteOne)
	plan, err = Evolve(next, &deleted, deleteOne)
	if err != nil || plan.Review == "" {
		t.Fatalf("unreviewed removal %v %v", plan, err)
	}
	repeated := Project(next.Driver, deleteOne)
	if _, err = Evolve(deleted, &repeated, deleteOne); err != nil {
		t.Fatal(err)
	}
	if _, err = Evolve(repeated, &next, resources); err == nil || !strings.Contains(err.Error(), "retired") {
		t.Fatalf("reused historical tag: %v", err)
	}
}

func TestEvolutionRejectsAmbiguityAndUnsafeTypes(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		allowed  bool
	}{
		{"int32", "int64", true}, {"uint32", "int64", true}, {"uint32", "uint64", true},
		{"int64", "int32", false}, {"uint64", "int64", false}, {"int32", "uint32", false},
		{"double", "float", false}, {"float", "double", false}, {"string", "timestamp", false},
	} {
		field := numberedField("size", tc.from, 2)
		prev := Project("mysql", []*codegen.ResourceSpec{numberedResource("events", field)})
		resources := []*codegen.ResourceSpec{numberedResource("events", numberedField("size", tc.to, 2))}
		next := Project(prev.Driver, resources)
		if _, err := Evolve(prev, &next, resources); (err == nil) != tc.allowed {
			t.Errorf("%s -> %s: %v", tc.from, tc.to, err)
		}
	}
	for _, which := range []string{"renumber", "unnumbered", "missing identity", "duplicate", "reserved", "reuse alias", "resource change", "copy cycle", "required"} {
		t.Run(which, func(t *testing.T) {
			prev := Project("postgres", []*codegen.ResourceSpec{numberedResource("tasks", numberedField("title", "string", 1))})
			r := numberedResource("tasks", numberedField("title", "string", 1), numberedField("copy", "string", 2))
			switch which {
			case "renumber":
				r.Fields[0].Number = 3
			case "unnumbered":
				r.Fields[1].Number = 0
			case "missing identity":
				r.ResourceType = ""
			case "duplicate":
				r.Fields[1].Number = 1
			case "reserved":
				r.Fields[1].Number = 19003
			case "reuse alias":
				r.Fields[1].Column.ColumnName = "title"
			case "resource change":
				r.ResourceType = "other.example/tasks"
			case "copy cycle":
				r.Fields[0].Backfill = &v2.FieldBackfill{Value: &v2.FieldBackfill_FromField{FromField: 2}}
				r.Fields[1].Backfill = &v2.FieldBackfill{Value: &v2.FieldBackfill_FromField{FromField: 1}}
			case "required":
				r.Fields[1].Required = true
			}
			resources := []*codegen.ResourceSpec{r}
			next := Project(prev.Driver, resources)
			if _, err := Evolve(prev, &next, resources); err == nil {
				t.Fatal("ambiguous or unsafe migration accepted")
			}
		})
	}
}

func TestBackfillIntroducedAfterColumn(t *testing.T) {
	f := numberedField("label", "string", 1)
	f.Column.ColumnName = "caption"
	first := Project("postgres", []*codegen.ResourceSpec{numberedResource("tasks", f)})
	f.Name = "description"
	f.Backfill = &v2.FieldBackfill{Value: &v2.FieldBackfill_Literal{Literal: "untitled"}}
	resources := []*codegen.ResourceSpec{numberedResource("tasks", f)}
	second := Project(first.Driver, resources)
	p, err := Evolve(first, &second, resources)
	if err != nil || len(p.Add) != 0 || len(p.Renames) != 0 || len(p.Backfill) != 1 || !strings.Contains(p.Backfill[0], `WHERE "caption" = ''`) {
		t.Fatalf("expected fill of empty values under existing alias: %v %v", p, err)
	}
	third := Project(first.Driver, resources)
	if p, err = Evolve(second, &third, resources); err != nil || p.HasSteps() {
		t.Fatalf("reapplied backfill: %v %v", p, err)
	}
}
