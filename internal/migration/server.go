package migration

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
)

// RENAME must run before Atlas compares the schemas, otherwise the same
// protobuf field looks like a dropped column plus an empty replacement.
func (p *Evolution) RenameSQL(driver string) (string, error) {
	q := `"`
	if driver == "mysql" {
		q = "`"
	}
	var b strings.Builder
	if driver == "sqlite" {
		for _, rename := range p.Tables {
			fmt.Fprintf(&b, "ALTER TABLE \"%s\" RENAME TO \"%s\";\n", rename.Before, rename.After)
		}
	} else {
		sql, err := p.serverTableRenameSQL(driver)
		if err != nil {
			return "", err
		}
		b.WriteString(sql)
	}
	for _, rename := range p.Renames {
		if driver == "mysql" && rename.Old.Reference != "" {
			sql, err := mysqlRenameSQL(rename, p.Tables...)
			if err != nil {
				return "", err
			}
			b.WriteString(sql)
			continue
		}
		fmt.Fprintf(&b, "ALTER TABLE %s RENAME COLUMN %s TO %s;\n", q+rename.Table+q, q+rename.Before+q, q+rename.After+q)
		if driver == "postgres" {
			// PostgreSQL updates the expression when its source is renamed,
			// but keeps the generated key's old name. Preserve its contents.
			for _, key := range referenceKeys(rename) {
				fmt.Fprintf(&b, "ALTER TABLE \"%s\" RENAME COLUMN %s TO %s;\n", rename.Table,
					codegen.ServerResourceObject(driver, key, rename.Before),
					codegen.ServerResourceObject(driver, key, rename.After))
			}
		}
	}
	return b.String(), nil
}

// Self-links need a separate foreign key for non-self edges. The active
// key also exists when the link contributes to a unique index.
func referenceKeys(rename Rename) []string {
	if rename.Old.Reference == "" {
		return nil
	}
	if rename.Old.Reference != rename.Table {
		return []string{"active"}
	}
	if rename.Old.Unique || rename.Old.Composite {
		return []string{"active", "external"}
	}
	return []string{"external"}
}

func (p *Evolution) prefix(driver string) (string, error) {
	q := `"`
	if driver == "mysql" {
		q = "`"
	}
	var sql strings.Builder
	renames, err := p.RenameSQL(driver)
	if err != nil {
		return "", err
	}
	sql.WriteString(renames)
	for _, col := range p.Widen {
		table, name := q+col.Table+q, q+col.Field.Column.ColumnName+q
		if driver == "postgres" {
			fmt.Fprintf(&sql, "ALTER TABLE %s ALTER COLUMN %s TYPE BIGINT;\n", table, name)
		} else {
			def, err := codegen.ServerColumnDefinition(driver, col.Field)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&sql, "ALTER TABLE %s MODIFY COLUMN %s %s;\n", table, name, def)
		}
	}
	for _, col := range p.Add {
		def, err := codegen.ServerColumnDefinition(driver, col.Field)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&sql, "ALTER TABLE %s ADD COLUMN %s %s;\n", q+col.Table+q, q+col.Field.Column.ColumnName+q, def)
	}
	for _, dml := range p.Backfill {
		sql.WriteString(dml)
	}
	return sql.String(), nil
}

func (p *Evolution) HasSteps() bool {
	return len(p.Tables)+len(p.Renames)+len(p.Add)+len(p.Widen)+len(p.Backfill) > 0
}

// StageServerChange runs exclusively in a private workspace. Atlas replays
// the old history plus the new data-preserving steps, then supplies the rest
// of the DDL. No previous SQL file is ever edited, even in the scratch copy.
func (p *Evolution) StageServerChange(work, driver, target string) error {
	prefix, err := p.prefix(driver)
	if err != nil {
		return err
	}
	const dir = "file://migrations"
	run := func(args ...string) ([]byte, error) {
		cmd := exec.Command("atlas", args...)
		cmd.Dir = work
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("atlas %s %s: %w: %s%s", args[0], args[1], err, stderr.String(), b)
		}
		return b, nil
	}
	history := filepath.Join(work, "migrations")
	list, err := os.ReadDir(history)
	if err != nil {
		return err
	}
	if _, err = run("migrate", "new", "update_resources", "--dir", dir); err != nil {
		return err
	}
	after, err := os.ReadDir(history)
	if err != nil {
		return err
	}
	if len(after) != len(list)+1 || after[len(after)-1].Name() != "atlas.sum" {
		return fmt.Errorf("expected Atlas to create a new migration after the existing history")
	}
	name := after[len(after)-2].Name()
	if !strings.HasSuffix(name, "_update_resources.sql") || len(list) > 1 && list[len(list)-2].Name() >= name {
		return fmt.Errorf("detected an Atlas migration version collision, retry after the previous version")
	}
	path := filepath.Join(history, name)
	save := func(body string) error {
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			return err
		}
		_, err := run("migrate", "hash", "--dir", dir)
		return err
	}
	if err := save(prefix); err != nil {
		return err
	}
	ddl, err := run("schema", "diff", "--from", dir, "--to", "file://"+target, "--dev-url", DevURL(driver), "--format", `{{ sql . "  " }}`)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(ddl)) > 0 {
		if err := save(prefix + string(ddl)); err != nil {
			return err
		}
	}
	_, err = run("migrate", "validate", "--dir", dir, "--dev-url", DevURL(driver))
	return err
}

// NeedsReview inspects the Atlas remainder separately from the exact DDL
// selected by the field-number planner. A verified rename or widening is
// expected to contain RENAME or MODIFY, unlike an unexplained destructive diff.
func (p *Evolution) NeedsReview(driver string, body []byte) bool {
	if p != nil && p.HasSteps() && driver != "sqlite" {
		prefix, err := p.prefix(driver)
		if err != nil || !bytes.HasPrefix(body, []byte(prefix)) {
			return true
		}
		body = body[len(prefix):]
	}
	return UnsafeDDL.Match(body)
}
