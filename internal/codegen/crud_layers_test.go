package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCRUDLayerUpdatesPreserveEdits(t *testing.T) {
	root := t.TempDir()
	name := "internal/data/sql/queries/item.sql"
	path := filepath.Join(root, name)
	render := func(body string) error {
		l, err := loadCRUDLayers(root)
		if err != nil {
			return err
		}
		if err = l.plan(name, []byte(body)); err != nil {
			return err
		}
		return l.write()
	}
	read := func() string {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	for _, text := range []string{"SELECT id", "SELECT id, name"} {
		if err := render(text); err != nil || read() != text {
			t.Fatalf("update %v", err)
		}
	}
	const custom = "SELECT id, name FROM items"
	if err := os.WriteFile(path, []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	if err := render("SELECT id, name"); err != nil || read() != custom {
		t.Fatalf("untouched model erased edits: %v", err)
	}
	if err := render("SELECT id, name, author"); err == nil || !strings.Contains(err.Error(), "local changes") || read() != custom {
		t.Fatalf("missing conflict: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := render("SELECT id, name, author"); err != nil || read() != "SELECT id, name, author" {
		t.Fatalf("regenerate: %v", err)
	}
}
