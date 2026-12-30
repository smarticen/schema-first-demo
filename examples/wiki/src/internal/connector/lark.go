package connector

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type lark struct {
	*client
	space, node string
}
type larkNode struct {
	ID       string `json:"node_token"`
	Parent   string `json:"parent_node_token"`
	Space    string `json:"space_id"`
	Object   string `json:"obj_token"`
	Type     string `json:"obj_type"`
	Edited   string `json:"obj_edit_time"`
	Children bool   `json:"has_child"`
	Title    string
}
type larkPage[T any] struct {
	Items []T
	More  bool   `json:"has_more"`
	Next  string `json:"page_token"`
}

func (c *lark) data(ctx context.Context, route string, v any) error {
	body, err := c.get(ctx, c.link("open-apis/"+route), false)
	if err != nil {
		return err
	}
	var res struct {
		Code *int
		Data json.RawMessage
	}
	if json.Unmarshal(body, &res) != nil || res.Code == nil {
		return ErrIncomplete
	}
	switch *res.Code {
	case 0:
		if string(res.Data) == "null" || json.Unmarshal(res.Data, v) != nil {
			return ErrIncomplete
		}
		return nil
	case 1770032, 1770033: // Wiki node absent / inaccessible
		return ErrLost
	}
	return ErrIncomplete
}

// Commit each page as it arrives. A failure retrieving the next page
// cannot erase changes already discovered on the first one.
func larkEachPage[T any](ctx context.Context, c *lark, uri string, limit int, accept func([]T) error) error {
	seen := map[string]bool{}
	for token := ""; !seen[token]; {
		seen[token] = true
		var page larkPage[T]
		if err := c.data(ctx, uri+"&page_token="+url.QueryEscape(token), &page); err != nil {
			if token != "" && !errors.Is(err, ErrLost) {
				return ErrIncomplete
			}
			return err
		}
		if page.Items == nil || len(page.Items) > limit {
			return ErrIncomplete
		}
		limit -= len(page.Items)
		if err := accept(page.Items); err != nil {
			return err
		}
		if !page.More {
			return nil
		}
		if page.Next == "" || len(page.Items) == 0 {
			return ErrIncomplete
		}
		token = page.Next
	}
	return ErrIncomplete
}

func larkPages[T any](ctx context.Context, c *lark, uri string, limit int) ([]T, error) {
	var result []T
	err := larkEachPage(ctx, c, uri, limit, func(items []T) error { result = append(result, items...); return nil })
	return result, err
}

func (c *lark) Walk(ctx context.Context, known map[string]string, emit Sink) error {
	t := traversal{known: known, emit: emit, seen: map[string]bool{}, limit: c.limit, attachments: larkAttachments(known)}
	if c.node != "" {
		var root struct{ Node larkNode }
		if err := c.data(ctx, "wiki/v2/spaces/get_node?token="+c.node, &root); err != nil {
			return err
		}
		if root.Node.Space != c.space || root.Node.ID != c.node {
			return ErrIncomplete
		}
		if err := c.visit(ctx, t, root.Node); err != nil || !root.Node.Children {
			return err
		}
	}
	return c.descendants(ctx, t)
}
func (c *lark) descendants(ctx context.Context, t traversal) error {
	queue := []string{c.node}
	blocked := false
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		children, err := c.visitChildren(ctx, t, parent)
		if parent != "" && errors.Is(err, ErrLost) {
			// A later page can fail after queueing a few children. Do
			// not follow them through the now-unconfirmed branch.
			blocked = true
			if t.emit.Suspend != nil {
				if err = t.emit.Suspend(parent); err != nil {
					return err
				}
			}
			continue
		}
		if err != nil && parent != "" {
			return ErrIncomplete
		}
		if err != nil {
			return t.inventoryError(err)
		}
		queue = append(queue, children...)
	}
	if blocked {
		return ErrIncomplete
	}
	return nil
}

func (c *lark) visitChildren(ctx context.Context, t traversal, parent string) ([]string, error) {
	var children []string
	err := larkEachPage(ctx, c, "wiki/v2/spaces/"+c.space+"/nodes?page_size=50&parent_node_token="+parent, c.limit, func(nodes []larkNode) error {
		if err := c.stage(t, parent, nodes); err != nil {
			return err
		}
		for _, n := range nodes {
			if err := c.visit(ctx, t, n); err != nil {
				return err
			}
			if n.Children {
				children = append(children, n.ID)
			}
		}
		return nil
	})
	return children, err
}

