package ingest

import "testing"

func TestMountedCaptionPositions(t *testing.T) {
	markdown, err := Parse(t.Context(), "steps.md", []byte("## 操作\r\n\r\n1. 打开 ![界面](a.png)\r\n2. 保存 ![录屏](b.gif)"))
	require(t, err)
	if len(markdown.Images) != 2 || markdown.Images[0].At != 2 || markdown.Images[0].Line != 1 || markdown.Images[1].Line != 2 || markdown.Images[1].Caption != "录屏" {
		t.Fatalf("markdown positions: %+v", markdown)
	}
	html, err := Parse(t.Context(), "manual.html", []byte(`<ol><li>打开<img alt="界面" src="a.png"></li><li>保存<img title="录屏" src="b.gif"></li></ol><p>混淆 <img alt="混淆" src="c.png"></p>`))
	require(t, err)
	if len(html.Images) != 3 || html.Images[0].At != 1 || html.Images[0].Line != 1 || html.Images[1].Caption != "录屏" || html.Images[1].Line != 2 || html.Images[2].Line != 0 {
		t.Fatalf("html positions: %+v", html)
	}
}
