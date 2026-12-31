// Package connector normalizes independent read-only sources. Missing items
// can be withdrawn only after a complete, authoritative traversal.
package connector

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/wiki/internal/wikirules"
	"example.com/wiki/internal/ingest"
)

var ErrLost = errors.New("来源明确失权或已移除")
var ErrUnavailable = errors.New("来源暂时无法访问")
var ErrIncomplete = errors.New("遍历未完成，将保留上次成功的内容")
var ErrConfig = errors.New("连接未配置、未授权给本空间或同步范围无效")

const (
	Limit    = 2000
	MaxLimit = 50000
)

func itemLimit() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("WIKI_CONNECTOR_LIMIT")))
	if err != nil || n < 1 || n > MaxLimit {
		return Limit
	}
	return n
}

type Item struct {
	Key, Container, Title, Origin, Filename, Revision, Kind string
	Body                                                    []byte
	Parsed                                                  *ingest.Document
	Issue                                                   error
	Unchanged                                               bool
	Ordinal                                                 int64
}

// Observe is called as soon as new metadata arrives, before any slow
// attachment fetch or document parse. Accept records the completed result.
type Sink struct {
	// Stage a complete provider page before the first slow download.
	// Observe remains available for individual discoveries and opaque keys.
	ObservePage func([]Item) error
	Observe     func(Item) error
	Accept      func(Item) error
	// Suspend marks a branch whose access cannot currently be confirmed.
	// A traversal may still deliver independently readable siblings.
	Suspend func(parent string) error
	// A later inventory page was denied. Confirmed records remain
	// distinct from missing records until a fresh complete traversal.
	SuspendMissing func(confirmed map[string]bool) error
	// Reuse is consulted only after receiving the full original bytes.
	Reuse func(Item) bool
}

func (s Sink) discover(item Item) error {
	if s.Observe == nil || item.Unchanged {
		return nil
	}
	return s.Observe(item)
}

type Connector interface {
	Walk(context.Context, map[string]string, Sink) error
}

// A space administrator selects a deployment-owned connection by name.
// Credentials and permitted origins are never stored in a Wiki resource.
type Provider struct {
	Kind        string   `json:"kind"`
	Base        string   `json:"base"`
	Web         string   `json:"web"`
	TokenEnv    string   `json:"token_env"`
	Username    string   `json:"username"`
	Spaces      []string `json:"spaces"`
	PublicMedia []string `json:"public_media"`
	Roots       []string `json:"roots"`
}
type client struct {
	provider Provider
	base     *url.URL
	http     *http.Client
	token    string
	limit    int
}

var objectKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,180}$`)

func Known(kind string) bool { return wikirules.IsExternalSource(kind) }

func Open(space, kind string, config map[string]string) (Connector, error) {
	var registry map[string]Provider
	if json.Unmarshal([]byte(os.Getenv("WIKI_CONNECTIONS")), &registry) != nil {
		return nil, ErrConfig
	}
	info := registry[config["connection"]]
	root := strings.TrimSpace(config["root"])
	if info.Kind != kind || !slices.Contains(info.Spaces, space) || !slices.Contains(info.Roots, root) {
		return nil, ErrConfig
	}
	base, err := url.Parse(info.Base)
	if err != nil || !endpoint(base) || base.RawQuery != "" {
		return nil, ErrConfig
	}
	c := &client{provider: info, base: base, token: os.Getenv(info.TokenEnv), limit: itemLimit()}
	if info.TokenEnv != "" && c.token == "" {
		return nil, ErrConfig
	}
	c.http = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return c.connector(kind, root, config["prefix"])
}
func (c *client) connector(kind, root, prefix string) (Connector, error) {
	switch kind {
	case "help":
		return c.site(root, prefix)
	case "confluence":
		id, rest, byID := strings.Cut(root, "page:")
		if byID && id == "" && objectKey.MatchString(rest) {
			return &kms{client: c, parent: rest}, nil
		}
		if objectKey.MatchString(root) {
			return &kms{client: c, space: root}, nil
		}
	case "feishu":
		return c.feishu(root)
	}
	return nil, ErrConfig
}
func (c *client) feishu(root string) (Connector, error) {
	web, parseErr := url.Parse(c.provider.Web)
	if parseErr != nil || !endpoint(web) || web.RawQuery != "" {
		return nil, ErrConfig
	}
	id, node, _ := strings.Cut(root, "/")
	if objectKey.MatchString(id) && (node == "" || objectKey.MatchString(node)) {
		return &lark{c, id, node}, nil
	}
	return nil, ErrConfig
}
func endpoint(u *url.URL) bool {
	return u != nil && u.Host != "" && u.User == nil && (u.Scheme == "https" ||
		u.Scheme == "http" && (net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost"))
}
func (c *client) resolve(from, ref string, media bool) (*url.URL, error) {
	base, err := url.Parse(from)
	if err != nil {
		return nil, ErrConfig
	}
	dest, err := base.Parse(ref)
	if err != nil || !endpoint(dest) {
		return nil, ErrConfig
	}
	dest.Fragment = ""
	if c.local(dest) || media && slices.Contains(c.provider.PublicMedia, dest.Scheme+"://"+dest.Host) {
		return dest, nil
	}
	return nil, ErrConfig
}
func (c *client) local(u *url.URL) bool {
	prefix := strings.TrimSuffix(c.base.Path, "/")
	return u.Scheme == c.base.Scheme && u.Host == c.base.Host && (path.Clean(u.Path) == prefix || strings.HasPrefix(path.Clean(u.Path), prefix+"/"))
}
func (c *client) link(uri string) string {
	return strings.TrimRight(c.base.String(), "/") + "/" + strings.TrimLeft(uri, "/")
}

func (c *client) get(ctx context.Context, uri string, media bool) ([]byte, error) {
	for range 4 {
		dest, err := c.resolve(c.base.String(), uri, media)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dest.String(), nil)
		if err != nil {
			return nil, ErrConfig
		}
		if c.local(dest) && c.token != "" {
			if c.provider.Username != "" {
				req.SetBasicAuth(c.provider.Username, c.token)
			} else {
				req.Header.Set("Authorization", "Bearer "+c.token)
			}
		}
		res, err := c.http.Do(req)
		if err != nil {
			return nil, ErrUnavailable
		}
		if res.StatusCode >= 300 && res.StatusCode < 400 {
			_ = res.Body.Close()
			next, err := c.resolve(dest.String(), res.Header.Get("Location"), media)
			if err != nil {
				return nil, err
			}
			uri = next.String()
			continue
		}
		return body(res)
	}
	return nil, ErrIncomplete
}
func body(res *http.Response) ([]byte, error) {
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403, 404, 410:
		return nil, ErrLost
	case http.StatusOK:
		b, err := io.ReadAll(io.LimitReader(res.Body, ingest.MaxFile+1))
		if err != nil {
			return nil, ErrIncomplete
		}
		if len(b) > ingest.MaxFile {
			return nil, errors.New("远端文档超过 12 MiB")
		}
		return b, nil
	}
	return nil, fmt.Errorf("%w，HTTP %d", ErrUnavailable, res.StatusCode)
}

func (c *client) hydrate(ctx context.Context, item *Item) error {
	if item.Parsed == nil {
		d, err := ingest.ParseAt(ctx, item.Filename, item.Body, item.Origin)
		if err != nil {
			return parseError(err)
		}
		item.Parsed = d
	}
	h := sha256.New()
	_, _ = h.Write(item.Body)
	_, _ = h.Write([]byte(item.Title + "\n" + item.Origin + "\n" + item.Container))
	total := 0
	for i, p := range item.Parsed.Images {
		if p.URL == "" || strings.HasPrefix(p.URL, "data:") {
			continue
		}
		dest, err := c.resolve(item.Origin, p.URL, true)
		if err != nil {
			return err
		}
		raw, err := c.get(ctx, dest.String(), true)
		if err != nil {
			return err
		}
		total += len(raw)
		if total > 64<<20 {
			return parseError(errors.New("内嵌图片超出处理上限"))
		}
		item.Parsed.Images[i].Bytes = raw
		_, _ = h.Write(raw)
	}
	if item.Revision == "" {
		item.Revision = fmt.Sprintf("%x", h.Sum(nil))
	}
	return nil
}
func (c *client) deliver(ctx context.Context, item Item, known map[string]string, emit Sink) error {
	if item.Issue == nil && !item.Unchanged {
		if err := emit.discover(item); err != nil {
			return err
		}
		if emit.Reuse != nil && emit.Reuse(item) {
			item.Unchanged = true
			return emit.Accept(item)
		}
		item.Issue = c.hydrate(ctx, &item)
		item.Unchanged = item.Issue == nil && known[item.Key] == item.Revision
	}
	return emit.Accept(item)
}

func revision(parts ...string) string {
	// This is the deployed wire-key namespace. Keep its original bytes
	// stable across parser upgrades so old remote observations still match.
	const legacyNamespace = "wiki-parser/1"
	data, _ := json.Marshal(append([]string{legacyNamespace}, parts...))
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
