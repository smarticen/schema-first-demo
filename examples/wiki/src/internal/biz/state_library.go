package biz

import (
	"context"

	"github.com/go-kratos/kratos/v3/errors"

	gen "example.com/wiki/internal/biz"
)

func (data *State) Items(ctx context.Context, space string) ([]LibraryItem, error) {
	rows, err := data.Many(ctx, gen.QueryStmtItems, space)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var items []LibraryItem
	for rows.Next() {
		var item LibraryItem
		if err := rows.Scan(&item.ID, &item.Parent, &item.Title, &item.Kind, &item.Author, &item.Updated); err != nil {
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
		if remove {
			return data.Write(ctx, gen.QueryStmtSaveItem, item.ID, space)
		}
		return data.saveEntry(ctx, space, item, initial, known)
	})
}
func (data *State) saveEntry(ctx context.Context, space string, item LibraryItem, initial []byte, known map[string]LibraryItem) error {
	for parent := item.Parent; parent != ""; parent = known[parent].Parent {
		if parent == item.ID || known[parent].Kind != "folder" {
			return errors.BadRequest("BAD_FOLDER", "无效的目录")
		}
	}
	if item.Kind == "" {
		return data.Write(ctx, gen.QueryStmtSaveEntry, item.Title, item.Parent, item.ID, space)
	}
	err := data.Write(ctx, gen.QueryStmtSaveEntry2, item.ID, space, item.Parent, item.Title, item.Kind, item.Author)
	if err != nil || len(initial) == 0 {
		return err
	}
	return data.Write(ctx, gen.QueryStmtSaveEntry3, item.ID, "initial", initial)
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
			if err = data.Write(ctx, gen.QueryStmtSync2, change.ID, change.Key, change.Payload); err != nil {
				return err
			}
			if err = data.Write(ctx, gen.QueryStmtSync3, change.ID); err != nil {
				return err
			}
		}
		if err = data.updates(ctx, change.ID, &batch); err != nil {
			return err
		}
		return data.presence(ctx, change, &batch)
	})
	return batch, err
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
