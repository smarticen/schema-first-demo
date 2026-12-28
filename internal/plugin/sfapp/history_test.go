package sfapp

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
)

func historyResources(link bool) []*codegen.ResourceSpec {
	name, _ := codegen.NewResourceField("name", "string")
	target := &codegen.ResourceSpec{Name: "workspace", Table: "workspaces", Type: "Workspace", Starter: true, SoftDelete: true, Fields: []codegen.ResourceField{name}}
	text, _ := codegen.NewResourceField("title", "string")
	item := &codegen.ResourceSpec{Name: "document", Table: "documents", Type: "Document", Starter: true, SoftDelete: true, Fields: []codegen.ResourceField{text}}
	if link {
		ref, _ := codegen.NewResourceField("workspace_id", "string")
		ref.Reference = &codegen.ResourceReference{Name: target.Name, Type: target.Type, Table: target.Table}
		item.Fields = append(item.Fields, ref)
	}
	return []*codegen.ResourceSpec{target, item}
}

func TestServerHistoryAppendAndReview(t *testing.T) {
	if os.Getenv("SF_TEST_SERVER_SCHEMA") != "1" {
		t.Skip("set SF_TEST_SERVER_SCHEMA=1 to run Atlas using disposable PostgreSQL and MySQL databases")
	}
	for _, driver := range []string{"postgres", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			cfg := Config{Project: t.TempDir(), DB: driver}
			plain := historyResources(true)
			plain[1].Fields[1].Reference = nil
			for i, step := range []struct {
				resources  []*codegen.ResourceSpec
				migrations int
			}{
				{historyResources(false), 1},
				{historyResources(true), 2},      // New field and link.
				{plain, 3},                       // Preserve field, remove link.
				{historyResources(true), 4},      // Restore the link.
				{historyResources(false)[1:], 5}, // Remove field and referenced table.
				{historyResources(false)[1:], 5}, // No-op.
				{nil, 6},                         // Remove last table.
			} {
				next := t.TempDir()
				if err := renderProjectMigrations(next, cfg, step.resources); err != nil {
					t.Fatalf("revision %d: %v", i, err)
				}
				dir := filepath.Join(next, sqlRoot)
				files, err := os.ReadDir(filepath.Join(dir, "migrations"))
				if err != nil || len(files) != step.migrations+1 {
					t.Fatalf("revision %d history: %v %v", i, files, err)
				}
				if err := runGoTool(dir, "atlas", "migrate", "validate", "--dir", "file://migrations", "--dev-url", migration.DevURL(driver)); err != nil {
					t.Fatalf("revision %d: %v", i, err)
				}
				cfg.Project = next
			}
		})
	}
}

func TestHistoryRejectsMutation(t *testing.T) {
	if _, err := exec.LookPath("atlas"); err != nil {
		t.Skip("requires Atlas")
	}
	for _, action := range []string{"adopt", "different baseline", "corrupt", "append by hand", "metadata", "no-op", "type alias", "remap", "reuse column", "retarget"} {
		t.Run(action, func(t *testing.T) {
			cfg := Config{Project: t.TempDir(), DB: "postgres"}
			old := t.TempDir()
			resources := historyResources(true)
			quantity, _ := codegen.NewResourceField("quantity", "int64")
			resources[1].Fields = append(resources[1].Fields, quantity)
			var err error
			if action == "adopt" || action == "different baseline" {
				err = renderMigrations(old, cfg.DB, "", resources)
			} else {
				err = renderProjectMigrations(old, cfg, resources)
			}
			if err != nil {
				t.Fatal(err)
			}
			cfg.Project = old
			dir := filepath.Join(old, sqlRoot)
			mutate := func(name, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			switch action {
			case "corrupt":
				mutate("migrations/"+firstMigration, "SELECT 1;")
			case "append by hand":
				mutate("migrations/002_extra.sql", "SELECT 1;")
				if err := runGoTool(dir, "atlas", "migrate", "hash", "--dir", "file://migrations"); err != nil {
					t.Fatal(err)
				}
			case "metadata":
				mutate("crud-model.json", "{}")
			case "type alias":
				resources[1].Fields[2].Kind = "uint64"
			case "remap":
				resources[1].Fields[2].Column.ColumnName = "mass"
			case "reuse column":
				resources[1].Fields[2].Name = "mass"
			case "retarget":
				resources[1].Fields[1].Reference.Table = "unrelated"
			case "different baseline":
				resources = resources[:1]
			}
			read := func(root string) []byte {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(root, historyPrefix+"atlas.sum"))
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			sum := read(old)
			next := t.TempDir()
			err = renderProjectMigrations(next, cfg, resources)
			if action == "adopt" || action == "no-op" {
				if err != nil || !bytes.Equal(sum, read(next)) {
					t.Fatalf("history was rewritten: %v", err)
				}
			} else if err == nil || strings.Contains(err.Error(), "migrate diff") {
				t.Fatalf("invalid change must be rejected before diff: %v", err)
			}
			if !bytes.Equal(sum, read(old)) {
				t.Fatal("old checksum changed")
			}
		})
	}
}
