package biz

import (
	"context"

	"github.com/go-kratos/kratos/v3/errors"

	gen "example.com/wiki/internal/biz"
)

func (data *State) Items(ctx context.Context, space string) ([]LibraryItem, error) {
	rows, err := data.Many(ctx, gen.QueryStmtItems, User(ctx).principalID(), space)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var items []LibraryItem
	for rows.Next() {
		var item LibraryItem
		if err := rows.Scan(&item.ID, &item.Parent, &item.Title, &item.Kind, &item.Author, &item.Updated, &item.Version, &item.MimeType, &item.IsMine); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (data *State) SaveItem(ctx context.Context, space string, item LibraryItem, remove bool, initial []byte) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		items, err := data.Items(ctx, space)
		if err != nil {
			return err
		}
		known := map[string]LibraryItem{}
		for _, entry := range items {
			known[entry.ID] = entry
			if remove && entry.Parent == item.ID {
				return errors.Conflict("NOT_EMPTY", "请先移出子项")
			}
		}
		if item.Kind == "" && known[item.ID].ID == "" {
			return errors.NotFound("MISSING", "文档不存在")
		}
		if item.etag != "" && item.etag != known[item.ID].directoryTag() {
			return errors.Conflict("LIBRARY_CHANGED", "目录中的名称或位置已变化，请刷新后重新编辑")
		}
		if remove {
			return data.Write(ctx, gen.QueryStmtSaveItem, item.ID, space)
		}
		return data.saveEntry(ctx, space, item, initial, known)
	})
}

// Following more links than entries means an existing parent cycle. It
// can predate this write and need not contain the item being moved.
func validParentChain(item LibraryItem, known map[string]LibraryItem) bool {
	remaining := len(known)
	for parent := item.Parent; parent != ""; parent = known[parent].Parent {
		if remaining == 0 || parent == item.ID || known[parent].Kind != "folder" {
			return false
		}
		remaining--
	}
	return true
}

func (data *State) saveEntry(ctx context.Context, space string, item LibraryItem, initial []byte, known map[string]LibraryItem) error {
	if !validParentChain(item, known) {
		return errors.BadRequest("BAD_FOLDER", "无效的目录")
	}
	if item.Kind == "" {
		// A directory operation must never freeze a collaborator's current draft.
		return data.Write(ctx, gen.QueryStmtSaveEntry, item.Title, item.Parent, item.ID, space)
	}
	// Only trusted case intake and the starter handbook set creator. All
	// interactive writes, including file uploads, use the authenticated user.
	if item.creator == "" {
		user := User(ctx)
		item.creator, item.Author = user.principalID(), user.Name
	}
	err := data.Write(ctx, gen.QueryStmtSaveEntry2, item.ID, space, item.Parent, item.Title, item.Kind, item.Author, item.creator)
	if err != nil || len(initial) == 0 {
		return err
	}
	if item.Kind != "doc" {
		return invalid("目录不能包含原稿增量")
	}
	return data.importDocument(ctx, Mutation{Space: space, ID: item.ID, Key: "initial", Payload: initial, basis: item.basis})
}
func (data *State) Sync(ctx context.Context, change Mutation) (Batch, error) {
	batch := Batch{Cursor: change.After}
	err := data.InTx(ctx, func(ctx context.Context) error {
		var exists bool
		err := data.One(ctx, gen.QueryStmtSync, change.ID, change.Space).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return errors.NotFound("MISSING", "文档不存在")
		}
		if len(change.Payload) > 0 {
			if err = data.writeMutation(ctx, change); err != nil {
				return err
			}
		}
		if err = data.syncUpdates(ctx, change, &batch); err != nil {
			return err
		}
		return data.presence(ctx, change, &batch)
	})
	return batch, err
}

// External clients need the current CRDT, not the unredacted edit history.
// A single V1 checkpoint retains Yjs item IDs, tombstones, relative anchors
// and the deletion set. An offline replica can merge it with its own edits.
func (data *State) syncUpdates(ctx context.Context, change Mutation, batch *Batch) error {
	if !change.currentOnly {
		return data.updates(ctx, change.ID, batch)
	}
	doc, seq, err := data.loadReplica(ctx, change.ID)
	if err != nil || seq == change.After {
		return err
	}
	update, err := doc.Checkpoint()
	if err != nil {
		return err
	}
	batch.Cursor = seq
	batch.Updates = [][]byte{update}
	return nil
}

func (data *State) updates(ctx context.Context, id string, batch *Batch) error {
	rows, err := data.Many(ctx, gen.QueryStmtUpdates, id, batch.Cursor)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var payload []byte
		if err = rows.Scan(&batch.Cursor, &payload); err != nil {
			return err
		}
		batch.Updates = append(batch.Updates, payload)
	}
	return rows.Err()
}
func (data *State) presence(ctx context.Context, change Mutation, batch *Batch) error {
	peer := change.Peer
	if err := data.Write(ctx, gen.QueryStmtPresence, change.ID); err != nil {
		return err
	}
	if err := data.Write(ctx, gen.QueryStmtPresence2, change.ID, peer.Client, peer.Author, peer.Focus); err != nil {
		return err
	}
	rows, err := data.Many(ctx, gen.QueryStmtPresence3, change.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var entry Presence
		if err = rows.Scan(&entry.Client, &entry.Author, &entry.Focus); err != nil {
			return err
		}
		batch.Peers = append(batch.Peers, entry)
	}
	return rows.Err()
}
