package connector

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"net/url"
	"path"
	"strings"

	"example.com/wiki/app/internal/ingest"
	"golang.org/x/net/html"
)

type helpSite struct {
	*client
	root, prefix string
}

func (c *client) site(root, prefix string) (Connector, error) {
	start, err := c.resolve(c.base.String(), root, false)
	if err != nil {
		return nil, err
	}
	dir := path.Dir(start.Path)
	if strings.HasSuffix(start.Path, "/") {
		dir = path.Clean(start.Path)
	}
	if prefix == "" {
		prefix = dir
	}
	if dir != "/" && !inside(dir, path.Clean(prefix)) {
		return nil, ErrConfig
	}
	return &helpSite{c, start.String(), path.Clean(prefix)}, nil
}
func inside(prefix, name string) bool {
	return prefix == "/" || prefix == name || strings.HasPrefix(name, prefix+"/")
}

type siteLinks struct {
	pages, files []string
	seen         map[string]bool
	parents      map[string]string
	limit        int
}

func (l *siteLinks) add(page, u *url.URL) error {
	key, link := u.String(), page.String()
	file := siteAttachment(u)
	// A sitemap can list the file before its referring article. A
	// shared link has no canonical owner; pick a stable referrer.
	if file && !strings.EqualFold(path.Ext(page.Path), ".xml") && (l.parents[key] == "" || link < l.parents[key]) {
		l.parents[key] = link
	}
	if l.seen[key] {
		return nil
	}
	if len(l.seen) >= l.limit {
		return ErrIncomplete
	}
	l.seen[key] = true
	if file {
		l.files = append(l.files, key)
	} else {
		l.pages = append(l.pages, key)
	}
	return nil
}

func (s *helpSite) Walk(ctx context.Context, known map[string]string, emit Sink) error {
	links := siteLinks{pages: []string{s.root}, seen: map[string]bool{s.root: true}, parents: map[string]string{}, limit: s.limit}
	for len(links.pages) > 0 {
		link := links.pages[0]
		links.pages = links.pages[1:]
		next, err := s.visit(ctx, link, "", known, emit)
		if err != nil {
			return err
		}
		page, _ := url.Parse(link)
		for _, ref := range next {
			u, err := s.resolve(link, ref, false)
			if err != nil || !inside(s.prefix, path.Clean(u.Path)) || !sitePage(u) {
				continue
			}
			if err := links.add(page, u); err != nil {
				return err
			}
		}
	}
	for _, file := range links.files {
		if _, err := s.visit(ctx, file, links.parents[file], known, emit); err != nil {
			return err
		}
	}
	return nil
}

func siteAttachment(u *url.URL) bool {
	ext := strings.ToLower(path.Ext(u.Path))
	return ingest.Supported(u.Path) && ext != ".html" && ext != ".htm"
}

func sitePage(u *url.URL) bool {
	ext := strings.ToLower(path.Ext(u.Path))
	switch ext {
	case "", ".html", ".htm", ".xml", ".php", ".aspx":
		return true
	}
	return ingest.Supported(u.Path)
}

func (s *helpSite) visit(ctx context.Context, link, parent string, known map[string]string, emit Sink) ([]string, error) {
	raw, err := s.get(ctx, link, false)
	if errors.Is(err, ErrLost) && link != s.root {
		return nil, emit.Accept(Item{Key: link, Issue: err})
	}
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(link)
	if strings.EqualFold(path.Ext(u.Path), ".xml") {
		return sitemap(raw)
	}
	item := Item{Key: link, Origin: link, Kind: "page", Title: path.Base(u.Path), Body: raw, Filename: "index.html"}
	var next []string
	if siteAttachment(u) {
		item.Kind, item.Filename, item.Container = "attachment", path.Base(u.Path), parent
	} else {
		title, links, err := pageLinks(raw)
		if err != nil {
			return nil, err
		}
		if title != "" {
			item.Title = title
		}
		next = links
	}
	return next, s.deliver(ctx, item, known, emit)
}

func sitemap(raw []byte) ([]string, error) {
	var index struct {
		Links []string `xml:"url>loc"`
		Maps  []string `xml:"sitemap>loc"`
	}
	if err := xml.Unmarshal(raw, &index); err != nil {
		return nil, ErrIncomplete
	}
	if len(index.Links)+len(index.Maps) == 0 {
		return nil, ErrIncomplete
	}
	return append(index.Links, index.Maps...), nil
}
func pageLinks(raw []byte) (string, []string, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return "", nil, ErrIncomplete
	}
	title := ""
	var links []string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "title" && n.FirstChild != nil {
				title = strings.TrimSpace(n.FirstChild.Data)
			}
			if n.Data == "a" {
				for _, a := range n.Attr {
					if a.Key == "href" && a.Val != "" && !strings.HasPrefix(a.Val, "#") {
						links = append(links, a.Val)
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return title, links, nil
}
