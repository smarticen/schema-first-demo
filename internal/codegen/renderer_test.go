package codegen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/templates"
)

func TestTemplateOverridePaths(t *testing.T) {
	dir := t.TempDir()
	const key = "models/embeddinggemma2.yml.tmpl"
	want, err := RenderTemplate("", key, nil)
	if err != nil {
		t.Fatal(err)
	}
	flat := filepath.Base(key)
	if err := os.WriteFile(filepath.Join(dir, flat), []byte("flat override"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := RenderTemplate(dir, key, nil); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("flat override affected %s: %v", key, err)
	}
	if _, err := RenderTemplate(dir, flat, nil); err == nil {
		t.Fatal("accepted a template key without a target")
	}
	if err := os.MkdirAll(filepath.Join(dir, key), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := RenderTemplate(dir, key, nil); err == nil || !strings.Contains(err.Error(), key) {
		t.Fatalf("expected an unreadable template error for %s, got %v", key, err)
	}
}

func TestTemplateChanged(t *testing.T) {
	const key = "sql/resource_migration.sql.tmpl"
	dir := t.TempDir()
	check := func(want bool) {
		t.Helper()
		if changed, err := TemplateChanged(dir, key); err != nil || changed != want {
			t.Errorf("TemplateChanged = %t, %v, want %t", changed, err, want)
		}
	}
	check(false)
	source, err := templates.ReadCodegen(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, key)
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, source, 0600); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(true)
}
