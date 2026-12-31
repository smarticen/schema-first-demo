package connector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func helpAnimation(t *testing.T) []byte {
	t.Helper()
	palette := color.Palette{color.Black, color.White}
	first := image.NewPaletted(image.Rect(0, 0, 8, 8), palette)
	next := image.NewPaletted(first.Rect, palette)
	next.SetColorIndex(3, 4, 1)
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{first, next}, Delay: []int{8, 9}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestHelpStaticAnchorsAndLazyPictures(t *testing.T) {
	const space = "test-space"
	original := helpAnimation(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/help/map.XML":
			_, _ = fmt.Fprint(w, `<urlset><url><loc>/help/sales.CSV</loc></url><url><loc>/help/guide.HTML</loc></url></urlset>`)
		case "/help/guide.HTML":
			_, _ = fmt.Fprint(w, `<title>使用手册</title><nav>忽略</nav><div hidden>忽略</div><a name="step-1"></a><h2>第一步</h2>
<p><img src="loading.png" data-original="operation.gif" alt="演示"></p><a href="sales.CSV#part">下载</a>
<a href="./guide.HTML#step-1">目录</a><a href="/outside">站外</a>`)
		case "/help/operation.gif":
			_, _ = w.Write(original)
		case "/help/sales.CSV":
			_, _ = fmt.Fprint(w, "门店,金额\n上海,100")
		default:
			t.Errorf("unexpected reference: %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	base := srv.URL + "/help/"
	registry, err := json.Marshal(map[string]Provider{
		"docs": {Kind: "help", Base: base, Spaces: []string{space}, Roots: []string{"map.XML"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WIKI_CONNECTIONS", string(registry))
	c, err := Open(space, "help", map[string]string{"connection": "docs", "root": "map.XML"})
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]Item{}
	if err = c.Walk(t.Context(), nil, Sink{Accept: func(i Item) error {
		if i.Issue == nil {
			items[i.Key] = i
		}
		return i.Issue
	}}); err != nil {
		t.Fatal(err)
	}
	page := items[base+"guide.HTML"]
	file := items[base+"sales.CSV"]
	if len(items) != 2 || page.Kind != "page" || file.Kind != "attachment" || file.Container != page.Key {
		t.Fatalf("missing or detached attachment: %+v", items)
	}
	if len(page.Parsed.Parts) < 2 || page.Parsed.Parts[0].Locator != "step-1" || len(page.Parsed.Images) != 1 ||
		!bytes.Equal(page.Parsed.Images[0].Bytes, original) || page.Parsed.Images[0].At != 2 {
		t.Fatalf("lost original anchor or lazy media: %+v", page.Parsed)
	}
	for _, part := range page.Parsed.Parts {
		if strings.Contains(part.Text, "忽略") {
			t.Fatal("indexed navigation or hidden content", part)
		}
	}
}
