package connector

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"path"
	"strconv"
	"strings"

	"example.com/wiki/app/internal/ingest"
)

// Confluence REST v1 supports both Data Center and a Cloud site mounted
// at /wiki. Traverse the list separately from parsing individual files.
type kms struct {
	*client
	space, parent string
}
type confluenceEntry struct {
	ID, Title string
	Version   struct{ Number int }
	Ancestors []struct{ ID string }
	Body      struct{ View struct{ Value *string } }
	Links     struct{ Download string } `json:"_links"`
}
type confluenceBatch struct {
	Results            []confluenceEntry
	Start, Size, Limit int
	Links              struct{ Next string } `json:"_links"`
}

type traversal struct {
	known       map[string]string
	emit        Sink
	seen        map[string]bool
	limit       int
	blocked     map[string]bool
	attachments map[string][]string
}

func (t traversal) add(id string) error {
	if id == "" || t.seen[id] || len(t.seen) >= t.limit {
		return ErrIncomplete
	}
	t.seen[id] = true
	return nil
}

// Denial of a continuation does not establish that the entire root
// disappeared. Suspend only what the provider has not confirmed.
func (t traversal) inventoryError(err error) error {
	if !errors.Is(err, ErrLost) || len(t.seen) == 0 {
		return err
	}
	if t.emit.SuspendMissing != nil {
		if err = t.emit.SuspendMissing(t.seen); err != nil {
			return err
		}
	}
	return ErrIncomplete
}

func (c *client) traversal(known map[string]string, emit Sink) traversal {
	return traversal{known: known, emit: emit, limit: c.limit, seen: map[string]bool{}, blocked: map[string]bool{}}
}

func (t traversal) complete(err error) error {
	if err == nil && len(t.blocked) != 0 {
		return ErrIncomplete
	}
	return err
}

func (t traversal) suspend(parent string) error {
	if t.blocked[parent] {
		return nil
	}
	t.blocked[parent] = true
	if t.emit.Suspend != nil {
		return t.emit.Suspend(parent)
	}
	return nil
}

func (c *kms) Walk(ctx context.Context, known map[string]string, emit Sink) error {
	t := c.traversal(known, emit)
	return t.complete(c.walk(ctx, t))
}

func (c *kms) walk(ctx context.Context, t traversal) error {
	if c.space != "" {
		return t.inventoryError(c.pages(ctx, t, "?type=page&spaceKey="+url.QueryEscape(c.space), ""))
	}
	data, err := c.get(ctx, c.link("rest/api/content/"+c.parent+"?expand=version,ancestors,body.view"), false)
	if err != nil {
		return err
	}
	var root confluenceEntry
	if json.Unmarshal(data, &root) != nil || root.ID != c.parent {
		return ErrIncomplete
	}
	if err = c.page(ctx, t, root, ""); err != nil {
		return err
	}
	return c.descendants(ctx, t, c.parent)
}

func (c *kms) descendants(ctx context.Context, t traversal, id string) error {
	key := "page:" + id
	if t.blocked[key] {
		return nil
	}
	uri := "/" + id + "/child/page?type=page"
	err := c.pages(ctx, t, uri, key)
	return t.collectionResult(key, err)
}

// A denied collection only suspends its parent, never its siblings.
func (t traversal) collectionResult(key string, err error) error {
	if errors.Is(err, ErrLost) {
		return t.suspend(key)
	}
	return err
}

func (c *kms) pages(ctx context.Context, t traversal, uri, parent string) error {
	return c.list(ctx, t, uri+"&expand=version,ancestors,body.view", "page", parent, func(v confluenceEntry) error {
		for _, ancestor := range v.Ancestors {
			if t.blocked["page:"+ancestor.ID] {
				return t.suspend("page:" + v.ID)
			}
		}
		if err := c.page(ctx, t, v, v.container(parent)); err != nil {
			return err
		}
		if c.parent != "" {
			return c.descendants(ctx, t, v.ID)
		}
		return nil
	})
}

func (v confluenceEntry) container(parent string) string {
	if n := len(v.Ancestors); n > 0 && parent == "" {
		return "page:" + v.Ancestors[n-1].ID
	}
	return parent
}

