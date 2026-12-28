package biz

import (
	"context"
	"strings"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

type LibraryItem struct{ ID, Parent, Title, Kind, Author, Updated string }
type Presence struct{ Client, Author, Focus string }
type Mutation struct {
	ID, Space, Key string
	After          int64
	Payload        []byte
	Peer           Presence
}
type Batch struct {
	Cursor  int64
	Updates [][]byte
	Peers   []Presence
}
type LibraryStore interface {
	Items(context.Context, string) ([]LibraryItem, error)
	SaveItem(context.Context, string, LibraryItem, bool, []byte) error
	Sync(context.Context, Mutation) (Batch, error)
}

func (work *Workspace) Library(ctx context.Context, space string) ([]LibraryItem, error) {
	if err := work.check(ctx, space); err != nil {
		return nil, err
	}
	return work.store.Items(ctx, space)
}
func (work *Workspace) SaveItem(ctx context.Context, space string, item LibraryItem, remove bool, initial []byte) (string, error) {
	if err := work.check(ctx, space); err != nil {
		return "", err
	}
	item.Title = strings.TrimSpace(item.Title)
	if !remove && (item.Title == "" || len(item.Title) > 512) {
		return "", invalid("请填写标题")
	}
	if item.ID == "" && !remove {
		item.ID = uuid.NewString()
		if item.Kind != "folder" && item.Kind != "doc" {
			return "", invalid("类型无效")
		}
	} else {
		item.Kind = ""
	}
	return item.ID, work.store.SaveItem(ctx, space, item, remove, initial)
}
func (work *Workspace) ApplyChanges(ctx context.Context, change Mutation) (Batch, error) {
	if err := work.check(ctx, change.Space); err != nil {
		return Batch{}, err
	}
	if change.Peer.Client == "" || change.After < 0 || len(change.Payload) > 8<<20 || len(change.Payload) > 0 && change.Key == "" {
		return Batch{}, invalid("无效的同步请求")
	}
	return work.store.Sync(ctx, change)
}
func (work *Workspace) GraphEdges(ctx context.Context, space string) ([]Edge, error) {
	if err := work.check(ctx, space); err != nil {
		return nil, err
	}
	pages, err := work.pages.ListWikiPages(ctx, gen.ListScope("space_id", space), gen.ListLimit(100000))
	if err != nil {
		return nil, err
	}
	var edges []Edge
	seen := map[Edge]bool{}
	for _, page := range pages {
		for _, link := range reference.FindAllStringSubmatch(page.MarkdownBody, -1) {
			target, _, _ := strings.Cut(link[1]+link[2], "#")
			edge := Edge{page.PageKey, target}
			if target != "" && !strings.HasPrefix(target, "/") && !strings.Contains(target, "://") && !seen[edge] {
				seen[edge] = true
				edges = append(edges, edge)
			}
		}
	}
	return edges, nil
}
