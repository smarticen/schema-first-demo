package ingest

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestEventLogParserCancellation(t *testing.T) {
	checkParserCancellation(t, parseEventLog)
}

func TestEventLogParser(t *testing.T) {
	for _, file := range []struct{ name, mime, first, last string }{
		{"service.LOG", "text/plain", "任务开始", "ERR_RETRY_44 连接超时"},
		{"trace.jsonl", "application/x-ndjson", `{"seq":9007199254740993}`, `{"msg":"ERR_RETRY_44","n":1.00}`},
		{"trace.NDJSON", "application/x-ndjson", `{"ok":true}`, `{"msg":"含有\\n的消息"}`},
	} {
		t.Run(file.name, func(t *testing.T) {
			src := "\ufeff" + file.first + "\r\n  \r\n" + file.last
			raw := []byte(src)
			doc, err := Parse(t.Context(), file.name, raw)
			require(t, err)
			want := []Part{{file.first, "line=1"}, {file.last, "line=3"}}
			if !Supported(file.name) || !SelfContained(file.name) || doc.MIME != file.mime ||
				!slices.Equal(doc.Parts, want) || len(doc.Images) != 0 || string(raw) != src {
				t.Fatalf("unexpected log: %+v", doc)
			}
			if Locate(file.last, doc.Parts[1].Locator, "#line=3") != file.last || Locate(file.last, doc.Parts[1].Locator, "line=2") != "" {
				t.Fatal("line selection drifted")
			}
		})
	}
	for _, raw := range []string{"{}\n\nsecret raw content", "{}\n\n{}{}", "{}\n\n[1,"} {
		doc, err := Parse(t.Context(), "events.jsonl", []byte(raw))
		if err == nil || doc != nil || !strings.Contains(err.Error(), "第 3 行") || strings.Contains(err.Error(), "secret") {
			t.Fatalf("expected whole file rejection with line number, got %v %v", doc, err)
		}
	}
	for _, raw := range [][]byte{{0xff}, {'a', 0, 'b'}, []byte("\n \r\n")} {
		if doc, err := Parse(t.Context(), "events.log", raw); err == nil || doc != nil {
			t.Fatalf("accepted invalid log: %+v", doc)
		}
	}
	if _, err := Parse(t.Context(), "events.log", bytes.Repeat([]byte("entry\n"), maxParts+1)); !errors.Is(err, errLimit) {
		t.Fatalf("part limit: %v", err)
	}
}
