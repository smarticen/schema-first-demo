package document

import (
	"slices"
	"strings"
	"testing"

	"github.com/reearth/ygo/crdt"
)

func blockIDs(t *testing.T, r *Replica, want string) []string {
	t.Helper()
	lines, err := r.Lines()
	if err != nil {
		t.Fatal(err)
	}
	var text, ids []string
	for _, line := range lines {
		text = append(text, line.Text)
		ids = append(ids, line.ID)
	}
	if got := strings.Join(text, ""); got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
	return ids
}
func layoutUpdate(r *Replica, rows ...[]any) {
	log, flags := r.doc.GetArray(orderLog), r.doc.GetMap(moveFlags)
	r.doc.Transact(func(txn *crdt.Transaction) {
		for _, row := range rows {
			log.Push(txn, []any{row})
			if len(row) == 4 && row[0] == "move" {
				flags.Set(txn, row[3].(string), true)
			}
		}
	})
}

func TestBlockOrderWitnessAndDeletedSlots(t *testing.T) {
	r := New()
	r.Append("A\nB\nC\nD")
	ids := blockIDs(t, r, "ABCD")
	a, b, c, d := ids[0], ids[1], ids[2], ids[3]
	add := []any{"add", "", a, b, c, d}
	layoutUpdate(r, add, []any{"move", a, c, "first"}, add)
	ordered := blockIDs(t, r, "ACBD")
	lines, err := r.Lines()
	if err != nil {
		t.Fatal(err)
	}
	if r.MatchesOrder(lines, nil) || r.MatchesOrder(lines, ids) || !r.MatchesOrder(lines, ordered) || r.MatchesOrder(lines, ordered[:3]) {
		t.Fatal("accepted a hidden or partial order, or rejected what was shown")
	}
	r.doc.Transact(func(txn *crdt.Transaction) { r.blocks.Delete(txn, 0, 1) })
	if got := blockIDs(t, r, "CBD"); !slices.Equal(got, []string{c, b, d}) {
		t.Fatal("changed a live ID")
	}
	wire, err := r.Checkpoint()
	if err != nil {
		t.Fatal(err)
	}
	peer := New()
	if err = peer.Apply(wire); err != nil || !peer.Matches(r.Snapshot()) {
		t.Fatal("checkpoint changed", err)
	}
	blockIDs(t, peer, "CBD")
	flags := peer.doc.GetMap(moveFlags)
	peer.doc.Transact(func(txn *crdt.Transaction) { flags.Delete(txn, "first") })
	blockIDs(t, peer, "BCD")
	lines, err = peer.Lines()
	if err != nil || !peer.MatchesOrder(lines, nil) {
		t.Fatal("legacy UI saw the actual order", err)
	}
}

func TestBlockOrderLegacyAndAgent(t *testing.T) {
	r := New()
	r.Append("A\nB\nC\nD")
	ids := blockIDs(t, r, "ABCD")
	a, b, c, d := ids[0], ids[1], ids[2], ids[3]
	add := []any{"add", "", a, b, c, d}
	layoutUpdate(r, add, []any{"move", "", c, "m1"}, add, []any{"move", d, b, "m2"})
	blockIDs(t, r, "CADB")
	r.Append("E\nF")
	blockIDs(t, r, "CADBEF")
	r.Replace("G\nH")
	blockIDs(t, r, "GH")
}

func TestBlockOrderInvalidMetadata(t *testing.T) {
	for i, row := range [][]any{
		{"add", "", ""}, {"add", "unknown", "a"}, {"move", "", "a", "n"},
		{"forged", "", "a"}, {"add", "", true}, {"add", "", strings.Repeat("ab", 65)},
	} {
		r := New()
		r.Append("原件")
		layoutUpdate(r, row)
		if _, err := r.Lines(); err == nil {
			t.Fatalf("accepted malformed event %d", i)
		}
	}
	r := New()
	layoutUpdate(r, []any{"add", "", "a", "b"}, []any{"move", "b", "a", "n"}, []any{"move", "", "b", "n"})
	if _, err := r.Lines(); err == nil {
		t.Fatal("duplicate move token")
	}
	bad := New()
	flags := bad.doc.GetMap(moveFlags)
	bad.doc.Transact(func(txn *crdt.Transaction) { flags.Set(txn, "unknown", true) })
	if _, err := bad.Lines(); err == nil {
		t.Fatal("orphan move token")
	}
}