func (c *kms) batch(ctx context.Context, uri string, start int) (confluenceBatch, error) {
	var page confluenceBatch
	u := c.link("rest/api/content" + uri + "&limit=50&start=" + strconv.Itoa(start))
	raw, err := c.get(ctx, u, false)
	if err != nil {
		return page, err
	}
	if json.Unmarshal(raw, &page) != nil || page.Results == nil || page.Start != start || len(page.Results) > c.limit {
		return page, ErrIncomplete
	}
	return page, nil
}

func (c *kms) list(ctx context.Context, t traversal, uri, kind, parent string, each func(confluenceEntry) error) error {
	for start := 0; start <= c.limit; {
		page, err := c.batch(ctx, uri, start)
		if err != nil {
			return err
		}
		if err = t.stage(page.Results, kind, parent); err != nil {
			return err
		}
		for _, v := range page.Results {
			if err = each(v); err != nil {
				return err
			}
		}
		if page.Links.Next == "" && (page.Limit < 1 || len(page.Results) < page.Limit) {
			return nil
		}
		if len(page.Results) == 0 {
			return ErrIncomplete
		}
		start += len(page.Results)
	}
	return ErrIncomplete
}

func (t traversal) stage(rows []confluenceEntry, kind, parent string) error {
	if t.emit.ObservePage == nil {
		return nil
	}
	items := make([]Item, 0, len(rows))
	for _, v := range rows {
		item, err := t.metadata(v, kind, v.container(parent))
		if err != nil {
			return err
		}
		if kind == "page" && v.Body.View.Value != nil {
			item.Body = []byte(*v.Body.View.Value)
		}
		items = append(items, item)
	}
	return t.emit.ObservePage(items)
}

func (t traversal) metadata(v confluenceEntry, kind, parent string) (Item, error) {
	item := Item{Key: kind + ":" + v.ID, Container: parent, Kind: kind, Title: v.Title, Filename: v.Title}
	if !objectKey.MatchString(v.ID) || v.Title == "" {
		return item, ErrIncomplete
	}
	if v.Version.Number > 0 {
		item.Revision = revision(strconv.Itoa(v.Version.Number), parent, v.Title)
		item.Ordinal = int64(v.Version.Number)
		item.Unchanged = t.known[item.Key] == item.Revision
	}
	return item, nil
}

func (c *kms) remoteItem(t traversal, v confluenceEntry, kind, parent string) (Item, error) {
	item, err := t.metadata(v, kind, parent)
	if err != nil {
		return item, err
	}
	return item, t.add(item.Key)
}

func (c *kms) page(ctx context.Context, t traversal, v confluenceEntry, parent string) error {
	item, err := c.remoteItem(t, v, "page", parent)
	if err != nil {
		return err
	}
	item.Origin = c.link("pages/viewpage.action?pageId=" + v.ID)
	item.Filename = v.ID + ".html"
	if v.Body.View.Value != nil {
		item.Body = []byte(*v.Body.View.Value)
	} else if !item.Unchanged {
		item.Issue = ErrIncomplete
	}
	if err = c.deliver(ctx, item, t.known, t.emit); err != nil {
		return err
	}
	err = c.list(ctx, t, "/"+v.ID+"/child/attachment?expand=version", "attachment", item.Key, func(a confluenceEntry) error {
		return c.attachment(ctx, t, a, item.Key)
	})
	return t.collectionResult(item.Key, err)
}

func (c *kms) attachment(ctx context.Context, t traversal, a confluenceEntry, parent string) error {
	item, err := c.remoteItem(t, a, "attachment", parent)
	if err != nil {
		return err
	}
	if item.Unchanged {
		return t.emit.Accept(item)
	}
	if err = t.emit.discover(item); err != nil {
		return err
	}
	if !ingest.Supported(item.Filename) {
		item.Issue = parseError(errors.New("附件格式暂不支持"))
		return t.emit.Accept(item)
	}
	if a.Links.Download == "" {
		return ErrIncomplete
	}
	item.Origin = a.Links.Download
	if !strings.Contains(item.Origin, "://") && !strings.HasPrefix(path.Clean(item.Origin), strings.TrimRight(c.base.Path, "/")+"/") {
		item.Origin = c.link(item.Origin)
	}
	u, err := c.resolve(c.base.String(), item.Origin, false)
	if err != nil {
		return err
	}
	item.Origin = u.String()
	item.Body, item.Issue = c.get(ctx, item.Origin, true)
	return c.deliver(ctx, item, t.known, t.emit)
}
