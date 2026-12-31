package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelAddsRelatedTables(t *testing.T) {
	if findAtlasBin() == "" {
		t.Skip("requires Atlas")
	}
	fixture := func(t *testing.T) (string, *ProjectConfig, []*resourceSpec) {
		t.Helper()
		model := referenceModel(t)
		root := t.TempDir()
		putFixture(t, root, "go.mod", "module example.com/model")
		putFixture(t, root, "proto/model/directory/v1/directory.proto", "// compact source")
		cfg := &ProjectConfig{DB: "sqlite", Name: "directory"}
		if err := publishInitialMigration(root, migrationDir(root), "", model[1:]); err != nil {
			t.Fatal(err)
		}
		return root, cfg, model
	}
	t.Run("append and replay", func(t *testing.T) {
		root, cfg, resources := fixture(t)
		dir := migrationDir(root)
		initial := filepath.Join(dir, "001_create_people.sql")
		old := fixtureContent(t, initial)
		newFile := filepath.Join(dir, "002_add_resources.sql")
		sum := filepath.Join(dir, "atlas.sum")
		digest := fixtureContent(t, sum)
		if _, _, err := inspectResourceHistory(root, cfg, resources, false); err != nil || fileExists(newFile) || fixtureContent(t, sum) != digest {
			t.Fatalf("read-only replay published a migration: %v", err)
		}
		url := "sqlite://" + filepath.ToSlash(filepath.Join(root, "dev.db"))
		if err := applyHistory(root, dir, url, ""); err != nil {
			t.Fatal(err)
		}
		db := referenceDB(t, filepath.Join(root, "dev.db"), nil)
		if _, err := db.Exec("INSERT INTO people (id,created_at,updated_at) VALUES ('person', '', '')"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := inspectResourceHistory(root, cfg, resources, true); err != nil {
			t.Fatal(err)
		}
		if fixtureContent(t, initial) != old || !strings.Contains(fixtureContent(t, newFile), "sf_reference_in_use") {
			t.Fatal("lost history or relationship triggers")
		}
		if err := applyHistory(root, dir, url, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO entries (id,owner,created_at,updated_at) VALUES ('entry','person','','')"); err != nil {
			t.Fatalf("original data did not survive additive migration: %v", err)
		}
		if _, err := db.Exec("DELETE FROM people WHERE id='person'"); err == nil || !strings.Contains(err.Error(), "sf_reference_in_use") {
			t.Fatal("added child did not protect parent", err)
		}
		digest = fixtureContent(t, sum)
		if _, _, err := inspectResourceHistory(root, cfg, resources, true); err != nil || fixtureContent(t, sum) != digest {
			t.Fatal("not idempotent", err)
		}
	})
	for _, name := range []string{"manual SQL", "bad checksum", "drift plus addition", "renamed parent", "template override"} {
		t.Run(name, func(t *testing.T) {
			root, cfg, resources := fixture(t)
			dir := migrationDir(root)
			first := filepath.Join(dir, "001_create_people.sql")
			switch name {
			case "manual SQL", "bad checksum":
				writeDraftFixture(t, first, fixtureContent(t, first)+"\n-- local edit\n")
				if name == "manual SQL" {
					if _, err := atlas(root, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
						t.Fatal(err)
					}
				}
			case "drift plus addition":
				resources[1].Fields[0].Column.Unique = true
			case "renamed parent":
				resources[1].Table = "staff"
			case "template override":
				putFixture(t, root, "sql/resource_migration.sql.tmpl", "-- custom SQL")
			}
			before := fixtureContent(t, first)
			sum, err := os.ReadFile(filepath.Join(dir, "atlas.sum"))
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := inspectResourceHistory(root, cfg, resources, true); err == nil {
				t.Fatal("expected review for changed model or handwritten history")
			}
			after, err := os.ReadFile(filepath.Join(dir, "atlas.sum"))
			if err != nil || !bytes.Equal(sum, after) || before != fixtureContent(t, first) || fileExists(filepath.Join(dir, "002_add_resources.sql")) {
				t.Fatal("changed a protected history")
			}
		})
	}
}

func TestCheckGeneratedCRUDPaths(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	const service = "book/v1/book.proto"
	putFixture(t, root, "proto/api/notes/v1/notes.proto", "// handwritten service")
	putFixture(t, root, "internal/service/book.go", "// handwritten method")
	if err := checkGenerated(root, "web"); err != nil {
		t.Fatal(err)
	}
	putFixture(t, root, crudContracts, `{"book/v1/book.proto":"example"}`)
	putFixture(t, root, standardProto.api+"/"+service, "// generated contract")
	putFixture(t, root, "internal/service/crud_helpers_gen.go", "// generated helpers")
	putFixture(t, root, "internal/biz/statements_gen.go", "// generated sqlc port")
	putFixture(t, root, "internal/queries/querier.go", "// generated sqlc interface")
	err := checkGenerated(root, "web")
	if err == nil || !strings.Contains(err.Error(), service) || !strings.Contains(err.Error(), "crud_helpers_gen.go") ||
		!strings.Contains(err.Error(), "statements_gen.go") || !strings.Contains(err.Error(), "querier.go") ||
		strings.Contains(err.Error(), "notes.proto") {
		t.Fatalf("unexpected generated file set: %v", err)
	}
}
