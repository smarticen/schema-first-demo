package migration

import (
	"database/sql"
	"fmt"

	"schema-first-demo/internal/codegen"
)

// CheckSQLiteStorage validates the catalog, columns, indexes and relationship
// triggers after replay, using the same model as the generated runtime.
func CheckSQLiteStorage(db *sql.DB, r *codegen.ResourceSpec) error {
	var actual string
	err := db.QueryRow("SELECT field_types FROM __sf_resource_types WHERE table_name = ?", r.Table).Scan(&actual)
	if err != nil {
		return fmt.Errorf("SQLite types for %s: %w. Review existing data and add a new migration to register its types:\n%s\n%s", r.Table, err, r.StorageCatalog(), r.StorageRegistration())
	}
	if expected := r.StorageSignature(); actual != expected {
		return fmt.Errorf("SQLite types for %s: migrations specify %s, Protobuf requires %s. Add a reviewed migration converting the data and updating __sf_resource_types", r.Table, actual, expected)
	}
	check, err := db.Prepare(r.StorageColumnCheck())
	if err != nil {
		return err
	}
	defer func() { _ = check.Close() }()
	for _, field := range r.Fields {
		c := field.SQLiteColumn()
		var valid bool
		if err := check.QueryRow(r.Table, c.ColumnName, c.Index, c.Unique).Scan(&valid); err != nil {
			return fmt.Errorf("inspect SQLite column %s.%s: %w", r.Table, c.ColumnName, err)
		}
		if !valid {
			return fmt.Errorf("SQLite schema for %s.%s does not match the Protobuf column or index options. Add a reviewed migration", r.Table, c.ColumnName)
		}
	}
	var validUnique bool
	if err := db.QueryRow(r.ActiveUniqueCheck()).Scan(&validUnique); err != nil {
		return fmt.Errorf("inspect SQLite relationship indexes for %s: %w", r.Table, err)
	}
	if !validUnique {
		return fmt.Errorf("SQLite relationship uniqueness mismatch for %s. Add a reviewed migration", r.Table)
	}
	triggers := r.ReferenceTriggers()
	for _, trigger := range triggers {
		var ddl string
		if err := db.QueryRow("SELECT sql FROM sqlite_schema WHERE type='trigger' AND name=?", trigger.Name).Scan(&ddl); err != nil || ddl != trigger.SQL {
			return fmt.Errorf("SQLite reference trigger %s missing or changed. Add a reviewed migration", trigger.Name)
		}
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='trigger' AND name GLOB ?", r.ReferenceTriggerPattern()).Scan(&count); err != nil || count != len(triggers) {
		return fmt.Errorf("unexpected SQLite reference triggers for %s. Add a reviewed migration", r.Table)
	}
	if query := r.ReferenceViolationCheck(); query != "" {
		var violation bool
		if err := db.QueryRow(query).Scan(&violation); err != nil {
			return fmt.Errorf("check SQLite references for %s: %w", r.Table, err)
		}
		if violation {
			return fmt.Errorf("active rows of %s reference a missing or deleted parent. Add a reviewed migration", r.Table)
		}
	}
	return nil
}
