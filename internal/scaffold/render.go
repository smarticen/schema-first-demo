package scaffold

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"text/template"
)

// Funcs contains only general text operations. Language runtimes, SQL and
// descriptor-specific helpers belong to the generators that need them.
func Funcs() template.FuncMap {
	return template.FuncMap{
		"lower":    strings.ToLower,
		"upper":    strings.ToUpper,
		"pascal":   PascalName,
		"snake":    Snake,
		"join":     strings.Join,
		"quote":    func(s string) string { return fmt.Sprintf("%q", s) },
		"quoteAll": quoteAll,
		"toJSON":   toJSONValue,
		"fail":     func(msg string) (string, error) { return "", fmt.Errorf("%s", msg) },
	}
}

func Render(name string, raw []byte, data any) ([]byte, error) {
	t, err := template.New(name).Funcs(Funcs()).Option("missingkey=error").Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

func toJSONValue(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func quoteAll(items []string) []string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

func Snake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			prev := s[i-1]
			if prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9' {
				b.WriteByte('_')
			} else if i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z' {
				b.WriteByte('_')
			}
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// PascalName converts a separated identifier to a type name.
func PascalName(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == '.' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		runes := []rune(p)
		b.WriteString(strings.ToUpper(string(runes[:1])))
		b.WriteString(strings.ToLower(string(runes[1:])))
	}
	return b.String()
}
