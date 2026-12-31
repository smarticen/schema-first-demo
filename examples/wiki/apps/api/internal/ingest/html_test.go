package ingest

import (
	"errors"
	"strings"
	"testing"
)

func TestHTMLReferencesStructureAndIdentifiers(t *testing.T) {
	const page = `<nav>隐匿</nav><a name="step-1"></a><h2>更新说明</h2>
 <p id="detail">错误码 ERR_PARAM_ARRAY_01 <strong>检查</strong> <a href="../wiki/4?x=1&amp;y=2">原文</a>
 <span hidden>隐匿</span><img data-src="original.gif" src="placeholder.gif" alt="操作"></p>
 <ol start="3"><li>保存</li><li>核对 <a href="#step-1">更新</a></li></ol>
 <pre><code class="language-go">fn(x)
  v := 1</code></pre>
 <table id="limits"><tr><th>功能</th><th>说明</th></tr><tr><td>版本</td><td><a href="/docs/limits">2.0</a></td></tr></table>`
	d, err := ParseAt(t.Context(), "说明.HTML", []byte(page), "https://docs.example.org/help/start.html")
	require(t, err)
	if len(d.Parts) != 5 || len(d.Images) != 1 || d.Images[0].URL != "original.gif" || d.Images[0].At != 2 {
		t.Fatalf("unexpected block grouping or picture: %+v", d)
	}
	if d.Parts[0] != (Part{"## 更新说明", "step-1"}) || d.Parts[1].Locator != "detail" || d.Parts[4].Locator != "limits" {
		t.Fatal(d.Parts)
	}
	for i, keys := range [][]string{{}, {"ERR_PARAM_ARRAY_01", "**检查**", "[原文](https://docs.example.org/wiki/4?x=1&y=2)", "操作"}, {"3. 保存", "4. 核对 [更新](#step-1)"}, {"\x60\x60\x60go\nfn(x)\n  v := 1\n\x60\x60\x60"}, {"|", "功能", "[2.0](https://docs.example.org/docs/limits)"}} {
		text := d.Parts[i].Text
		if strings.Contains(text, "隐匿") || strings.Contains(text, ".gif") {
			t.Fatal(text)
		}
		for _, key := range keys {
			if !strings.Contains(text, key) {
				t.Errorf("missing %q in %q", key, text)
			}
		}
	}
}

func TestLocalHTMLReferencesAreNotWikiTargets(t *testing.T) {
	d, err := Parse(t.Context(), "guide.htm", []byte(`<p>参见 <a href="../manual/help.html">本地手册</a></p>`))
	require(t, err)
	if d.Parts[0].Text != "参见 本地手册 (../manual/help.html)" {
		t.Fatal(d.Parts)
	}
}

func TestHTMLUnsafeLinksRemainText(t *testing.T) {
	for _, url := range []string{"JaVaScript:bad", "javascript&#58;bad", "data:text/html,bad", "file:///bad", "//bad", "https://u:p@bad/x", "java&#10;script:bad", "https:\\bad"} {
		d, err := Parse(t.Context(), "wiki.html", []byte(`<p><a href="`+url+`">手册</a></p>`))
		require(t, err)
		if len(d.Parts) != 1 || d.Parts[0].Text != "手册" {
			t.Errorf("%q became %+v", url, d.Parts)
		}
	}
	d, err := Parse(t.Context(), "wiki.html", []byte(`<p><a href="https://docs.example.org/a)[bad](javascript:danger">手册</a></p>`))
	require(t, err)
	if strings.Contains(d.Parts[0].Text, "](javascript:") {
		t.Fatal(d.Parts)
	}
}

func TestHTMLExpansionLimit(t *testing.T) {
	_, err := Parse(t.Context(), "wiki.html", []byte(`<table><tr><td colspan="200000000">标题</td></tr></table>`))
	if !errors.Is(err, errLimit) {
		t.Fatal(err)
	}
}
