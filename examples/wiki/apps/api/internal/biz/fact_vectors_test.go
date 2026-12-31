package biz

import (
	"os"
	"slices"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// Check each combination of snapshots, pending changes, visible anchors
// and citation budget against the expected answer and its complete evidence.
func TestFactDecisionMatrix(t *testing.T) {
	const file = "testdata/fact-vectors.txt"
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(rows) != 8*8*4 {
		t.Fatalf("missing vectors, got %d rows", len(rows))
	}
	catalog, err := newFactCatalog(definitions{
		"product": {Id: "product", Questions: []*meta.QuestionDef{
			{Id: "switch", Label: "开关", PrimaryKind: "none"},
		}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	catalog.topics["item"] = servingTopic{schema: "product", key: "product/item", title: "设备"}
	k := factKey{Topic: "item", Question: "switch", Owner: "item", Primary: &meta.Point{Kind: "none"}}
	records := []factRecord{
		{Key: k, Occurrence: "1", Value: "on", Joint: []string{"a", "b"}},
		{Key: k, Occurrence: "2", Value: "on", Joint: []string{"b"}},
		{Key: k, Occurrence: "3", Value: "off", Joint: []string{"c"}},
	}
	// Only b is visible. The reader can see the entire on witness but
	// cannot see c, the sole counterexample. A hidden rival still counts.
	world := &factWorld{catalog: catalog, inv: &inventory{prior: vectorSnapshot(k, records, 2, false)}, now: vectorSnapshot(k, records, 6, false)}
	view := factView{budget: 2, visible: func(group []string) bool { return slices.Equal(group, []string{"b"}) }}
	d := world.decide(k, view)
	if d.Status != "conflict" || d.Value != "" || len(d.Evidence) != 0 || len(d.Alternatives) != 1 || d.Alternatives[0].Value != "on" || !slices.Equal(d.Alternatives[0].Evidence, []string{"b"}) {
		t.Fatalf("hidden counterexample lost or exposed: %+v", d)
	}
	// A delivered decision must not expose mutable snapshot data.
	page := &candidate{page: &domain.WikiPage{TopicId: k.Topic}, entries: []*entry{{Evidence: []string{"b"}}}}
	world.pageFacts(page)
	facts := page.entries[0].Facts
	if len(facts) != 1 || len(facts[0].Alternatives) != 2 {
		t.Fatalf("missing page conflict: %+v", facts)
	}
	facts[0].Key.Primary.Kind = "changed"
	facts[0].Alternatives[0].Evidence[0] = "changed"
	if k.Primary.Kind != "none" || records[1].Joint[0] != "b" {
		t.Fatal("page mutation changed the underlying evidence")
	}
	world.inv.prior.Pending[k.Owner] = "on hold"
	if d := world.decide(k, view); d.Status != "pending" || len(d.Alternatives) != 0 {
		t.Fatalf("pending evidence must take precedence over conflict: %+v", d)
	}
	for i, row := range rows {
		testVectorRow(t, catalog, k, records, i, row)
	}
}

func testVectorRow(t *testing.T, c *factCatalog, k factKey, records []factRecord, i int, row string) {
	t.Helper()
	past, now, holds := i/32, i/4%8, i%4
	if len(row) != 28 || row[:4] != string([]byte{'0' + byte(past), '0' + byte(now), '0' + byte(holds), ' '}) {
		t.Fatalf("invalid row %d: %q", i, row)
	}
	w := &factWorld{catalog: c, inv: &inventory{prior: vectorSnapshot(k, records, past, holds&1 != 0)}, now: vectorSnapshot(k, records, now, holds&2 != 0)}
	for col := range 24 {
		got, want := w.decide(k, vectorView(col)), row[4+col]
		if want == '-' {
			if got.Status == "certain" || got.Status == "incomplete" || got.Value != "" || len(got.Evidence) > 0 {
				t.Fatalf("row %d col %d: unexpected answer %+v", i, col, got)
			}
			continue
		}
		if want < 'A' || want > 'C' {
			t.Fatalf("unknown expected decision %q", want)
		}
		r := records[want-'A']
		if got.Status != "certain" || got.Value != r.Value || !slices.Equal(got.Evidence, r.Joint) {
			t.Fatalf("row %d col %d: expected %q with %v, got %+v", i, col, r.Value, r.Joint, got)
		}
	}
}

func vectorSnapshot(k factKey, records []factRecord, mask int, pending bool) *evidenceSnapshot {
	s := newEvidence()
	if pending {
		s.Pending[k.Topic] = "on hold"
	}
	for n, r := range records {
		if mask&(1<<n) != 0 {
			s.Rows[k.identity()] = append(s.Rows[k.identity()], r)
		}
	}
	return s
}

func vectorView(col int) factView {
	display := col / 3
	return factView{budget: col % 3, visible: func(group []string) bool {
		for _, a := range group {
			if display&(1<<(a[0]-'a')) == 0 {
				return false
			}
		}
		return true
	}}
}
