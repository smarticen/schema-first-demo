package document

import (
	"testing"

	"github.com/reearth/ygo/crdt"
)

func TestAppendInterop(t *testing.T) {
	a, b := New(), New()
	for _, message := range []string{"初稿", "补充"} {
		delta := a.Append(message)
		if err := crdt.ApplyUpdateV1(b.doc, delta, nil); err != nil {
			t.Fatalf("decode %x %v", delta, err)
		}
		lines, err := b.Lines()
		if err != nil || len(lines) == 0 || lines[len(lines)-1].Text != message {
			t.Fatalf("lines %v error %v JSON %v payload %x", lines, err, b.blocks.ToSlice(), delta)
		}
		if _, err = b.Checkpoint(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDocumentDeleteIsNotAnObservedRevision(t *testing.T) {
	r := New()
	r.Append("未经核实")
	before := r.Snapshot()
	clock := r.doc.StateVector()
	if !r.Matches(before) {
		t.Fatal("could not identify the observed document")
	}
	r.doc.Transact(func(txn *crdt.Transaction) {
		r.blocks.Delete(txn, 0, 1)
	})
	if r.Matches(before) || !r.Matches(r.Snapshot()) || r.Matches([]byte{1}) {
		t.Fatal("forgot a delete or accepted an invalid snapshot")
	}
	for id, tick := range clock {
		if r.doc.StateVector()[id] != tick {
			t.Fatal("this test must exercise a delete-only update")
		}
	}
}

func TestDocumentTaskMarkerIsBoolean(t *testing.T) {
	r := New()
	r.Append("核对水位")
	block := r.blocks.Get(0).(*crdt.YMap)
	r.doc.Transact(func(txn *crdt.Transaction) {
		block.Set(txn, "type", "待办")
	})
	check := func(expected string) {
		t.Helper()
		lines, err := r.Lines()
		if err != nil || len(lines) != 1 || lines[0].Text != expected {
			t.Fatal(lines, err)
		}
	}
	check("- [ ] 核对水位")
	toggle := func(value any) {
		r.doc.Transact(func(txn *crdt.Transaction) {
			block.Set(txn, "done", value)
		})
	}
	toggle(true)
	check("- [x] 核对水位")
	toggle(false)
	check("- [ ] 核对水位")
	toggle("false")
	if _, err := r.Lines(); err != ErrUpdate {
		t.Fatal("ambiguous checkbox accepted", err)
	}
}

func TestCalloutSnapshot(t *testing.T) {
	for kind, want := range map[string]string{"提示": "> 核对原件", "警告": "> **警告** 核对原件", "未知类型": ""} {
		t.Run(kind, func(t *testing.T) {
			r := New()
			r.Append("核对原件")
			node := r.blocks.Get(0).(*crdt.YMap)
			r.doc.Transact(func(tx *crdt.Transaction) { node.Set(tx, "type", kind) })
			raw, err := r.Checkpoint()
			if err != nil {
				t.Fatal(err)
			}
			peer := New()
			if err = peer.Apply(raw); err != nil {
				t.Fatal(err)
			}
			lines, err := peer.Lines()
			if want == "" {
				if err != ErrUpdate {
					t.Fatalf("unknown type accepted: %v, %v", lines, err)
				}
				return
			}
			if err != nil || len(lines) != 1 || lines[0].Kind != kind || lines[0].Text != want {
				t.Fatalf("got %v, %v, want %q", lines, err, want)
			}
		})
	}
}
