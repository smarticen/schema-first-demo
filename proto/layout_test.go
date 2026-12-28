package sfproto_test

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sfproto "schema-first-demo/proto"
)

// Each independent application owns its own proto/ root. In particular,
// fixtures, vendored options, and config sources must not leak into internal/.
func TestCanonicalSourceRoots(t *testing.T) {
	root := os.DirFS("..")
	err := fs.WalkDir(root, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			switch e.Name() {
			case ".git", ".lake", "node_modules", "out", "bin", "dist", ".sf", ".cache":
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, "internal/") {
			switch filepath.Ext(name) {
			case ".js", ".mjs", ".cjs", ".jsx", ".ts", ".tsx", ".astro":
				t.Errorf("move %s to the owning application, template, tool or test", name)
			}
		}
		if strings.HasSuffix(name, ".proto") {
			parts := strings.Split(name, "/")
			inExample := len(parts) >= 4 && parts[0] == "examples" && parts[2] == "proto"
			if !inExample && !strings.HasPrefix(name, "proto/testdata/") {
				rel, framework := strings.CutPrefix(name, "proto/")
				if _, err := fs.Stat(sfproto.FS, rel); !framework || err != nil {
					t.Errorf("move %s to the owning application's proto/ tree", name)
				}
			}
		}
		if strings.HasSuffix(name, ".pb.go") && !strings.HasPrefix(name, "gen/go/") {
			t.Errorf("unexpected framework Go binding %s", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Regenerate outside the checkout. Compare in both directions so a removed
// source cannot leave an orphan binding that still registers its extensions.
func TestGoBindingsCurrent(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	out := t.TempDir()
	cmd := exec.Command("buf", "generate", "--output", out)
	cmd.Dir = ".."
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("buf generate: %v\n%s", err, log)
	}
	expected := os.DirFS(filepath.Join(out, "gen/go"))
	actual := os.DirFS("../gen/go")
	want := bindings(t, expected)
	got := bindings(t, actual)
	if len(want) != 3 {
		t.Fatalf("expected bindings for sf.v1, sf.arch.v2 and errors, got %d", len(want))
	}
	for name, data := range want {
		if !bytes.Equal(data, got[name]) {
			t.Errorf("stale binding gen/go/%s, run task proto:generate", name)
		}
		delete(got, name)
	}
	for name := range got {
		t.Errorf("orphan binding gen/go/%s", name)
	}
}

func bindings(t *testing.T, source fs.FS) map[string][]byte {
	t.Helper()
	result := map[string][]byte{}
	err := fs.WalkDir(source, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !strings.HasSuffix(name, ".pb.go") {
			return nil
		}
		result[name], err = fs.ReadFile(source, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
