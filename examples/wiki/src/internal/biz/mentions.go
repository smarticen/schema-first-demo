package biz

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// An inline mention is a rendering of a quotation. The literal source
// fragment drives matching, conflict checks, feedback and indexing.
func quotedText(e *entry) string {
	if len(e.Support) == 0 || e.Support[0] == nil || e.Support[0].Excerpt == "" {
		return e.Text
	}
	first := e.Support[0].Excerpt
	for _, g := range e.Support[1:] {
		if g == nil || g.Excerpt != first {
			return e.Text
		}
	}
	return first
}

// The lookup is built over one frozen space. An ambiguous longest match
// consumes the name without falling back to a shorter, different subject.
type mentionNode struct {
	children map[rune]*mentionNode
	terminal bool
	target   string
}

func (m *mentionNode) add(label, key string) {
	label = strings.TrimSpace(label)
	if label == "" || strings.ContainsAny(label, "[]|\x60\r\n") || strings.ContainsAny(key, "[]|\r\n") {
		return
	}
	for _, r := range label {
		if m.children == nil {
			m.children = make(map[rune]*mentionNode)
		}
		if m.children[r] == nil {
			m.children[r] = &mentionNode{}
		}
		m = m.children[r]
	}
	if m.terminal && m.target != key {
		key = ""
	}
	m.terminal = true
	m.target = key
}

func (m *mentionNode) longest(s string) (int, string) {
	n, key := 0, ""
	for i, ch := range s {
		m = m.children[ch]
		if m == nil {
			break
		}
		if m.terminal {
			_, w := utf8.DecodeRuneInString(s[i:])
			n, key = i+w, m.target
		}
	}
	return n, key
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
	for i := 0; i < len(text); {
		n, key := m.longest(text[i:])
		if n == 0 {
			_, size := utf8.DecodeRuneInString(text[i:])
			out.WriteString(text[i : i+size])
			i += size
			continue
		}
		label := text[i : i+n]
		if key != "" && key != self && standalone(text, i, n) {
			out.WriteString("[[wiki:" + key + "|" + label + "]]")
		} else {
			out.WriteString(label)
		}
		i += n
	}
}

// Do not reinterpret existing links, media, literal code, URLs, tags or
// email addresses as ordinary prose. A declaration is an opaque record.
var protectedText = regexp.MustCompile("(?s)\x60{3}.*?(?:\x60{3}|$)|~~~.*?(?:~~~|$)|\x60{2}.*?\x60{2}|\x60.*?(?:\x60|$)|" +
	`\[\[[^\]\n]*\]\]|!?\[[^\]\n]*\]\([^\n)]*\)|<[^>\n]*>|(?:https?://|www\.)[^\s<>]+|[\w.+-]+@[\w.-]+`)

func (m *mentionNode) link(text, self string) string {
	if isDeclaration(text) || len(m.children) == 0 {
		return text
	}
	var out strings.Builder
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

func (p *publicationPlan) linkMentions() {
	idx := p.mentionIndex()
	for key, c := range p.current {
		if c.keep || c.page.Archived {
			continue
		}
		changed := false
		for _, e := range c.entries {
			text := idx.link(e.Text, key)
			if text != e.Text {
				e.Text = text
				changed = true
			}
		}
		if changed {
			c.render()
		}
	}
}
