package migration

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestSourceSQLDirIsolatesSiblingDialects(t *testing.T) {
	tree := fstest.MapFS{"schema/sql/postgres/migrations/001_index.sql": {}}
	check := func(want string) {
		t.Helper()
		got, err := SourceSQLDir(tree, "sqlite")
		if err != nil || got != want {
			t.Fatalf("source %q, %v, want %q", got, err, want)
		}
	}
	check("schema/sql/sqlite")
	tree["schema/sql/migrations/001_notes.sql"] = &fstest.MapFile{}
	check("schema/sql")
}

func TestAssembleHistory(t *testing.T) {
	const base = "schema/sql/sqlite/migrations"
	tree := fstest.MapFS{
		"schema/sql/migrations/001_notes/010_tables.sql": {Data: []byte("A\r\n")},
		"schema/sql/migrations/001_notes/030_views.sql":  {Data: []byte("C")},
		base + "/001_notes/020_index.sql":                {Data: []byte("B\n")},
		base + "/002_next.sql":                           {Data: []byte("D")},
		base + "/atlas.sum":                              {Data: []byte("checksum")},
	}
	dest := t.TempDir()
	if err := AssembleHistory(tree, base, dest); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"001_notes.sql": "A\r\nB\nC", "002_next.sql": "D", "atlas.sum": "checksum"} {
		b, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(b) != want {
			t.Fatalf("%s: %q (%v)", name, b, err)
		}
	}
	for _, file := range []string{"001_notes.sql", "001_notes/010_tables.sql"} {
		tree[base+"/"+file] = &fstest.MapFile{}
		if err := AssembleHistory(tree, base, t.TempDir()); err == nil {
			t.Fatalf("accepted conflicting %s", file)
		}
		delete(tree, base+"/"+file)
	}
}
