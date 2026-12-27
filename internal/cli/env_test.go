package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureBufProtovalidateDep(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "buf.yaml")
	if err := os.WriteFile(path, []byte("version: v2\ndeps:\n  - buf.build/googleapis/googleapis\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, err := EnsureBufProtovalidateDep(dir)
	if err != nil || !added {
		t.Fatalf("first call: added=%v err=%v", added, err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "  - "+bufProtovalidateDep+"\n") {
		t.Fatalf("dependency not inserted under deps:\n%s", string(raw))
	}
	if strings.Count(string(raw), "deps:") != 1 {
		t.Fatalf("expected a single deps section:\n%s", string(raw))
	}
	added, err = EnsureBufProtovalidateDep(dir)
	if err != nil || added {
		t.Fatalf("second call must be a no-op: added=%v err=%v", added, err)
	}
}

func TestEnsureBufProtovalidateDepInlineAndMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "buf.yaml")
	if err := os.WriteFile(path, []byte("version: v2\ndeps: [buf.build/googleapis/googleapis]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if added, err := EnsureBufProtovalidateDep(dir); err != nil || !added {
		t.Fatalf("inline call: added=%v err=%v", added, err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "buf.build/googleapis/googleapis, "+bufProtovalidateDep) {
		t.Fatalf("unexpected inline deps:\n%s", string(raw))
	}

	empty := t.TempDir()
	if added, err := EnsureBufProtovalidateDep(empty); err != nil || added {
		t.Fatalf("missing buf.yaml must be a no-op: added=%v err=%v", added, err)
	}
}

func TestBufLockNeedsUpdate(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("buf.yaml", "version: v2\ndeps:\n  - buf.build/googleapis/googleapis\n  - "+bufProtovalidateDep+"\n")
	if !bufLockNeedsUpdate(dir) {
		t.Fatal("missing buf.lock must require an update")
	}
	write("buf.lock", "version: v2\ndeps:\n  - name: buf.build/googleapis/googleapis\n")
	if !bufLockNeedsUpdate(dir) {
		t.Fatal("buf.lock lacking a declared dependency must require an update")
	}
	write("buf.lock", "version: v2\ndeps:\n  - name: buf.build/googleapis/googleapis\n  - name: "+bufProtovalidateDep+"\n")
	if bufLockNeedsUpdate(dir) {
		t.Fatal("up-to-date buf.lock must not require an update")
	}
}

func TestSyncCompileTimeProtosWritesSourcesOnly(t *testing.T) {
	dir := t.TempDir()
	if err := SyncCompileTimeProtos(dir, "example.com/demo"); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(dir, "proto/third_party"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if strings.HasSuffix(path, ".go") {
			t.Errorf("sync must not write generated Go under third_party: %s", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		found[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"proto/third_party/sf/v1/options.proto", "proto/third_party/errors/errors.proto"} {
		if !found[want] {
			t.Errorf("missing synced source %s", want)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "proto/third_party/sf/v1/options.proto"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `option go_package = "example.com/demo/api/sf/v1;sfv1";`) {
		t.Fatalf("generated project go_package was not rewritten:\n%s", raw)
	}
}
