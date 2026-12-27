package codegen

import (
	"bytes"
	"fmt"
	"strings"
)

// StorageTrigger contains the exact DDL stored in sqlite_schema.sql.
// The terminating statement separator belongs to the migration, not SQLite.
type StorageTrigger struct {
	Name string
	SQL  string
}

// The double separators cannot occur in a model identifier. Check only
// triggers owned by this resource, even those attached to a parent table.
func (r ResourceSpec) ReferenceTriggerPattern() string {
	return "sf_ref_" + r.Table + "__*__*"
}

func missingReference(f ResourceField, row string) string {
	key := row + "." + sqlIdentifier("sqlite", f.Column.ColumnName)
	parent := sqlIdentifier("sqlite", f.Reference.Table)
	absent := fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s AS p WHERE p.id = %s AND p.status = 1)", parent, key)
	if f.Required {
		return "(" + key + " = '' OR " + absent + ")"
	}
	return key + " <> '' AND " + absent
}

// ReferenceTriggers guards the writes themselves. The existence check and
// mutation share SQLite's write lock even when writers use separate processes.
// AFTER lets a row refer to itself and lets the same row be soft-deleted.
func (r ResourceSpec) ReferenceTriggers() []StorageTrigger {
	var triggers []StorageTrigger
	child := sqlIdentifier("sqlite", r.Table)
	for _, f := range r.Fields {
		if f.Reference == nil {
			continue
		}
		parent := sqlIdentifier("sqlite", f.Reference.Table)
		col := sqlIdentifier("sqlite", f.Column.ColumnName)
		prefix := "sf_ref_" + r.Table + "__" + f.Column.ColumnName + "__"
		add := func(suffix, event, table, guard, reason string) {
			name := prefix + suffix
			sql := fmt.Sprintf(`CREATE TRIGGER %s AFTER %s ON %s
WHEN %s
BEGIN
  SELECT RAISE(ABORT, '%s');
END`, sqlIdentifier("sqlite", name), event, table, guard, reason)
			triggers = append(triggers, StorageTrigger{Name: name, SQL: sql})
		}
		missing := "NEW.status = 1 AND " + missingReference(f, "NEW")
		add("insert", "INSERT", child, missing, "sf_reference_missing")
		add("update", "UPDATE OF "+col+", status", child, missing, "sf_reference_missing")
		used := fmt.Sprintf("EXISTS (SELECT 1 FROM %s AS c WHERE c.%s = OLD.id AND c.status = 1)", child, col)
		add("deactivate", "UPDATE OF status, id", parent,
			"OLD.status = 1 AND (NEW.status <> 1 OR NEW.id <> OLD.id) AND "+used, "sf_reference_in_use")
		add("delete", "DELETE", parent, used, "sf_reference_in_use")
	}
	return triggers
}

// ReferenceViolationCheck is only for migration replay. Existing records
// predate new triggers, so installing the triggers alone cannot validate them.
func (r ResourceSpec) ReferenceViolationCheck() string {
	var invalid []string
	for _, field := range r.Fields {
		if field.Reference != nil {
			invalid = append(invalid, "("+missingReference(field, "c")+")")
		}
	}
	if len(invalid) == 0 {
		return ""
	}
	return fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s AS c WHERE c.status = 1 AND (%s)) AS violation",
		sqlIdentifier("sqlite", r.Table), strings.Join(invalid, " OR "))
}

// InitialSQLiteMigrations creates all tables before installing triggers, so
// declaration order and optional cycles don't affect initialization.
func InitialSQLiteMigrations(override string, resources []*ResourceSpec) ([]byte, error) {
	var sql bytes.Buffer
	for _, r := range resources {
		ddl, err := r.InitialSQLiteMigration(override)
		if err != nil {
			return nil, err
		}
		if sql.Len() != 0 {
			sql.WriteByte('\n')
		}
		sql.Write(ddl)
	}
	for _, r := range resources {
		for _, trigger := range r.ReferenceTriggers() {
			fmt.Fprintf(&sql, "\n%s;\n", trigger.SQL)
		}
	}
	return sql.Bytes(), nil
}

// A compact model can grow by appending CREATE statements. Keep the exact
// table group on the migration itself so no sidecar or SQL parser is needed.
const modelTables = "-- sf:model-tables "

func ModelSQLiteMigration(resources []*ResourceSpec) ([]byte, error) {
	body, err := InitialSQLiteMigrations("", resources)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(resources))
	for _, r := range resources {
		names = append(names, r.Table)
	}
	return append([]byte(modelTables+strings.Join(names, " ")+"\n"), body...), nil
}

// NewModelTables returns additions only when the complete prior history is
// reproducible from a subset of the current model. A renamed or missing
// table, an altered constraint, or any hand-written SQL ends auto-append.
func NewModelTables(resources []*ResourceSpec, history [][]byte) ([]*ResourceSpec, error) {
	if len(history) == 0 {
		return nil, nil
	}
	remaining := make(map[string]*ResourceSpec, len(resources))
	for _, r := range resources {
		remaining[r.Table] = r
	}
	for _, sql := range history {
		header, _, ok := bytes.Cut(sql, []byte("\n"))
		if !ok || !bytes.HasPrefix(header, []byte(modelTables)) {
			return nil, nil
		}
		var group []*ResourceSpec
		for _, name := range strings.Fields(string(header[len(modelTables):])) {
			r := remaining[name]
			if r == nil {
				return nil, nil
			}
			group = append(group, r)
			delete(remaining, name)
		}
		if len(group) == 0 {
			return nil, nil
		}
		want, err := ModelSQLiteMigration(group)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(sql, want) {
			return nil, nil
		}
	}
	var additions []*ResourceSpec
	for _, r := range resources {
		if remaining[r.Table] != nil {
			additions = append(additions, r)
		}
	}
	return additions, nil
}
