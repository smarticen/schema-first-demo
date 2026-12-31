package biz

import (
	"slices"
	"testing"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func TestJointLocalChecksAreRevisionSpecific(t *testing.T) {
	s := Snapshot{ID: "doc", Cursor: "new", Content: "当前原件\n\n声明正文"}
	d := declaration{Topic: "topic", Owner: "topic", Question: "switch", Value: "开", Primary: &meta.Point{Kind: "none"}}
	for _, tc := range []struct {
		ref  string
		want string
	}{
		{"p1", "doc@new#p1"},
		{"doc@new#p1", "doc@new#p1"},
		{"p3", ""},
		{"doc@new#p3", ""},
		{"doc@new#p2", ""},           // duplicate of the declaration itself
		{"doc@old#p3", "doc@old#p3"}, // audit this revision in the ledger
	} {
		d.Requires = []string{tc.ref}
		o, err := occurrenceAt(s, d, "p2", 0)
		if tc.want == "" {
			if err == nil {
				t.Fatalf("accepted invalid local anchor %q", tc.ref)
			}
		} else if err != nil || !slices.Equal(o.Joint, []string{"doc@new#p2", tc.want}) {
			t.Fatalf("citation %q became %v, err %v", tc.ref, o.Joint, err)
		}
	}
}

func anchorSubset(mask int) []string {
	anchors := []string{"a", "b", "c"}
	out := []string{"original"}
	for i, ref := range anchors {
		if mask&(1<<i) != 0 {
			out = append(out, ref)
		}
	}
	return out
}

func coversAllDependencies(got []string, options [][]string) bool {
	if !slices.Contains(got, "original") {
		return false
	}
	for _, need := range options {
		if !slices.ContainsFunc(need, func(ref string) bool { return slices.Contains(got, ref) }) {
			return false
		}
	}
	return true
}

func feasibleAnchorCover(choices [][]string, limit int) bool {
	for m := 0; m < 8; m++ {
		if x := anchorSubset(m); len(x) <= limit && coversAllDependencies(x, choices) {
			return true
		}
	}
	return false
}

// Independent exhaustive oracle over all three-obligation families with
// three available anchors. The chosen set need not be the lexicographic
// first, but it must be complete, use registered alternatives and fit.
func TestDependencyCoverMatchesFiniteEnumeration(t *testing.T) {
	for mask := 0; mask < 512; mask++ {
		choices := [][]string{anchorSubset(mask & 7)[1:], anchorSubset((mask >> 3) & 7)[1:], anchorSubset(mask >> 6)[1:]}
		for limit := 1; limit <= 4; limit++ {
			want := feasibleAnchorCover(choices, limit)
			got := coverDependencies([]string{"original"}, choices, limit)
			for i := 1; i < len(got); i++ {
				if coversAllDependencies(slices.Delete(slices.Clone(got), i, i+1), choices) {
					t.Fatalf("mask %d: unrelated or redundant evidence %v in %v", mask, got[i], got)
				}
			}
			if want != (got != nil) || len(got) > limit || want && !coversAllDependencies(got, choices) {
				t.Fatalf("mask %d, budget %d, options %v: got %v want feasible=%v", mask, limit, choices, got, want)
			}
		}
	}
}

func TestWitnessKeepsFieldAndOriginalChoice(t *testing.T) {
	slot := factSlot{"id", "plan", "春季"}
	group := func(which factSlot, options ...string) factRecord {
		return factRecord{Joint: []string{"claim"}, Needs: []factNeed{{which, options}}}
	}
	v := factView{budget: 2}
	old := group(slot, "a", "b")
	if got := v.group(old, group(slot, "c", "b")); !slices.Equal(got, []string{"claim", "b"}) {
		t.Fatal(got)
	}
	moved := slot
	moved.Subject = "other"
	for _, now := range []factRecord{group(slot, "new"), group(moved, "a"), {Joint: old.Joint}} {
		if got := v.group(old, now); got != nil {
			t.Fatalf("proof re-bound: %v", got)
		}
	}
	v.visible = func(refs []string) bool { return !slices.Contains(refs, "b") }
	if got := v.group(old, group(slot, "b", "c")); got != nil {
		t.Fatal("used invisible or new observation", got)
	}
}

func TestDependencyCoverNeverTrimsAJointAnchor(t *testing.T) {
	choices := [][]string{{"one", "both"}, {"both"}}
	for _, tc := range []struct{ group, want []string }{
		{[]string{"original"}, []string{"original", "both"}},
		{[]string{"original", "one"}, []string{"original", "one", "both"}},
	} {
		got := coverDependencies(tc.group, choices, 3)
		if !slices.Equal(got, tc.want) {
			t.Fatalf("group %v chosen %v want %v", tc.group, got, tc.want)
		}
	}
}
