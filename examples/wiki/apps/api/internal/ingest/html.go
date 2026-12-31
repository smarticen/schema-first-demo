package ingest

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/JohannesKaufmann/dom"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/marker"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	"golang.org/x/net/html"
)

func attr(n *html.Node, key string) string {
	return dom.GetAttributeOr(n, key, "")
}

func skipNode(n *html.Node) bool {
	switch n.Data {
	case "nav", "header", "footer", "aside", "style", "script", "noscript", "head", "template", "form", "svg", "iframe", "object", "embed":
		return true
	}
	for _, a := range n.Attr {
		if a.Key == "hidden" || (a.Key == "aria-hidden" && strings.EqualFold(a.Val, "true")) {
			return true
		}
	}
	return false
}

// CommonMark doesn't interpret underscores surrounded by alphanumerics
// as emphasis. Keep ERR_PARAM_01 searchable without rewriting code or URLs.
var identifier = regexp.MustCompile("[[:alnum:]]+(?:" + string(marker.MarkerEscaping) + "_[[:alnum:]]+)+")

func markdownConverter() *converter.Converter {
	conv := converter.NewConverter(converter.WithPlugins(
		base.NewBasePlugin(),
		commonmark.NewCommonmarkPlugin(commonmark.WithListEndComment(false),
			commonmark.WithLinkEmptyHrefBehavior(commonmark.LinkBehaviorSkip),
			commonmark.WithLinkEmptyContentBehavior(commonmark.LinkBehaviorSkip)),
		strikethrough.NewStrikethroughPlugin(),
		table.NewTablePlugin(table.WithNewlineBehavior(table.NewlineBehaviorPreserve),
			table.WithSpanCellBehavior(table.SpanBehaviorEmpty),
			table.WithCellPaddingBehavior(table.CellPaddingBehaviorMinimal)),
	))
	conv.Register.TextTransformer(func(_ converter.Context, text string) string {
		if !strings.Contains(text, "_") {
			return text
		}
		return identifier.ReplaceAllStringFunc(text, func(token string) string {
			return strings.ReplaceAll(token, string(marker.MarkerEscaping), "")
		})
	}, converter.PriorityLate+1)
	return conv
}

type htmlReader struct {
	ctx      context.Context
	doc      *Document
	origin   *url.URL
	markdown *converter.Converter
	block    html.Node
	locator  string
}

func (r *htmlReader) flush() error {
	if r.block.FirstChild == nil {
		return nil
	}
	content, err := r.markdown.ConvertNode(&r.block, converter.WithContext(r.ctx))
	r.block = html.Node{Type: html.DocumentNode}
	if err != nil {
		return err
	}
	locator := r.locator
	if locator == "" {
		locator = fmt.Sprintf("block=%d", len(r.doc.Parts)+1)
	}
	if r.doc.add(string(content), locator) > 0 {
		r.locateCaptions()
		r.locator = ""
	}
	if r.doc.size > MaxFile || len(r.doc.Parts) > maxParts {
		return errLimit
	}
	return nil
}

// After CommonMark normalization associate a caption with one line only
// when the original image label identifies it without ambiguity.
func (r *htmlReader) locateCaptions() {
	n := len(r.doc.Parts)
	body := r.doc.Parts[n-1].Text
	for i := len(r.doc.Images) - 1; i >= 0; i-- {
		image := &r.doc.Images[i]
		if image.At != n {
			break
		}
		if image.Caption != "" && strings.Count(body, image.Caption) == 1 {
			pos := strings.Index(body, image.Caption)
			image.Line = strings.Count(body[:pos], "\n") + 1
		}
	}
}

func blockLayout(tag string, split bool) (block, container bool) {
	switch tag {
	case "html", "body":
		return false, split
	case "div", "article", "main", "section", "figure":
		return split, split
	case "p", "blockquote", "ol", "ul", "table", "pre", "h1", "h2", "h3", "h4", "h5", "h6", "figcaption":
		return split, false
	}
	return false, false
}

// Split structural containers into blocks, keeping the subtree of each
// Markdown element intact. Save the next sibling before detaching a node.
func (r *htmlReader) walk(parent *html.Node, split bool, grid *tableBudget) error {
	for n := parent.FirstChild; n != nil; {
		next := n.NextSibling
		if err := r.ctx.Err(); err != nil {
			return err
		}
		if n.Type == html.ElementNode && skipNode(n) {
			parent.RemoveChild(n)
		} else if n.Type == html.ElementNode {
			if err := r.element(n, split, grid); err != nil {
				return err
			}
		} else if split && n.Type == html.TextNode {
			parent.RemoveChild(n)
			r.block.AppendChild(n)
		}
		n = next
	}
	return nil
}

