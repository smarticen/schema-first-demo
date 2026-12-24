package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckLayers(t *testing.T) {
	root := t.TempDir()
	mod := "example.com/demo"

	mustWrite := func(rel, content string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Clean files
	mustWrite("internal/biz/todo.go", "package biz\nimport _ \"example.com/demo/api/todo/v1\"\n")
	mustWrite("internal/service/todo.go", "package service\nimport _ \"example.com/demo/internal/biz\"\n")
	mustWrite("internal/data/todo.go", "package data\nimport _ \"example.com/demo/internal/biz\"\n")

	v, err := CheckLayers(root, mod)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 0 {
		t.Fatalf("expected 0 violations, got %v", v)
	}

	// Inject violations in all 3 layers
	mustWrite("internal/service/bad.go", "package service\nimport _ \"example.com/demo/internal/data\"\n")
	mustWrite("internal/biz/bad.go", "package biz\nimport _ \"example.com/demo/internal/service\"\n")
	mustWrite("internal/data/bad.go", "package data\nimport _ \"example.com/demo/api/todo/v1\"\n")

	v, err = CheckLayers(root, mod)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 3 {
		t.Fatalf("expected 3 violations, got %d: %v", len(v), v)
	}
	joined := v[0].String() + v[1].String() + v[2].String()
	for _, want := range []string{"service", "biz", "data"} {
		if !strings.Contains(joined, "["+want+"]") {
			t.Errorf("missing %s violation in %s", want, joined)
		}
	}
}
