package biz

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestCustomEncoderRejectsInvalidBatchBeforeCollection(t *testing.T) {
	for _, bad := range []float64{0, math.Inf(1), math.Inf(-1), math.NaN(), 1e12, 1e-21} {
		err := BatchEmbeddings(t.Context(), []int{1, 2},
			func(int) (EmbeddingInput, error) { return EmbeddingInput{Text: "text"}, nil },
			func([]EmbeddingInput) ([][]float64, error) { return [][]float64{{1}, {bad}}, nil },
			func(int, []float64, int) error { t.Fatal("partial batch collected"); return nil })
		if err == nil {
			t.Fatalf("accepted invalid vector %v", bad)
		}
	}
}

func TestBatchEmbeddings(t *testing.T) {
	items := []int{17, 2, 9, 6, 1, 7, 4, 3, 12, 5}
	for _, scenario := range []string{"ordered", "prepare", "encode", "short", "dimension", "cancel", "collect"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stop := errors.New("stop")
			prepared, calls, collected := 0, 0, 0
			err := BatchEmbeddings(ctx, items, func(key int) (EmbeddingInput, error) {
				prepared++
				if scenario == "prepare" && prepared == 2 {
					return EmbeddingInput{}, stop
				}
				return EmbeddingInput{Text: strconv.Itoa(key), Images: []string{frame}}, nil
			}, func(in []EmbeddingInput) ([][]float64, error) {
				calls++
				if len(in) != min(len(items)-collected, 8) || prepared != collected+len(in) {
					t.Fatal("eager or incomplete batch", prepared, collected, len(in))
				}
				switch scenario {
				case "encode":
					return nil, stop
				case "short":
					return [][]float64{{1}}, nil
				case "dimension":
					if calls == 2 {
						return [][]float64{{1, 1}, {2, 1}}, nil
					}
				case "cancel":
					cancel()
				}
				out := make([][]float64, len(in))
				for i, item := range in {
					if item.Text != strconv.Itoa(items[collected+i]) {
						t.Fatal(item)
					}
					out[i] = []float64{float64(items[collected+i])}
				}
				return out, nil
			}, func(key int, v []float64, n int) error {
				if scenario == "collect" {
					return stop
				}
				if key != items[collected] || float64(key) != v[0] || n != 1 {
					t.Fatal("lost key, vector or frame count")
				}
				collected++
				return nil
			})
			if scenario == "ordered" {
				if err != nil || calls != 2 || collected != len(items) {
					t.Fatal(calls, collected, err)
				}
				return
			}
			if scenario == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if (scenario == "prepare" || scenario == "collect" || scenario == "encode") && !errors.Is(err, stop) {
				t.Fatal(err)
			}
			expected := 0
			if scenario == "dimension" {
				expected = 8
			}
			if err == nil || collected != expected || calls > 1 && scenario != "dimension" {
				t.Fatal(calls, collected, err)
			}
		})
	}
}

const frame = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

// Exercise http.Client (including redirect policy) without opening a socket.
type localTransport struct{ http.HandlerFunc }

func (tr localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	w := httptest.NewRecorder()
	tr.ServeHTTP(w, r)
	return w.Result(), nil
}

func handler(t *testing.T, serve http.HandlerFunc) EmbeddingHandler {
	t.Helper()
	client := &http.Client{Transport: localTransport{serve}}
	h, err := NewEmbeddingHandler(client, "https://service.test/v1/embeddings", "eg2")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLiteRTBatch(t *testing.T) {
	for task, prefix := range map[EmbeddingTask]string{
		EmbeddingQuery:      "task: search result | query: ",
		EmbeddingDocument:   "title: none | text: ",
		EmbeddingSimilarity: "task: sentence similarity | query: ",
	} {
		h := handler(t, func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Model  string
				Format string `json:"encoding_format"`
				Input  [][]struct {
					Type, Text string
					Image      struct{ URL string } `json:"image_url"`
				}
			}
			if r.Method != "POST" || r.URL.Path != "/v1/embeddings" || r.Header.Get("Content-Type") != "application/json" ||
				json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "eg2" || req.Format != "float" || len(req.Input) != 3 {
				t.Error("bad request")
				return
			}
			for i, parts := range req.Input {
				if len(parts) != i+1 || parts[0].Type != "text" || parts[0].Text != prefix+[]string{"工作", "", "步骤"}[i] {
					t.Error("bad task prefix or joint input")
					return
				}
				for _, p := range parts[1:] {
					if p.Type != "image_url" || p.Image.URL != frame {
						t.Error("expected inline frame")
					}
				}
			}
			io.WriteString(w, `{"object":"list","model":"eg2","data":[{"index":2,"embedding":[0,-5]},{"index":1,"embedding":[1,0]},{"index":0,"embedding":[3,4]}]}`)
		})
		got, err := h(t.Context(), task, []EmbeddingInput{{Text: "工作"}, {Images: []string{frame}}, {Text: "步骤", Images: []string{frame, frame}}})
		if err != nil || !reflect.DeepEqual(got, [][]float64{{0.6, 0.8}, {1, 0}, {0, -1}}) {
			t.Fatalf("joint batch: %v %v", got, err)
		}
	}
}