func (r *htmlReader) element(n *html.Node, split bool, grid *tableBudget) error {
	block, container := blockLayout(n.Data, split)
	if block {
		if err := r.flush(); err != nil {
			return err
		}
	}
	if n.Data == "table" {
		grid = &tableBudget{}
	}
	if err := r.prepare(n, split, grid); err != nil {
		return err
	}
	if err := r.walk(n, container, grid); err != nil {
		return err
	}
	if split && !container {
		n.Parent.RemoveChild(n)
		r.block.AppendChild(n)
	}
	if block {
		return r.flush()
	}
	return nil
}

func (r *htmlReader) prepare(n *html.Node, split bool, grid *tableBudget) error {
	if split || r.locator == "" {
		if id := attr(n, "id"); id != "" {
			r.locator = id
		} else if name := attr(n, "name"); n.Data == "a" && name != "" {
			r.locator = name
		}
	}
	if grid != nil {
		if err := grid.accept(n); err != nil {
			return err
		}
	}
	switch n.Data {
	case "img":
		return r.image(n)
	case "a":
		r.link(n)
	}
	return nil
}

func (r *htmlReader) image(n *html.Node) error {
	alt := cmp.Or(strings.TrimSpace(attr(n, "alt")), strings.TrimSpace(attr(n, "title")))
	if src := imageSource(n); src != "" {
		if len(r.doc.Images) >= 128 {
			return errLimit
		}
		r.doc.Images = append(r.doc.Images, Picture{At: len(r.doc.Parts) + 1, URL: src, Caption: alt})
	}
	n.Type = html.TextNode
	n.Data = " " + cmp.Or(alt, "插图") + " "
	n.DataAtom = 0
	n.Attr = nil
	return nil
}

// Static help sites commonly put a placeholder in src. Fetch the intended
// original through the connector's existing origin and permission checks.
func imageSource(n *html.Node) string {
	for _, field := range []string{"data-original", "data-src", "data-lazy-src", "src"} {
		if ref := strings.TrimSpace(attr(n, field)); ref != "" {
			return ref
		}
	}
	return ""
}

// Links are rendered as text references only. They never become fetch
// targets. Disallow credentials, active schemes and breaking out of the
// Markdown destination.
func permittedLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 8192 || strings.IndexFunc(raw, unicode.IsControl) >= 0 || strings.ContainsAny(raw, "<>\\\"") || strings.HasPrefix(raw, "//") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	switch u.Scheme {
	case "http", "https":
		if u.Hostname() == "" {
			return ""
		}
	case "", "mailto":
	default:
		return ""
	}
	return strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "[", "%5B", "]", "%5D").Replace(raw)
}

func (r *htmlReader) link(n *html.Node) {
	ref := permittedLink(attr(n, "href"))
	u, err := url.Parse(ref)
	if ref != "" && err == nil && !u.IsAbs() && !strings.HasPrefix(ref, "#") {
		if r.origin != nil {
			ref = permittedLink(r.origin.ResolveReference(u).String())
		} else {
			// A local upload has no remote URL base. A relative Markdown
			// destination would otherwise be mistaken for a Wiki page key.
			n.AppendChild(&html.Node{Type: html.TextNode, Data: " (" + ref + ")"})
			ref = ""
		}
	}
	n.Attr = []html.Attribute{{Key: "href", Val: ref}}
}

// Expanding a large rowspan or padding a wide row to the height of the
// table must not bypass the input size limit.
type tableBudget struct{ rows, cols, width, cells int }

func (b *tableBudget) accept(n *html.Node) error {
	switch n.Data {
	case "tr":
		b.rows++
		b.cols = 0
	case "td", "th":
		x, y := span(n, "colspan"), span(n, "rowspan")
		if x > 1024 || y > maxParts {
			return errLimit
		}
		b.cols += x
		b.width = max(b.width, b.cols)
		b.cells += x * y
	}
	if b.rows > maxParts || b.width > 1024 || b.width*b.rows > 250000 || b.cells > 250000 {
		return errLimit
	}
	return nil
}

func span(n *html.Node, name string) int {
	count, _ := strconv.Atoi(attr(n, name))
	return max(1, count)
}

func htmlPage(ctx context.Context, origin string, raw []byte, d *Document) error {
	root, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	d.MIME = "text/html"
	r := htmlReader{ctx: ctx, doc: d, markdown: markdownConverter(), block: html.Node{Type: html.DocumentNode}}
	if base, err := url.Parse(permittedLink(origin)); err == nil && (base.Scheme == "https" || base.Scheme == "http") {
		r.origin = base
	}
	if err = r.walk(root, true, nil); err != nil {
		return err
	}
	return r.flush()
}
