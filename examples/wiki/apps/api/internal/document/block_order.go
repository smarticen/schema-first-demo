package document

import (
	"container/list"
	"unicode/utf8"

	"github.com/reearth/ygo/crdt"
)

const (
	orderLog        = "order-v1"
	moveFlags       = "moved-v1"
	maxOrderEntries = 100000
)

// Bind the shared roots before decoding a standard Yjs update. The two
// optional layout roots stay empty until a client first moves a block.
func BindRoots(doc *crdt.Doc) {
	doc.GetArray("blocks")
	doc.GetArray("comments")
	doc.GetArray(orderLog)
	doc.GetMap(moveFlags)
}

// The durable list is a log of slots, never a second copy of the body.
// Replay includes deleted slots so deleting the destination of a previous
// move cannot silently reverse that move. Only live IDs are materialized.
type layout struct {
	seq     list.List
	slots   map[string]*list.Element
	moves   map[string]bool
	enabled *crdt.YMap
}

func (r *Replica) ordered(lines []Line) ([]Line, error) {
	log := r.doc.GetArray(orderLog)
	enabled := r.doc.GetMap(moveFlags)
	if log.Len() == 0 && len(enabled.Keys()) == 0 {
		return lines, nil
	}
	o := layout{slots: map[string]*list.Element{}, moves: map[string]bool{}, enabled: enabled}
	o.slots[""] = o.seq.PushBack("")
	if err := o.replay(log); err != nil {
		return nil, err
	}
	o.includeLegacy(lines)
	live := make(map[string]Line, len(lines))
	for _, line := range lines {
		live[line.ID] = line
	}
	out := make([]Line, 0, len(lines))
	for node := o.seq.Front().Next(); node != nil; node = node.Next() {
		if line, ok := live[node.Value.(string)]; ok {
			out = append(out, line)
		}
	}
	if len(out) != len(lines) {
		return nil, ErrUpdate
	}
	return out, nil
}

func (o *layout) replay(log *crdt.YArray) error {
	n := log.Len()
	if n > maxOrderEntries {
		return ErrSize
	}
	// Slice returns plain values only. A nested shared type is not a
	// command and must not be interpreted differently by a JS peer.
	rows := log.Slice(0, n)
	if len(rows) != n {
		return ErrUpdate
	}
	for _, raw := range rows {
		cmd, ok := orderCommand(raw)
		if !ok || o.slots[cmd[1]] == nil {
			return ErrUpdate
		}
		if err := o.apply(cmd); err != nil {
			return err
		}
	}
	for _, token := range o.enabled.Keys() {
		if !o.moves[token] {
			return ErrUpdate
		}
	}
	return nil
}

func orderCommand(raw any) ([]string, bool) {
	row, ok := raw.([]any)
	if !ok || len(row) < 3 || len(row) > 20002 {
		return nil, false
	}
	cmd := make([]string, len(row))
	for i, v := range row {
		s, ok := v.(string)
		if !ok || len(s) > 128 || !utf8.ValidString(s) || (s == "" && i != 1) {
			return nil, false
		}
		cmd[i] = s
	}
	return cmd, true
}

func (o *layout) apply(cmd []string) error {
	left := o.slots[cmd[1]]
	switch cmd[0] {
	case "add":
		// Multiple clients may independently register the same initial
		// array. An already known block is never moved by registration.
		for _, id := range cmd[2:] {
			if o.slots[id] == nil {
				o.slots[id] = o.seq.InsertAfter(id, left)
			}
			left = o.slots[id]
		}
		if len(o.slots) > maxOrderEntries+1 {
			return ErrSize
		}
		return nil
	case "move":
		if len(cmd) != 4 {
			return ErrUpdate
		}
		return o.move(left, cmd[2], cmd[3])
	default:
		return ErrUpdate
	}
}

func (o *layout) move(left *list.Element, id, token string) error {
	src := o.slots[id]
	if src == nil || src == left || o.moves[token] {
		return ErrUpdate
	}
	o.moves[token] = true
	// Undo leaves the slot available to other users' commands.
	active, present := o.enabled.Get(token)
	if !present {
		return nil
	}
	if active != true {
		return ErrUpdate
	}
	o.seq.MoveAfter(src, left)
	return nil
}

// Existing clients write ordinary blocks. A previously unknown run follows
// its physical predecessor, except for an appended suffix, which belongs at
// the end even if the last physical row was moved. This includes Agent appends.
func (o *layout) includeLegacy(lines []Line) {
	for i := 0; i < len(lines); {
		if o.slots[lines[i].ID] != nil {
			i++
			continue
		}
		start := i
		for i < len(lines) && o.slots[lines[i].ID] == nil {
			i++
		}
		left := o.slots[""]
		if i == len(lines) {
			left = o.seq.Back()
		} else if start > 0 {
			left = o.slots[lines[start-1].ID]
		}
		for _, line := range lines[start:i] {
			left = o.seq.InsertAfter(line.ID, left)
			o.slots[line.ID] = left
		}
	}
}

// A snapshot includes the layout, even when an older UI did not display it.
// Its missing witness therefore attests only to the physical array order.
func (r *Replica) MatchesOrder(lines []Line, seen []string) bool {
	if len(seen) != 0 {
		if len(seen) != len(lines) {
			return false
		}
		for i, line := range lines {
			if seen[i] != line.ID {
				return false
			}
		}
		return true
	}
	if r.doc.GetArray(orderLog).Len() == 0 {
		return true
	}
	for i, line := range lines {
		block, ok := r.blocks.Get(i).(*crdt.YMap)
		if !ok {
			return false
		}
		id, _ := block.Get("id")
		if id != line.ID {
			return false
		}
	}
	return true
}