func TestRejectInvalidResponses(t *testing.T) {
	for _, body := range []string{
		`{"model":"other","data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[1]}]}`,
		`{"model":"eg2","data":[{"index":0,"embedding":[1]}]}`,
		`{"model":"eg2","data":[{"index":1,"embedding":[1]},{"index":1,"embedding":[1]}]}`,
		`{"model":"eg2","data":[{"embedding":[1]},{"index":1,"embedding":[1]}]}`,
		`{"model":"eg2","data":[{"index":0,"embedding":[1]},{"index":2,"embedding":[1]}]}`,
		`{"model":"eg2","data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[1,2]}]}`,
		`{"model":"eg2","data":[{"index":0,"embedding":[0]},{"index":1,"embedding":[1]}]}`,
		`{"model":"eg2","data":[{"index":0,"embedding":[1e900]},{"index":1,"embedding":[1]}]}`,
		`{"model":"eg2","data":[{"index":0,"embedding":[null,2]},{"index":1,"embedding":[1,2]}]}`,
		`{"model":"eg2","data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[1]}]} more`,
		`{"model":"eg2","data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[1]}]}` + strings.Repeat(" ", 8<<20),
	} {
		h := handler(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
		if got, err := h(t.Context(), EmbeddingDocument, []EmbeddingInput{{Text: "private"}, {Text: "data"}}); got != nil || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("accepted invalid response or exposed input")
		}
	}
	for _, v := range [][]float64{nil, {math.Inf(1)}, {math.NaN()}, {1e-30}, {1e11}, append([]float64{1}, make([]float64, 4096)...)} {
		if NormalizeEmbedding(v) {
			t.Error("accepted invalid vector")
		}
	}
}

func TestRequestBoundary(t *testing.T) {
	const endpoint = "https://example.org/team/v1/embeddings"
	if _, err := NewEmbeddingHandler(nil, endpoint, "eg2"); err != nil {
		t.Fatal("valid reverse proxy path rejected", err)
	}
	for _, cfg := range [][2]string{
		{"file:///v1/embeddings", "eg2"}, {"https://example.org", "eg2"},
		{"https://user@example.org/v1/embeddings", "eg2"}, {"https://example.org/other", "eg2"},
		{endpoint + "?route=other", "eg2"}, {endpoint + "#other", "eg2"},
		{endpoint, ""}, {endpoint, " eg2"},
	} {
		if _, err := NewEmbeddingHandler(nil, cfg[0], cfg[1]); err == nil {
			t.Fatal("invalid configuration accepted", cfg)
		}
	}
	h := handler(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid request reached network") })
	for _, image := range []string{"https://example.org/a.png", "file:///a.png", "a.png", "data:image/png;base64,YWJj", "data:image/png;base64,!", ""} {
		if _, err := h(t.Context(), EmbeddingQuery, []EmbeddingInput{{Images: []string{image}}}); err == nil {
			t.Fatal("accepted invalid frame")
		}
	}
	frames := make([]string, 25)
	for i := range frames {
		frames[i] = frame
	}
	batch := make([]EmbeddingInput, 9)
	for i := range batch {
		batch[i].Images = frames[:24]
	}
	if _, err := embeddingRequest("eg2", EmbeddingDocument, batch[:8]); err != nil {
		t.Fatal("valid maximum batch rejected", err)
	}
	for _, in := range [][]EmbeddingInput{nil, {{}}, batch, {{Images: frames}}, {{Text: strings.Repeat("a", (64<<20)+1)}}} {
		if _, err := h(t.Context(), EmbeddingDocument, in); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h(ctx, EmbeddingQuery, []EmbeddingInput{{Text: "text"}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNoRedirectOrEcho(t *testing.T) {
	h := handler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Error("followed redirect")
		}
		w.Header().Set("Location", "/private")
		w.WriteHeader(http.StatusTemporaryRedirect)
		io.WriteString(w, "private")
	})
	if _, err := h(t.Context(), EmbeddingQuery, []EmbeddingInput{{Text: "private"}}); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("accepted redirect or echoed content")
	}
}
