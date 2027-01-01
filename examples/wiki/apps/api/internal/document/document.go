// Package document interprets the Yjs block schema shared with the browser.
// Comments and presence never become facts or searchable document text.
package document

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/reearth/ygo/crdt"
)

const MaxBytes = 8 << 20

var ErrUpdate = errors.New("协同文档格式或增量无效")
var ErrSize = errors.New("文档超过在线编辑容量上限")

type Replica struct {
	doc    *crdt.Doc
	blocks *crdt.YArray
}

func New() *Replica {
	doc := crdt.New(crdt.WithMaxPendingItems(10000))
	BindRoots(doc)
	return &Replica{doc, doc.GetArray("blocks")}
}

func (r *Replica) Apply(update []byte) error {
	if len(update) > MaxBytes {
		return ErrSize
	}
	if len(update) == 0 || crdt.ApplyUpdateV1(r.doc, update, nil) != nil {
		return ErrUpdate
	}
	return nil
}

func (r *Replica) Checkpoint() ([]byte, error) {
	p := r.doc.PendingStats()
	if p.Items != 0 || p.DeleteRanges != 0 {
		return nil, errors.New("增量缺少前序变更，请重新同步文档")
	}
	b := crdt.EncodeStateAsUpdateV1(r.doc, nil)
	if len(b) > MaxBytes {
		return nil, ErrSize
	}
	return b, nil
}

// Append produces an ordinary Yjs update, so an authorized import or case
// submission and human edits use the very same acknowledged mutation log.
func (r *Replica) Append(body string) []byte { return r.edit(body, false) }

// Replace clears only blocks known to this replica. Comments and unrelated
// concurrent inserts are not part of this Yjs deletion set.
func (r *Replica) Replace(body string) []byte { return r.edit(body, true) }
func (r *Replica) edit(body string, replace bool) []byte {
	count := r.blocks.Len()
	before := r.doc.StateVector()
	r.doc.Transact(func(txn *crdt.Transaction) {
		if replace && count > 0 {
			r.blocks.Delete(txn, 0, count)
		}
		for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
			n := crdt.NewMapPrelim()
			r.blocks.PushType(txn, n)
			n.Set(txn, "id", uuid.NewString())
			kind := "段落"
			if strings.HasPrefix(line, "# ") {
				kind = "标题"
				line = strings.TrimPrefix(line, "# ")
			}
			n.Set(txn, "type", kind)
			text := crdt.NewTextPrelim()
			n.Set(txn, "text", text)
			if line != "" {
				text.Insert(txn, 0, line, nil)
			}
		}
	})
	return crdt.EncodeStateAsUpdateV1(r.doc, before)
}

// Kind distinguishes a heading from a paragraph starting with "# ".
// Text is the corresponding Markdown, including a to-do's checked state.
type Line struct{ ID, Kind, Text string }

func (r *Replica) Lines() ([]Line, error) {
	count := r.blocks.Len()
	if count > 20000 {
		return nil, ErrSize
	}
	result := make([]Line, 0, count)
	seen := map[string]bool{}
	for i := range count {
		value := r.blocks.Get(i)
		node, ok := value.(*crdt.YMap)
		if !ok {
			return nil, ErrUpdate
		}
		line, err := render(node)
		if err != nil || seen[line.ID] {
			return nil, ErrUpdate
		}
		result = append(result, line)
		seen[line.ID] = true
	}
	return r.ordered(result)
}

func render(node *crdt.YMap) (Line, error) {
	key, _ := node.Get("id")
	id, _ := key.(string)
	typ, _ := node.Get("type")
	kind, _ := typ.(string)
	raw, _ := node.Get("text")
	text, ok := raw.(*crdt.YText)
	if !ok || id == "" || len(id) > 128 {
		return Line{}, ErrUpdate
	}
	value := text.ToString()
	switch kind {
	case "段落":
	case "标题":
		value = "# " + value
	case "列表":
		value = "- " + value
	case "代码":
		value = "```\n" + value + "\n```"
	case "待办":
		mark, err := taskMark(node)
		if err != nil {
			return Line{}, err
		}
		value = "- [" + mark + "] " + value
	default:
		prefix, ok := calloutPrefix(kind)
		if !ok {
			return Line{}, ErrUpdate
		}
		value = prefix + value
	}
	return Line{id, kind, value}, nil
}

// A newly converted task is unchecked until its first toggle. Reject
// non-boolean markers from other providers: the JS truthiness of "false"
// would otherwise show a checked task that the original called unchecked.
func taskMark(node *crdt.YMap) (string, error) {
	raw, present := node.Get("done")
	checked, ok := raw.(bool)
	if present && !ok {
		return "", ErrUpdate
	}
	if checked {
		return "x", nil
	}
	return " ", nil
}

func (r *Replica) Snapshot() []byte {
	return crdt.EncodeSnapshot(crdt.CaptureSnapshot(r.doc))
}

// Matches compares the canonical Yjs state, including deletion ranges.
// A state vector alone does not advance on a delete-only transaction.
func (r *Replica) Matches(snapshot []byte) bool {
	if len(snapshot) > MaxBytes {
		return false
	}
	observed, err := crdt.DecodeSnapshot(snapshot)
	return err == nil && crdt.EqualSnapshots(observed, crdt.CaptureSnapshot(r.doc))
}

func (r *Replica) Contains(update []byte) (bool, error) {
	return crdt.SnapshotContainsUpdateV1(crdt.CaptureSnapshot(r.doc), update)
}
