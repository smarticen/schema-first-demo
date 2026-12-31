package biz

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"github.com/armon/go-radix"
	"github.com/samber/lo"
)

// An inline mention is a rendering of a quotation. The literal source
// fragment drives matching, conflict checks, feedback and indexing.
func quotedText(e *entry) string {
	if len(e.Support) == 0 || e.Support[0] == nil || e.Support[0].Excerpt == "" {
		return e.Text
	}
	first := e.Support[0].Excerpt
	if lo.EveryBy(e.Support[1:], func(g *wiki.EvidenceGroup) bool { return g != nil && g.Excerpt == first }) {
		return first
	}
	return e.Text
}

// The lookup is built over one frozen space. An ambiguous longest match
// consumes the name without falling back to a shorter, different subject.
type mentionNode struct{ labels *radix.Tree }

func (m *mentionNode) add(label, key string) {
	label = strings.TrimSpace(label)
	if label == "" || strings.ContainsAny(label, "[]|\x60\r\n") || strings.ContainsAny(key, "[]|\r\n") {
		return
	}
	if m.labels == nil {
		m.labels = radix.New()
	}
	if !utf8.ValidString(label) {
		label = string([]rune(label))
	}
	if old, found := m.labels.Get(label); found && old != key {
		key = ""
	}
	m.labels.Insert(label, key)
}

func wordChar(r rune) bool {
	return (unicode.IsLetter(r) && !unicode.Is(unicode.Han, r)) || unicode.IsDigit(r) || r == '_' || unicode.IsMark(r)
}

func standalone(text string, i, n int) bool {
	prev, _ := utf8.DecodeLastRuneInString(text[:i])
	first, width := utf8.DecodeRuneInString(text[i:])
	last, _ := utf8.DecodeLastRuneInString(text[:i+n])
	next, _ := utf8.DecodeRuneInString(text[i+n:])
	if width == n && unicode.Is(unicode.Han, first) {
		return !unicode.IsLetter(prev) && !unicode.IsLetter(next)
	}
	return (!wordChar(prev) || !wordChar(first)) && (!wordChar(next) || !wordChar(last))
}

func (m *mentionNode) prose(out *strings.Builder, text, self string) {
	// Prefixes are whole UTF-8 labels. On malformed source bytes, match
	// RuneError as before but emit the original quotation byte for byte.
	data := text
	valid := utf8.ValidString(text)
	if !valid {
		data = string([]rune(text))
	}
	start := 0
	for i := 0; i < len(text); {
		match, target, _ := m.labels.LongestPrefix(data)
		key, _ := target.(string)
		n := len(match)
		if n == 0 {
			_, n = utf8.DecodeRuneInString(data)
		}
		data = data[n:]
		if !valid {
			n = 0
			for range max(1, utf8.RuneCountInString(match)) {
				_, width := utf8.DecodeRuneInString(text[i+n:])
				n += width
			}
		}
		if key != "" && key != self && standalone(text, i, n) {
			out.WriteString(text[start:i])
			out.WriteString("[[wiki:" + key + "|" + text[i:i+n] + "]]")
			start = i + n
		}
		i += n
	}
	out.WriteString(text[start:])
}

// Do not reinterpret existing links, media, literal code, URLs, tags or
// email addresses as ordinary prose. A declaration is an opaque record.
var protectedText = regexp.MustCompile("(?s)\x60{3}.*?(?:\x60{3}|$)|~~~.*?(?:~~~|$)|\x60{2}.*?\x60{2}|\x60.*?(?:\x60|$)|" +
	`\[\[[^\]\n]*\]\]|!?\[[^\]\n]*\]\([^\n)]*\)|<[^>\n]*>|(?:https?://|www\.)[^\s<>]+|[\w.+-]+@[\w.-]+`)

func (m *mentionNode) link(text, self string) string {
	if isDeclaration(text) || m.labels == nil {
		return text
	}
	var out strings.Builder
	out.Grow(len(text))
	start := 0
	for _, protected := range protectedText.FindAllStringIndex(text, -1) {
		m.prose(&out, text[start:protected[0]], self)
		out.WriteString(text[protected[0]:protected[1]])
		start = protected[1]
	}
	m.prose(&out, text[start:], self)
	return out.String()
}

func (p *publicationPlan) mentionIndex() *mentionNode {
	root := &mentionNode{}
	for key, c := range p.current {
		if !c.page.Archived && c.page.Quality != "pending" {
			root.add(c.page.Title, key)
		}
	}
	for id, t := range p.schema.queued {
		for _, row := range instanceChoices(t.InstanceList) {
			parts := strings.Split(row, "|")
			c := p.identity[identity{id, entityName(parts[0])}]
			if c == nil || c.page.Archived || c.page.Quality == "pending" || p.current[c.page.PageKey] != c {
				continue
			}
			for _, alias := range parts[1:] {
				root.add(alias, c.page.PageKey)
			}
		}
	}
	return root
}

func (c *candidate) rewriteEntries(rewrite func(string) string) bool {
	changed := false
	for _, e := range c.entries {
		if text := rewrite(e.Text); text != e.Text {
			e.Text = text
			changed = true
		}
	}
	return changed
}

func (p *publicationPlan) linkMentions() {
	idx := p.mentionIndex()
	for key, c := range p.current {
		if c.keep || c.page.Archived {
			continue
		}
		if c.rewriteEntries(func(text string) string { return idx.link(text, key) }) {
			c.render()
		}
	}
}
