package biz

import (
	"context"
	"database/sql"
	"strings"

	"github.com/google/uuid"

	"example.com/wiki/app/internal/realtime"

	gen "example.com/wiki/internal/biz"
)

type LibraryItem struct {
	ID, Parent, Title, Kind, Author, Updated, Version, MimeType string
	IsMine                                                      bool
	etag, creator                                               string
	basis                                                       *caseBasis
}

// The directory and the collaborative body have different lifetimes.
// A draft mutation changes Updated and a complete save changes Version.
// Neither can move or rename this entry. Use the exact metadata that a
// directory edit can replace, including stable identity across recreation.
func (item LibraryItem) directoryTag() string {
	return digest(string(definitionJSON([4]string{item.ID, item.Kind, item.Parent, item.Title})))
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
	var n int
	if err := work.store.One(ctx, gen.QueryLiveSourceCount, id, space).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	s, err := work.sources.GetSource(ctx, uuidFrom(id))
	if err != nil {
		return err
	}
	switch s.SourceType {
	case "library", "reference", "file":
		return work.withdraw(ctx, s)
	default:
		return Denied()
	}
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
	err := each(ctx, work.store, gen.QueryEdges, func(rows *sql.Rows) error {
		var edge Edge
		if err := rows.Scan(&edge.From, &edge.To, &edge.Kind); err != nil {
			return err
		}
		edges = append(edges, edge)
		return nil
	}, space)
	return edges, err
}
