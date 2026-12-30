package biz

import (
	"context"
	"strings"

	ops "example.com/wiki/gen/operations"
	"example.com/wiki/gen/wikirules"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"

	"example.com/wiki/app/internal/realtime"
)

type LibraryItem struct {
	ID, Parent, Title, Kind, Author, Updated, Version, MimeType string
	IsMine                                                      bool
	etag, creator                                               string
	basis                                                       *caseBasis
}

type Presence struct{ Client, Author, Focus string }
type Mutation struct {
	ID, Space, Key string
	After          int64
	Payload        []byte
	Peer           Presence
	currentOnly    bool
	basis          *caseBasis
}
type Batch struct {
	Cursor  int64
	Updates [][]byte
	Peers   []Presence
}
type LibraryStore interface {
	realtime.Store
	documentDraft(context.Context, realtime.Key) (draft, error)
	completeDraft(context.Context, draft, *caseBasis) (string, error)
	Items(context.Context, string) ([]LibraryItem, error)
	SaveItem(context.Context, string, LibraryItem, bool, []byte) error
	Sync(context.Context, Mutation) (Batch, error)
	UpdateBlocks(context.Context, Mutation, string, bool) error
}

func (work *Workspace) Library(ctx context.Context, space string) ([]LibraryItem, error) {
	if err := work.check(ctx, space); err != nil {
		return nil, err
	}
	return work.visibleLibrary(ctx, space)
}
func (item *LibraryItem) identify(remove bool) error {
	if item.ID != "" || remove {
		item.Kind = ""
		return nil
	}
	if item.Kind != "folder" && item.Kind != "doc" {
		return invalid("类型无效")
	}
	item.ID = uuid.NewString()
	return nil
}

type documentGuard func(context.Context, string) error

// SaveItem is also used by trusted imports and by the case API, which has
// its own folder grant. User RPCs pass requireEditor into the transaction.
func (work *Workspace) SaveItem(ctx context.Context, space string, item LibraryItem, remove bool, initial []byte) (string, error) {
	return work.saveItem(ctx, space, item, remove, initial, nil)
}

func (work *Workspace) saveItem(ctx context.Context, space string, item LibraryItem, remove bool, initial []byte, guard documentGuard) (string, error) {
	if err := work.check(ctx, space); err != nil {
		return "", err
	}
	item.Title = strings.TrimSpace(item.Title)
	if !remove && (item.Title == "" || len(item.Title) > 512) {
		return "", invalid("请填写标题")
	}
	if err := item.identify(remove); err != nil {
		return "", err
	}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.checkEntryChange(ctx, space, item, guard); err != nil {
			return err
		}
		if remove {
			if err := work.removeOriginal(ctx, space, item.ID); err != nil {
				return err
			}
		}
		return work.store.SaveItem(ctx, space, item, remove, initial)
	})
	if err == nil && remove {
		work.live.Notify(ctx, realtime.Key{Space: space, ID: item.ID})
	}
	return item.ID, err
}
func (work *Workspace) removeOriginal(ctx context.Context, space, id string) error {
	n, err := ops.SpaceID(space).LiveSourceCount(ctx, work.store.Q(ctx), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	s, err := work.sources.GetSource(ctx, uuidFrom(id))
	if err != nil {
		return err
	}
	if !wikirules.IsOriginalSource(s.SourceType) {
		return Denied()
	}
	return work.withdraw(ctx, s)
}
func (work *Workspace) ApplyChanges(ctx context.Context, change Mutation) (Batch, error) {
	return work.applyChanges(ctx, change, nil)
}

func (work *Workspace) applyChanges(ctx context.Context, change Mutation, guard documentGuard) (Batch, error) {
	if err := work.check(ctx, change.Space); err != nil {
		return Batch{}, err
	}
	if change.Peer.Client == "" || change.After < 0 || len(change.Payload) > 8<<20 || len(change.Payload) > 0 && change.Key == "" {
		return Batch{}, invalid("无效的同步请求")
	}
	var batch Batch
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if guard != nil {
			if err := guard(ctx, change.Space); err != nil {
				return err
			}
		}
		var err error
		batch, err = work.store.Sync(ctx, change)
		return err
	})
	if err == nil && len(change.Payload) > 0 {
		work.live.Notify(ctx, realtime.Key{Space: change.Space, ID: change.ID})
	}
	return batch, err
}
func (work *Workspace) GraphEdges(ctx context.Context, space string) ([]Edge, error) {
	if err := work.check(ctx, space); err != nil {
		return nil, err
	}
	var edges []Edge
	err := readRows(work.store.Q(ctx).Edges(ctx, space)).each(func(record queries.EdgesRow) error {
		var edge Edge
		edge.From, edge.To, edge.Kind = record.FromKey, record.ToKey, record.Kind
		edges = append(edges, edge)
		return nil
	})
	return edges, err
}
