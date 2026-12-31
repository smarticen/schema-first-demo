package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// Use the production traversal, pagination and revision comparison with
// local HTTP responses. This fixture measures enumeration only; it makes
// no latency assumptions about either vendor or the storage transaction.
type inventoryTransport struct {
	pages    map[int]string
	stop     int
	status   int
	requests int
}

func (m *inventoryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	m.requests++
	reply := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	path := req.URL.Path
	if strings.HasSuffix(path, "/child/attachment") {
		return reply(200, `{"results":[]}`)
	}
	start := ""
	switch {
	case strings.HasSuffix(path, "/content"):
		start = req.URL.Query().Get("start")
	case strings.HasSuffix(path, "/nodes"):
		start = req.URL.Query().Get("page_token")
	default:
		return nil, fmt.Errorf("unexpected full body request %q", path)
	}
	pos, _ := strconv.Atoi(start)
	if pos == m.stop && m.status != 0 {
		return reply(m.status, "")
	}
	body, ok := m.pages[pos]
	if !ok {
		return nil, fmt.Errorf("unexpected token %q", start)
	}
	return reply(200, body)
}

func sampleInventory(t testing.TB, kind string, total int) (Connector, map[string]string, *inventoryTransport) {
	t.Helper()
	t.Setenv("WIKI_CONNECTOR_LIMIT", strconv.Itoa(total))
	base, _ := url.Parse("https://fixture.invalid/")
	wire := &inventoryTransport{pages: map[int]string{}}
	c := &client{base: base, http: &http.Client{Transport: wire}, provider: Provider{Web: "https://pages.invalid"}, limit: itemLimit()}
	known := map[string]string{}
	var remote Connector = &kms{client: c, space: "SUPPORT"}
	count := total
	if kind == "feishu" {
		count = total / 2
		remote = &lark{client: c, space: "1"}
	}
	for start := 0; start < count; start += 50 {
		var items []any
		for i := start; i < start+50; i++ {
			id := strconv.Itoa(i + 1)
			if kind == "feishu" {
				items = append(items, larkNode{ID: id, Title: id, Object: id, Type: "doc", Edited: "1"})
				known[id] = revision(c.provider.Web+"/wiki/"+id, id, "", "1", id, "doc")
				known["attachment:"+id+":file"] = "recorded"
			} else {
				item := confluenceEntry{Title: id, ID: id}
				item.Version.Number = 1
				items = append(items, item)
				known["page:"+id] = revision("1", "", id)
			}
		}
		var body []byte
		if kind == "feishu" {
			raw, _ := json.Marshal(items)
			body = []byte(fmt.Sprintf(`{"code":0,"data":{"items":%s,"has_more":%t,"page_token":"%d"}}`, raw, start+50 < count, start+50))
		} else {
			next := ""
			if start+50 < count {
				next = "more"
			}
			raw, _ := json.Marshal(items)
			body = []byte(fmt.Sprintf(`{"start":%d,"results":%s,"_links":{"next":%q}}`, start, raw, next))
		}
		wire.pages[start] = string(body)
	}
	wire.stop = count / 2
	return remote, known, wire
}

func replayInventory(t testing.TB, remote Connector, known map[string]string, wire *inventoryTransport) {
	t.Helper()
	for _, status := range []int{403, 0} {
		wire.status = status
		accepted := map[string]bool{}
		suspended := false
		err := remote.Walk(t.Context(), known, Sink{
			Accept: func(item Item) error {
				if !item.Unchanged || known[item.Key] == "" || accepted[item.Key] {
					t.Fatalf("unexpected item %+v", item)
				}
				accepted[item.Key] = true
				return nil
			},
			SuspendMissing: func(confirmed map[string]bool) error {
				suspended = true
				if len(confirmed) != len(known)/2 {
					t.Fatalf("verified %d of %d", len(confirmed), len(known))
				}
				return nil
			},
		})
		if status != 0 {
			if !errors.Is(err, ErrIncomplete) || !suspended || len(accepted) != len(known)/2 {
				t.Fatalf("incomplete inventory committed: %v, %d", err, len(accepted))
			}
		} else if err != nil || suspended || len(accepted) != len(known) {
			t.Fatalf("replay lost items: %v, %d", err, len(accepted))
		}
	}
}

