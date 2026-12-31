package migration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
)

func TestServerTableRenameNames(t *testing.T) {
	before, after := strings.Repeat("a", 60), strings.Repeat("b", 61)
	p := &Evolution{Tables: []TableRename{{Before: before, After: after}}}
	stmt, err := p.serverTableRenameSQL("postgres")
	if err != nil || !strings.Contains(stmt, before[:58]+"_pkey") || !strings.Contains(stmt, after[:58]+"_pkey") ||
		strings.Contains(stmt, "sf_target__") {
		t.Fatalf("unexpected PostgreSQL name changes: %s %v", stmt, err)
	}
	p.Tables[0].Target = true
	for _, driver := range []string{"postgres", "mysql"} {
		stmt, err := p.serverTableRenameSQL(driver)
		if err != nil || !strings.Contains(stmt, codegen.ServerResourceObject(driver, "target", before)) ||
			!strings.Contains(stmt, codegen.ServerResourceObject(driver, "target", after)) {
			t.Fatalf("unexpected target key rename: %s %v", stmt, err)
		}
	}
	p.Tables[0].After = "invalid;DROP"
	if _, err := p.serverTableRenameSQL("mysql"); err == nil {
		t.Fatal("accepted invalid table name")
	}
}

// The child was added after the parent. Its FK pins the target key Atlas
// added to the existing table, which must survive a subsequent table rename.
func TestServerTableRenameReplay(t *testing.T) {
	if os.Getenv("SF_TEST_SERVER_SCHEMA") != "1" {
		t.Skip("set SF_TEST_SERVER_SCHEMA=1 for disposable PostgreSQL and MySQL instances")
	}
	for _, driver := range []string{"postgres", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			testServerTableRename(t, driver)
		})
	}
}

func testServerTableRename(t *testing.T, driver string) {
	ref := func(number int32, name, table string) codegen.ResourceField {
		f, _ := codegen.NewResourceField(name, "string")
		f.Number, f.Required = number, true
		f.Reference = &codegen.ResourceReference{Table: table}
		return f
	}
	model := func(table, owner, child string) []*codegen.ResourceSpec {
		task := &codegen.ResourceSpec{Table: table, SoftDelete: true, ResourceType: "api.example.com/Task",
			Fields: []codegen.ResourceField{ref(1, "project_id", "projects"), ref(2, owner, "members")}}
		if table == "work_items" {
			task.Identity, task.ResourceType = task.ResourceType, "api.example.com/WorkItem"
		}
		return []*codegen.ResourceSpec{
			{Table: "projects", ResourceType: "api.example.com/Project", SoftDelete: true}, {Table: "members", ResourceType: "api.example.com/Member", SoftDelete: true}, task,
			{Table: "comments", ResourceType: "api.example.com/Comment", SoftDelete: true, Fields: []codegen.ResourceField{ref(1, child, table)}},
		}
	}
	old, next := model("tasks", "member_id", "task_id"), model("work_items", "owner_id", "work_item_id")
	current := Project(driver, next)
	plan, err := Evolve(Project(driver, old), &current, next)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tables) != 1 || !plan.Tables[0].Target || len(plan.Renames) != 2 || plan.Review != "" {
		t.Fatalf("unexpected plan: %+v", plan)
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
	write := func(name string, resources []*codegen.ResourceSpec, extra string) {
		t.Helper()
		var sql []byte
		if resources != nil {
			var err error
			sql, err = codegen.ServerSchema(driver, "", resources)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(work, name), append(sql, extra...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(work, "migrations")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write("migrations/001_create.sql", old[:3], `
INSERT INTO members (id, created_at, updated_at) VALUES ('m', '', '');
INSERT INTO projects (id, created_at, updated_at) VALUES ('p', '', '');
INSERT INTO tasks (id, created_at, updated_at, project_id, member_id) VALUES ('t', '', '', 'p', 'm');`)
	write("child.sql", old, "")
	run("migrate", "hash", "--dir", "file://migrations")
	run("migrate", "diff", "child", "--dir", "file://migrations", "--to", "file://child.sql", "--dev-url", DevURL(driver))
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 3 {
		t.Fatalf("missing child migration: %v %v", err, files)
	}
	childPath := filepath.Join("migrations", files[1].Name())
	child, err := os.ReadFile(filepath.Join(work, childPath))
	if err != nil {
		t.Fatal(err)
	}
	write(childPath, nil, string(child)+"\nINSERT INTO comments (id, created_at, updated_at, task_id) VALUES ('c', '', '', 't');\n")
	run("migrate", "hash", "--dir", "file://migrations")
	write("target.sql", next, "")
	if err := plan.StageServerChange(work, driver, "target.sql"); err != nil {
		t.Fatal(err)
	}
	files, err = os.ReadDir(dir)
	if err != nil || len(files) != 4 {
		t.Fatalf("missing rename migration: %v %v", err, files)
	}
	ddl, err := os.ReadFile(filepath.Join(dir, files[2].Name()))
	if err != nil || strings.Contains(string(ddl), "DROP TABLE") || strings.Contains(string(ddl), "CREATE TABLE") {
		t.Fatalf("unexpected table replacement: %s %v", ddl, err)
	}
	if plan.NeedsReview(driver, ddl) {
		t.Fatalf("pure rename left a destructive schema diff: %s", ddl)
	}
	write("migrations/99999999999999_check.sql", nil, `
CREATE TABLE values_preserved (matched INT NOT NULL CHECK (matched = 1));
INSERT INTO values_preserved SELECT COUNT(*) FROM comments c JOIN work_items w ON w.id = c.work_item_id
WHERE c.id = 'c' AND w.id = 't' AND w.project_id = 'p' AND w.owner_id = 'm';
INSERT INTO values_preserved SELECT COUNT(*) FROM information_schema.table_constraints
WHERE table_name = 'work_items' AND constraint_type = 'UNIQUE' AND constraint_name = 'sf_target__work_items';
INSERT INTO values_preserved SELECT COUNT(*) FROM information_schema.table_constraints
WHERE table_name = 'work_items' AND constraint_type = 'PRIMARY KEY' AND constraint_name IN ('PRIMARY', 'work_items_pkey');
CREATE TABLE keys_preserved (matched INT NOT NULL CHECK (matched = 3));
INSERT INTO keys_preserved SELECT COUNT(*) FROM information_schema.columns
WHERE (table_name = 'work_items' AND column_name IN ('sf_active__project_id', 'sf_active__owner_id'))
   OR (table_name = 'comments' AND column_name = 'sf_active__work_item_id');
INSERT INTO keys_preserved SELECT COUNT(*) FROM information_schema.table_constraints
WHERE constraint_type = 'FOREIGN KEY' AND constraint_name IN (
    'sf_ref__work_items__project_id', 'sf_ref__work_items__owner_id', 'sf_ref__comments__work_item_id');`)
	run("migrate", "hash", "--dir", "file://migrations")
	run("migrate", "validate", "--dir", "file://migrations", "--dev-url", DevURL(driver))
}
