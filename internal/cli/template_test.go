package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"schema-first-demo/templates"
)

func TestExportPreservesTemplatePaths(t *testing.T) {
	dir := t.TempDir()
	if err := ExportTemplates(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := templates.Walk("codegen", func(name string, source []byte) error {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(source, data) {
			t.Errorf("export changed %s: %v", name, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