func TestConnectorInventoryRetryAndLimit(t *testing.T) {
	for _, kind := range []string{"confluence", "feishu"} {
		t.Run(kind, func(t *testing.T) {
			remote, known, wire := sampleInventory(t, kind, 200)
			replayInventory(t, remote, known, wire)
			wire.stop, wire.status = 0, 403
			if err := remote.Walk(t.Context(), known, Sink{}); !errors.Is(err, ErrLost) {
				t.Fatal("denied root must remain an explicit withdrawal", err)
			}
			wire.status = 0
			switch c := remote.(type) {
			case *kms:
				c.limit--
			case *lark:
				c.limit--
			}
			if err := remote.Walk(t.Context(), known, Sink{Accept: func(Item) error { return nil }}); !errors.Is(err, ErrIncomplete) {
				t.Fatal("oversized inventory passed", err)
			}
		})
	}
	for _, value := range []string{"", "0", "50001", "-1", "abc"} {
		t.Setenv("WIKI_CONNECTOR_LIMIT", value)
		if itemLimit() != Limit {
			t.Fatal("unexpected default for", value)
		}
	}
}

func TestConfluenceCheckpointsWholePageAtItemLimit(t *testing.T) {
	remote, known, _ := sampleInventory(t, "confluence", 100)
	remote.(*kms).limit = 75
	var observed, accepted int
	err := remote.Walk(t.Context(), known, Sink{
		ObservePage: func(items []Item) error {
			observed += len(items)
			return nil
		},
		Accept: func(Item) error {
			accepted++
			return nil
		},
	})
	if !errors.Is(err, ErrIncomplete) || accepted != 75 || observed != 100 {
		t.Fatalf("observed %d, accepted %d: %v", observed, accepted, err)
	}
}

func BenchmarkConnectorInventory10000(b *testing.B) {
	for _, kind := range []string{"confluence", "feishu"} {
		b.Run(kind, func(b *testing.B) {
			remote, known, wire := sampleInventory(b, kind, 10000)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				replayInventory(b, remote, known, wire)
			}
			b.ReportMetric(float64(wire.requests)/float64(b.N), "requests/op")
		})
	}
}

// A rejected persistence checkpoint must abort discovery before any
// individual body is accepted or fetched from the response.
func TestInventoryCheckpointPrecedesDownload(t *testing.T) {
	for _, kind := range []string{"confluence", "feishu"} {
		t.Run(kind, func(t *testing.T) {
			remote, _, wire := sampleInventory(t, kind, 200)
			stale := errors.New("stale source generation")
			observed := false
			err := remote.Walk(t.Context(), nil, Sink{
				ObservePage: func(items []Item) error {
					if len(items) != 50 || items[0].Revision == "" || items[49].Revision == "" || items[0].Key == items[49].Key {
						t.Fatalf("missing page observation %+v", items)
					}
					observed = true
					return stale
				},
				Observe: func(Item) error { t.Fatal("single item discovery preceded page persistence"); return nil },
				Accept:  func(Item) error { t.Fatal("unexpected item accepted"); return nil },
			})
			if !errors.Is(err, stale) || !observed || wire.requests != 1 {
				t.Fatalf("stale page advanced. observed=%v requests=%d err=%v", observed, wire.requests, err)
			}
		})
	}
}

func TestSuspensionPreservesEarlierErrorAndOnlyMarksParentOnce(t *testing.T) {
	var suspended []string
	walk := (&client{}).traversal(nil, Sink{Suspend: func(id string) error {
		suspended = append(suspended, id)
		return nil
	}})
	for range 2 {
		if err := walk.collectionResult("parent", fmt.Errorf("collection: %w", ErrLost)); err != nil {
			t.Fatal(err)
		}
	}
	if len(suspended) != 1 || suspended[0] != "parent" || walk.complete(nil) != ErrIncomplete {
		t.Fatalf("unexpected suspension %v", suspended)
	}
	failure := errors.New("inventory interrupted")
	if err := walk.complete(walk.collectionResult("sibling", failure)); err != failure || len(suspended) != 1 {
		t.Fatalf("unexpected inventory result %v, %v", err, suspended)
	}
}

func TestPaginationStopsAtCycleOrCancellation(t *testing.T) {
	for _, cancelAfterPage := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		pages := 0
		err := paginate(ctx, func(token string) ([]string, string, bool, error) {
			return []string{token}, "next", true, nil
		}, func(rows []string) error {
			pages++
			if cancelAfterPage {
				cancel()
			}
			return nil
		})
		cancel()
		if cancelAfterPage && (pages != 1 || !errors.Is(err, context.Canceled)) || !cancelAfterPage && (pages != 2 || !errors.Is(err, ErrIncomplete)) {
			t.Fatalf("cancel=%v, pages=%d, error=%v", cancelAfterPage, pages, err)
		}
	}
}
