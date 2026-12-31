package migration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
)

func TestMySQLRenameReference(t *testing.T) {
	// Long names exercise the same hash-based identifier shortening as DDL.
	before, after := "parent_"+strings.Repeat("a", 55), "parent_"+strings.Repeat("b", 55)
	ref := Rename{Table: "members", Before: before, After: after, Old: Column{Kind: "string", Reference: "members", Required: true}}
	for _, active := range []bool{false, true} {
		ref.Old.Composite = active
		stmt, err := mysqlRenameSQL(ref)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"DROP CHECK " + codegen.MySQLResourceObject("required", "members", before),
			"CHANGE COLUMN `" + before + "` `" + after + "`",
			"MODIFY COLUMN " + codegen.MySQLResourceObject("external", before),
			"RENAME COLUMN " + codegen.MySQLResourceObject("external", before) + " TO " + codegen.MySQLResourceObject("external", after),
		} {
			if !strings.Contains(stmt, want) {
				t.Fatalf("missing %s in %s", want, stmt)
			}
		}
		if strings.Contains(stmt, codegen.MySQLResourceObject("active", before)) != active || strings.Contains(stmt, "DROP COLUMN") {
			t.Fatalf("unexpected generated column operation: %s", stmt)
		}
	}
	ref.After = "invalid`alias"
	if _, err := mysqlRenameSQL(ref); err == nil {
		t.Fatal("accepted an invalid column name")
	}
}

func TestMySQLRenameReferenceReplay(t *testing.T) {
	testRenameReferenceReplay(t, "mysql")
}

func TestPostgresRenameReferenceReplay(t *testing.T) {
	testRenameReferenceReplay(t, "postgres")
}

func testRenameReferenceReplay(t *testing.T, driver string) {
	if os.Getenv("SF_TEST_SERVER_SCHEMA") != "1" {
		t.Skip("set SF_TEST_SERVER_SCHEMA=1 to replay using disposable databases")
	}
	// Include both forms of self-reference (with and without an active
	// generated key), a regular foreign key and a composite unique index.
	model := func(suffix string) []*codegen.ResourceSpec {
		node := &codegen.ResourceSpec{Table: "nodes", ResourceType: "api.example.com/Node", SoftDelete: true}
		owner := &codegen.ResourceSpec{Table: "owners", ResourceType: "api.example.com/Owner", SoftDelete: true}
		for i, name := range []string{"parent", "peer", "manager", "owner"} {
			f, _ := codegen.NewResourceField(name+suffix, "string")
			f.Number = int32(i + 1)
			f.Reference = &codegen.ResourceReference{Table: node.Table}
			if name == "owner" {
				f.Reference.Table, f.Column.Unique, f.Required = owner.Table, true, true
			}
			if i < 2 {
				f.Required = true
				node.UniqueTogether = append(node.UniqueTogether, f.Column.ColumnName)
			}
			node.Fields = append(node.Fields, f)
		}
		return []*codegen.ResourceSpec{owner, node}
	}
	work := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("atlas", args...)
		cmd.Dir = work
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("atlas %s: %v: %s", args[1], err, out)
		}
	}
	old, current := model("_id"), model("_new_id")
	project := Project(driver, current)
	plan, err := Evolve(Project(driver, old), &project, current)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, "migrations"), 0755); err != nil {
		t.Fatal(err)
	}
	writeSchema := func(path string, resources []*codegen.ResourceSpec, extra string) {
		t.Helper()
		schema, err := codegen.ServerSchema(driver, "", resources)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, path), append(schema, extra...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeSchema("migrations/001_create.sql", old, `
INSERT INTO owners (id, created_at, updated_at) VALUES ('a', '', ''), ('b', '', '');
INSERT INTO nodes (id, created_at, updated_at, parent_id, peer_id, owner_id) VALUES ('x', '', '', 'x', 'x', 'a');
INSERT INTO nodes (id, created_at, updated_at, parent_id, peer_id, manager_id, owner_id) VALUES ('y', '', '', 'x', 'y', 'x', 'b');`)
	writeSchema("target.sql", current, "")
	run("migrate", "hash", "--dir", "file://migrations")
	if err := plan.StageServerChange(work, driver, "target.sql"); err != nil {
		t.Fatal(err)
	}
	// Verify the original relationships survived by adding a data assertion
	// only to this temporary replay, never to the generated application.
	const check = `CREATE TABLE keys_preserved (matched INT NOT NULL CHECK (matched = 4));
INSERT INTO keys_preserved SELECT COUNT(*) FROM information_schema.table_constraints
WHERE table_name = 'nodes' AND constraint_type = 'FOREIGN KEY';
CREATE TABLE values_preserved (matched INT NOT NULL CHECK (matched = 2));
INSERT INTO values_preserved SELECT COUNT(*) FROM nodes
WHERE parent_new_id = 'x' AND peer_new_id = id AND
    ((id = 'x' AND owner_new_id = 'a') OR (id = 'y' AND owner_new_id = 'b' AND manager_new_id = 'x'));`
	if err := os.WriteFile(filepath.Join(work, "migrations/99999999999999_check.sql"), []byte(check), 0600); err != nil {
		t.Fatal(err)
	}
	run("migrate", "hash", "--dir", "file://migrations")
	run("migrate", "validate", "--dir", "file://migrations", "--dev-url", DevURL(driver))
}
