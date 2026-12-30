package biz

import (
	"context"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/go-kratos/kratos/v3/errors"
)

func (data *State) Items(ctx context.Context, space string) ([]LibraryItem, error) {
	return scanList(readRows(ops.SpaceID(space).ListLibraryItems(ctx, data.Q(ctx), User(ctx).principalID())), func(record queries.ListLibraryItemsRow) (LibraryItem, error) {
		var item LibraryItem
		item.ID = record.ID
		item.Parent = record.Parent
		item.Title = record.Title
		item.Kind = record.Kind
		item.Author = record.Author
		item.Updated = record.Updated
		item.Version = record.SyncCursor
		item.MimeType = record.MimeType
		item.IsMine = record.IsMine
		return item, nil
	}, false)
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
		if item.etag != "" && item.etag != known[item.ID].listing().Etag {
			return errors.Conflict("LIBRARY_CHANGED", "目录中的名称或位置已变化，请刷新后重新编辑")
		}
		if remove {
			return ops.SpaceID(space).DeleteLibraryItem(ctx, data.Q(ctx), item.ID)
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
		return data.Q(ctx).UpdateLibraryItem(ctx, queries.UpdateLibraryItemParams{
			Title:   item.Title,
			Parent:  item.Parent,
			ID:      item.ID,
			SpaceID: space,
		})
	}
	// Only trusted case intake and the starter handbook set creator. All
	// interactive writes, including file uploads, use the authenticated user.
	if item.creator == "" {
		user := User(ctx)
		item.creator, item.Author = user.principalID(), user.Name
	}
	err := data.Q(ctx).InsertLibraryItem(ctx, queries.InsertLibraryItemParams{
		ID:               item.ID,
		SpaceID:          space,
		Parent:           item.Parent,
		Title:            item.Title,
		Kind:             item.Kind,
		Author:           item.Author,
		CreatorPrincipal: item.creator,
	})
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
		exists, err := ops.SpaceID(change.Space).CanEditDocument(ctx, data.Q(ctx), change.ID)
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
	return readRows(ops.ItemID(id).ListDocumentUpdates(ctx, data.Q(ctx), batch.Cursor)).each(func(record queries.ListDocumentUpdatesRow) error {
		batch.Cursor = record.Seq
		batch.Updates = append(batch.Updates, record.Payload)
		return nil
	})
}
func (data *State) presence(ctx context.Context, change Mutation, batch *Batch) error {
	peer := change.Peer
	if err := data.Q(ctx).ExpirePresence(ctx, change.ID); err != nil {
		return err
	}
	if err := data.Q(ctx).UpsertPresence(ctx, queries.UpsertPresenceParams{
		ItemID: change.ID,
		Client: peer.Client,
		Author: peer.Author,
		Focus:  peer.Focus,
	}); err != nil {
		return err
	}
	peers, err := collect(readRows(data.Q(ctx).ListPresence(ctx, change.ID)), func(record queries.ListPresenceRow) (Presence, error) {
		return Presence(record), nil
	})
	batch.Peers = append(batch.Peers, peers...)
	return err
}
