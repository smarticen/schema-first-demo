package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeDraftFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestDraftRequiresSQLAndSafeNames(t *testing.T) {
	for _, tc := range []struct{ target, db, name, fields, reason string }{
		{"go", "none", "item", "label:string", "requires target"},
		{"typescript", "sqlite", "item", "label:string", "requires target"},
		{"go", "sqlite", "../item", "label:string", "invalid resource"},
		{"go", "sqlite", "item;drop table todos", "label:string", "invalid resource"},
		{"go", "sqlite", "sqlite_meta", "label:string", "SQLite reserves"},
		{"go", "sqlite", "item", "title);drop table todos;--:string", "invalid field"},
		{"go", "sqlite", "item", "label:string);drop table todos;--", "unsupported field type"},
		{"go", "sqlite", "item", "name:string,Name:bool", "duplicate"},
		{"go", "sqlite", "item", "created_at:string", "reserved field"},
	} {
		root := t.TempDir()
		writeDraftFixture(t, filepath.Join(root, "sf.yaml"), "name: demo\ngo_module: example.com/demo\ntarget: "+tc.target+"\ndb: "+tc.db+"\n")
		err := addResource(root, tc.name, tc.fields, true, true)
		if err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("expected %q for %#v, got %v", tc.reason, tc, err)
		}
		if files, err := os.ReadDir(root); err != nil || len(files) != 1 {
			t.Errorf("failed draft wrote files: %v %v", files, err)
		}
	}
}

func TestAddTypeScriptResourceUsesManagedPackages(t *testing.T) {
	root := t.TempDir()
	writeDraftFixture(t, filepath.Join(root, "sf.yaml"), "name: demo\ntarget: typescript\n")
	if err := AddResource(root, "book", "title:string", true); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"book.proto", "error_reason.proto"} {
		raw, err := os.ReadFile(filepath.Join(root, "proto/api/book/v1", file))
		if err != nil || strings.Contains(string(raw), "go_package") || strings.Contains(string(raw), "generated.local") {
			t.Fatalf("unexpected TypeScript metadata: %s %v", raw, err)
		}
		if file == "book.proto" && !strings.Contains(string(raw), "TARGET_LANGUAGE_TYPESCRIPT") {
			t.Fatal("missing TypeScript deployment")
		}
	}
	if _, err := os.Stat(migrationDir(root)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("default add unexpectedly created SQL")
	}
}

func TestDraftProtectsHistoryAndRollsBack(t *testing.T) {
	root := t.TempDir()
	writeDraftFixture(t, filepath.Join(root, "sf.yaml"), "name: demo\ngo_module: example.com/demo\ndb: sqlite\n")
	dir := migrationDir(root)
	first := filepath.Join(dir, "001_create.sql")
	writeDraftFixture(t, first, "CREATE TABLE other(id TEXT PRIMARY KEY);")
	add := func() error { return addResource(root, "item", "label:string", true, true) }
	if err := add(); err == nil || !strings.Contains(err.Error(), "atlas.sum") {
		t.Fatalf("missed missing checksum: %v", err)
	}
	hash := func() {
		t.Helper()
		if _, err := atlas(root, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
			t.Fatal(err)
		}
	}
	hash()
	writeDraftFixture(t, first, "CREATE TABLE changed(id INTEGER);")
	if err := add(); err == nil {
		t.Fatal("accepted checksum mismatch")
	}
	// A checked history may include DML. Drafting must never replay it.
	writeDraftFixture(t, first, "UPDATE missing_table SET value=1;")
	hash()
	external := t.TempDir()
	link := apiRoot(root)
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		// Directory junctions exercise the same escape without symlink privileges.
		cmd := exec.CommandContext(t.Context(), "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"New-Item -ItemType Junction -Path api -Target $env:SF_TEST_TARGET -ErrorAction Stop")
		cmd.Dir = filepath.Dir(link)
		cmd.Env = append(os.Environ(), "SF_TEST_TARGET="+external)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("create junction: %v\n%s", err, out)
		}
	} else if err := os.Symlink(external, link); err != nil {
		t.Fatal(err)
	}
	target, err := os.Stat(external)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(link); err != nil || !os.SameFile(info, target) {
		t.Fatalf("api does not point outside the project: %v", err)
	}
	if err := add(); err == nil {
		t.Fatal("accepted output symlink escaping the project")
	}
	if files, err := os.ReadDir(external); err != nil || len(files) > 0 {
		t.Fatal("wrote outside the project")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "001_create.sql")
	unrelated := filepath.Join(root, "proto/api/item/v1/item.proto")
	if err := createResourceFiles(root, []resourceFile{{unrelated, []byte("new")}, {existing, []byte("replacement")}}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("did not reject existing migration: %v", err)
	}
	if b, err := os.ReadFile(existing); err != nil || string(b) != "UPDATE missing_table SET value=1;" {
		t.Fatalf("changed history: %s %v", b, err)
	}
	if _, err := os.Stat(unrelated); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial resource after failure: %v", err)
	}
	if err := add(); err != nil {
		t.Fatalf("draft creation must not execute migrations: %v", err)
	}
}

func TestSQLiteReplaysUseIndependentAtlasLocks(t *testing.T) {
	root := t.TempDir()
	dir := migrationDir(root)
	writeDraftFixture(t, filepath.Join(dir, "001_create.sql"), "CREATE TABLE items (id INTEGER PRIMARY KEY);")
	if _, err := atlas(root, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
		t.Fatal(err)
	}
	const parallel = 6
	errs := make(chan error, parallel)
	for range parallel {
		go func() {
			_, _, err := replaySQLite(dir, "items")
			errs <- err
		}()
	}
	for range parallel {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}
