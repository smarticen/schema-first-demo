package ingest

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

// The connector still owns the input when the parser returns. A canceled
// request must never publish a partial document or consume its input.
func checkParserCancellation(t *testing.T, parse Parser) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	raw := []byte("sample")
	doc := &Document{}
	if err := parse(ctx, "sample", raw, doc); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled parse: %v", err)
	}
	if !bytes.Equal(raw, []byte("sample")) || len(doc.Parts) != 0 || len(doc.Images) != 0 {
		t.Fatal("canceled parse modified data")
	}
}
