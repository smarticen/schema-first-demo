package ingest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestParserTimeout(t *testing.T) {
	const fallback = 30 * time.Second
	for value, want := range map[string]time.Duration{
		"": fallback, "300": fallback, "-1s": fallback, "0s": fallback, "6m": fallback,
		" 1m20s ": 80 * time.Second, "5m": 5 * time.Minute,
	} {
		t.Setenv("WIKI_OFFICE_TIMEOUT", value)
		if got := parserTimeout("WIKI_OFFICE_TIMEOUT", fallback); got != want {
			t.Fatalf("%q timeout %v, want %v", value, got, want)
		}
	}
}

func TestParserFilesReleasedOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdftotext")
	err := withParserDir(ctx, cmd, func(dir string) error {
		require(t, os.WriteFile(filepath.Join(dir, "partial"), []byte("pending"), 0600))
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) || cmd.Dir == "" {
		t.Fatal(cmd.Dir, err)
	}
	if _, err := os.Stat(cmd.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("parser directory survived cancellation", err)
	}
}
