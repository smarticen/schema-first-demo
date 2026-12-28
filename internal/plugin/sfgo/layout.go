package sfgo

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"text/template"
)

// RenderLayoutFile is shared by fresh plugin output and editable layouts.
func RenderLayoutFile(outRel string, raw []byte, data any) ([]byte, error) {
	t, err := template.New(outRel).Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", outRel, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render template %s: %w", outRel, err)
	}
	body := bytes.ReplaceAll(buf.Bytes(), []byte("\r\n"), []byte("\n"))
	if strings.HasSuffix(outRel, ".go") {
		formatted, err := format.Source(body)
		if err != nil {
			return nil, fmt.Errorf("format %s: %w", outRel, err)
		}
		body = formatted
	}
	return body, nil
}
