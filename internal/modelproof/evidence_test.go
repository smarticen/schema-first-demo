package modelproof

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/formal"
)

func TestEvidenceRoundTrip(t *testing.T) {
	p, err := Generate(serviceContract(), goLang)
	if err != nil {
		t.Fatal(err)
	}
	project, err := fs.Sub(formal.FS, "lean")
	if err != nil {
		t.Fatal(err)
	}
	files, marker, err := p.auditFiles()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "evidence")
	if err := exportEvidence(dir, project, files, marker); err != nil {
		t.Fatal(err)
	}
	if err := p.MatchEvidence(dir); err != nil {
		t.Fatal(err)
	}
	if err := exportEvidence(dir, project, files, marker); err == nil || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("existing evidence must not be replaced: %v", err)
	}
	script, err := os.ReadFile(filepath.Join(dir, "replay.sh"))
	if err != nil || !bytes.Contains(script, []byte(marker)) || bytes.Contains(script, []byte("@SF_AUDIT@")) {
		t.Fatalf("incorrect completion check %q: %v", script, err)
	}
	reject := func(t *testing.T, name string) {
		t.Helper()
		if err := p.MatchEvidence(dir); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("did not diagnose changed %s: %v", name, err)
		}
	}
	for _, name := range []string{
		"Application.lean", "Obligations.lean", "SfCore/ProtoSource.lean", "SfCore/ReadGo.lean",
		"lean-toolchain", "lakefile.lean", "descriptor.binpb", "reference.binpb", "entries.json", "replay.sh",
	} {
		t.Run(name, func(t *testing.T) {
			filename := filepath.Join(dir, name)
			orig, err := os.ReadFile(filename)
			if err != nil || len(orig) == 0 {
				t.Fatalf("empty input %s: %v", name, err)
			}
			changed := bytes.Clone(orig)
			changed[len(changed)-1] ^= 1
			if err = os.WriteFile(filename, changed, 0600); err != nil {
				t.Fatal(err)
			}
			reject(t, name)
			if err = os.WriteFile(filename, orig, 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
	if err := os.WriteFile(filepath.Join(dir, "node.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	reject(t, "node.json")
	if err := os.Remove(filepath.Join(dir, "node.json")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Application.lean")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reject(t, "Application.lean")
	// Even a link to an identical copy is outside a self-contained export.
	copyPath := filepath.Join(filepath.Dir(dir), "copy")
	if err := os.WriteFile(copyPath, p.Source, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(copyPath, path); err == nil {
		reject(t, "Application.lean")
	}
}
