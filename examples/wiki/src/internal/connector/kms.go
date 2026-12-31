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
	root.Ancestors = nil
	return c.page(ctx, t, root, t.metadata(root, "page", ""))
}

// A denied collection only suspends its parent, never its siblings.
func (t traversal) collectionResult(key string, err error) error {
	if errors.Is(err, ErrLost) {
		return t.suspend(key)
	}
	return err
}

func (c *kms) pages(ctx context.Context, t traversal, uri, parent string) error {
	return c.list(ctx, t, uri+"&expand=version,ancestors,body.view", "page", parent)
}

func (c *kms) list(ctx context.Context, t traversal, uri, kind, parent string) error {
	route := c.link("rest/api/content" + uri + "&limit=50&start=")
	return paginate(ctx, func(start int) ([]confluenceEntry, int, bool, error) {
		// Checkpoint a complete page even when t.add reaches the limit partway through it.
		if start > c.limit {
			return nil, 0, false, ErrIncomplete
		}
		raw, err := c.get(ctx, route+strconv.Itoa(start), false)
		if err != nil {
			return nil, 0, false, err
		}
		var page confluenceBatch
		if json.Unmarshal(raw, &page) != nil || page.Start != start || len(page.Results) > c.limit {
			return nil, 0, false, ErrIncomplete
		}
		count := len(page.Results)
		more := page.Links.Next != "" || page.Limit > 0 && count >= page.Limit
		return page.Results, start + count, more, nil
	}, func(rows []confluenceEntry) error {
		describe := func(v confluenceEntry) Item { return t.metadata(v, kind, parent) }
		return visitPage(ctx, t, rows, describe, func(v confluenceEntry, item Item) error {
			if kind == "attachment" {
				return c.attachment(ctx, t, v, item)
			}
			for _, ancestor := range v.Ancestors {
				if t.blocked["page:"+ancestor.ID] {
					return t.suspend(item.Key)
				}
			}
			return c.page(ctx, t, v, item)
		})
	})
}

func (t traversal) metadata(v confluenceEntry, kind, parent string) Item {
	if !objectKey.MatchString(v.ID) || v.Title == "" {
		return Item{}
	}
	if n := len(v.Ancestors); n > 0 && parent == "" && kind == "page" {
		parent = "page:" + v.Ancestors[n-1].ID
	}
	item := Item{Key: kind + ":" + v.ID, Container: parent, Kind: kind, Title: v.Title, Filename: v.Title}
	if version := v.Version.Number; version > 0 {
		item.Revision = revision(strconv.Itoa(version), parent, v.Title)
		item.Ordinal = int64(version)
		item.Unchanged = t.known[item.Key] == item.Revision
	}
	if kind == "page" && v.Body.View.Value != nil {
		item.Body = []byte(*v.Body.View.Value)
	}
	return item
}

func (c *kms) page(ctx context.Context, t traversal, v confluenceEntry, item Item) error {
	if err := t.add(item.Key); err != nil {
		return err
	}
	item.Origin = c.link("pages/viewpage.action?pageId=" + v.ID)
	item.Filename = v.ID + ".html"
	if v.Body.View.Value == nil && !item.Unchanged {
		item.Issue = ErrIncomplete
	}
	if err := c.deliver(ctx, item, t.known, t.emit); err != nil {
		return err
	}
	uri := "/" + v.ID + "/child/"
	err := c.list(ctx, t, uri+"attachment?expand=version", "attachment", item.Key)
	if err = t.collectionResult(item.Key, err); err != nil || c.parent == "" || t.blocked[item.Key] {
		return err
	}
	return t.collectionResult(item.Key, c.pages(ctx, t, uri+"page?type=page", item.Key))
}

func (c *kms) attachment(ctx context.Context, t traversal, a confluenceEntry, item Item) error {
	if err := t.add(item.Key); err != nil {
		return err
	}
	if item.Unchanged {
		return t.emit.Accept(item)
	}
	if err := t.emit.discover(item); err != nil {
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
