package sfapp

import (
	"bytes"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"

	_ "modernc.org/sqlite"
)

// Atlas compares physical tables and indexes. SQLite also stores the model's
// logical types as rows, and enforces references with paired triggers on the
// parent and child. A table rebuild can implicitly drop either side.
func planSQLiteChanges(work string, previous, desired []byte, resources []*codegen.ResourceSpec, evolution *migration.Evolution) error {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(previous)); err != nil {
		return fmt.Errorf("replay SQLite snapshot: %w", err)
	}
	triggers, err := sqlitePairs(db, "SELECT name, sql FROM sqlite_schema WHERE type='trigger' AND name GLOB 'sf_ref_*'")
	if err != nil {
		return err
	}
	prior := map[string]string{}
	var catalog bool
	if err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type='table' AND name='__sf_resource_types')").Scan(&catalog); err != nil {
		return err
	}
	if catalog {
		prior, err = sqlitePairs(db, "SELECT table_name, field_types FROM __sf_resource_types")
		if err != nil {
			return err
		}
	}
	// Exclude synthetic names for inline UNIQUE indexes on existing tables.
	// Atlas may otherwise propose DROP INDEX for a name SQLite never created.
	args := []string{"schema", "diff", "--from", "file://previous.sql", "--to", "file://next.sql", "--dev-url", migration.DevURL("sqlite"), "--format", `{{ sql . "  " }}`}
	original := map[string]string{}
	for _, move := range evolution.Tables {
		original[move.After] = move.Before
	}
	for _, r := range resources {
		table := r.Table
		if from := original[table]; from != "" {
			table = from
		}
		var exists bool
		if err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type='table' AND name=?)", table).Scan(&exists); err != nil {
			return err
		}
		if exists {
			args = append(args, "--exclude", r.Table+".sqlite_autoindex*")
		}
	}
	dir, err := os.MkdirTemp(work, ".sqlite-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	// Compare the previous schema *after* all matched tables and columns have their
	// new names. SQLite retains values and rewrites dependent expressions.
	renames, err := evolution.RenameSQL("sqlite")
	if err != nil {
		return err
	}
	renamed := append(bytes.Clone(previous), []byte("\n"+renames)...)
	for name, body := range map[string][]byte{"previous.sql": renamed, "next.sql": desired} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			return err
		}
	}
	cmd := exec.Command("atlas", args...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	ddl, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("atlas sqlite diff: %w", err)
	}
	var delta, additions bytes.Buffer
	delta.WriteString(renames)
	rebuild := bytes.Contains(ddl, []byte(" RENAME TO "))
	for _, r := range resources {
		if prior[r.Table] != r.StorageSignature() {
			fmt.Fprintln(&additions, r.StorageRegistration())
			if q := r.ReferenceViolationCheck(); q != "" {
				// A new reference must also be valid for previously stored rows.
				fmt.Fprintf(&additions, "UPDATE __sf_resource_types SET field_types = NULL WHERE table_name = '%s' AND (%s);\n", r.Table, q)
			}
		} else {
			delete(prior, r.Table)
		}
		for _, trigger := range r.ReferenceTriggers() {
			if !rebuild && triggers[trigger.Name] == trigger.SQL {
				delete(triggers, trigger.Name)
			} else {
				fmt.Fprintf(&additions, "%s;\n", trigger.SQL)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(triggers)) {
		fmt.Fprintf(&delta, "DROP TRIGGER \"%s\";\n", strings.ReplaceAll(name, `"`, `""`))
	}
	// Delete only registrations from the previous snapshot that changed.
	// An unexpected signature causes the subsequent INSERT to fail.
	if len(resources) > 0 {
		for _, name := range slices.Sorted(maps.Keys(prior)) {
			fmt.Fprintf(&delta, "DELETE FROM __sf_resource_types WHERE table_name = '%s' AND field_types = '%s';\n", strings.ReplaceAll(name, "'", "''"), strings.ReplaceAll(prior[name], "'", "''"))
		}
	}
	// Partial-index checks in the runtime use SQLite's stored DDL.
	delta.Write(bytes.ReplaceAll(ddl, []byte{96}, []byte{'"'}))
	delta.WriteByte('\n')
	for _, stmt := range evolution.Backfill {
		delta.WriteString(stmt)
	}
	delta.Write(additions.Bytes())
	if len(bytes.TrimSpace(delta.Bytes())) == 0 {
		return nil
	}
	if _, err := db.Exec(delta.String()); err != nil {
		return fmt.Errorf("replay SQLite migration: %w", err)
	}
	for _, r := range resources {
		if err := migration.CheckSQLiteStorage(db, r); err != nil {
			return err
		}
	}
	// Use distinct versions even for back-to-back local rebuilds.
	name := time.Now().UTC().Format("20060102150405.000000000")
	name = strings.ReplaceAll(name, ".", "") + "_update_resources.sql"
	if err := writeFile(work, "migrations/"+name, delta.Bytes()); err != nil {
		return err
	}
	return runGoTool(work, "atlas", "migrate", "hash", "--dir", "file://migrations")
}

func sqlitePairs(db *sql.DB, query string) (map[string]string, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		values[k] = v
	}
	return values, rows.Err()
}