func (c *lark) valid(n larkNode) bool {
	return objectKey.MatchString(n.ID) && objectKey.MatchString(n.Object) && (n.Space == "" || n.Space == c.space)
}

func (c *lark) stage(t traversal, parent string, nodes []larkNode) error {
	var items []Item
	for i, n := range nodes {
		if !c.valid(n) || n.Parent != "" && n.Parent != parent {
			return ErrIncomplete
		}
		nodes[i].Parent = parent
		if t.emit.ObservePage != nil {
			items = append(items, c.metadata(t, nodes[i]))
		}
	}
	if t.emit.ObservePage != nil {
		return t.emit.ObservePage(items)
	}
	return nil
}

func (c *lark) visit(ctx context.Context, t traversal, n larkNode) error {
	if !c.valid(n) {
		return ErrIncomplete
	}
	if err := t.add(n.ID); err != nil {
		return err
	}
	return c.deliverNode(ctx, t, n)
}
func (c *lark) metadata(t traversal, n larkNode) Item {
	item := Item{Key: n.ID, Title: n.Title, Kind: n.Type, Container: n.Parent, Origin: strings.TrimRight(c.provider.Web, "/") + "/wiki/" + n.ID, Filename: n.ID + ".md"}
	if item.Title == "" {
		item.Title = n.ID
	}
	if n.Edited != "" {
		item.Revision = revision(item.Origin, n.Title, n.Parent, n.Edited, n.Object, n.Type)
		item.Ordinal, _ = strconv.ParseInt(n.Edited, 10, 64)
		item.Unchanged = t.known[n.ID] == item.Revision
	}
	return item
}

func (c *lark) deliverNode(ctx context.Context, t traversal, n larkNode) error {
	item := c.metadata(t, n)
	var files []larkFile
	if !item.Unchanged {
		if err := t.emit.discover(item); err != nil {
			return err
		}
		files, item.Issue = c.document(ctx, n, &item)
	}
	if err := c.deliver(ctx, item, t.known, t.emit); err != nil {
		return err
	}
	prefix := "attachment:" + n.ID + ":"
	if item.Unchanged || item.Issue != nil && !errors.Is(item.Issue, ErrLost) {
		return keepChildren(t, n.ID)
	}
	if err := t.stageFiles(files, prefix, item.Key); err != nil {
		return err
	}
	for _, file := range files {
		if err := c.file(ctx, t, file, item, prefix); err != nil {
			return err
		}
	}
	return nil
}

func larkAttachments(known map[string]string) map[string][]string {
	index := map[string][]string{}
	for id := range known {
		if name, ok := strings.CutPrefix(id, "attachment:"); ok {
			if parent, _, ok := strings.Cut(name, ":"); ok {
				index[parent] = append(index[parent], id)
			}
		}
	}
	for _, keys := range index {
		slices.Sort(keys)
	}
	return index
}

func keepChildren(t traversal, parent string) error {
	for _, id := range t.attachments[parent] {
		if err := t.add(id); err != nil {
			return err
		}
		if err := t.emit.Accept(Item{Key: id, Unchanged: true}); err != nil {
			return err
		}
	}
	return nil
}

func (c *lark) document(ctx context.Context, n larkNode, item *Item) ([]larkFile, error) {
	switch n.Type {
	case "docx":
		blocks, err := larkPages[json.RawMessage](ctx, c, "docx/v1/documents/"+n.Object+"/blocks?page_size=500", 10000)
		if err != nil {
			return nil, err
		}
		return c.blocks(item, blocks)
	case "doc":
		var v struct{ Content *string }
		if err := c.data(ctx, "docx/v1/documents/"+n.Object+"/raw_content", &v); err != nil {
			return nil, err
		}
		if v.Content == nil {
			return nil, ErrIncomplete
		}
		item.Body = []byte(*v.Content)
		return nil, nil
	case "file":
		item.Filename = n.Title
		raw, err := c.get(ctx, c.link("open-apis/drive/v1/files/"+n.Object+"/download"), true)
		item.Body = raw
		return nil, err
	}
	return nil, errors.New("尚不支持此飞书节点类型")
}
