package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Keep one searchable part per nonempty physical line. Do not re-encode JSON:
// field order, number spelling and escaped strings belong to the original.
func parseEventLog(ctx context.Context, name string, raw []byte, d *Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return errors.New("日志须使用 UTF-8 文本")
	}
	structured := !strings.EqualFold(filepath.Ext(name), ".log")
	d.MIME = "text/plain"
	if structured {
		d.MIME = "application/x-ndjson"
	}
	n := 0
	for line := range bytes.Lines(bytes.TrimPrefix(raw, []byte("\ufeff"))) {
		n++
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if len(d.Parts) >= maxParts {
			return errLimit
		}
		if structured && !json.Valid(line) {
			return fmt.Errorf("第 %d 行不是有效的 JSON，请每行填写一条记录", n)
		}
		d.add(string(line), fmt.Sprintf("line=%d", n))
	}
	return nil
}
