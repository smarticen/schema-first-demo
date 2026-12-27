package codegen

import (
	"fmt"
	"slices"
	"strings"
)

// SQLiteColumn keeps scalar UNIQUE semantics. Reference uniqueness applies
// to live relationships only, so the table must not also enforce it inline.
func (f ResourceField) SQLiteColumn() *FieldModel {
	if f.Reference == nil || !f.Column.Unique {
		return f.Column
	}
	c := *f.Column
	c.Unique = false
	return &c
}

// A partial UNIQUE index makes the database arbitrate concurrent writes.
// Both SQLite drivers report the failing columns for SQLITE_CONSTRAINT_UNIQUE.
type StorageUniqueIndex struct {
	Name, SQL, Conflict string
	columns             []string
}

func (r ResourceSpec) ActiveUniqueIndexes() []StorageUniqueIndex {
	var indexes []StorageUniqueIndex
	add := func(suffix string, columns []string, filter string) {
		name := "sf_unique_" + r.Table + "__" + suffix
		var names, qualified []string
		for _, c := range columns {
			names = append(names, sqlIdentifier("sqlite", c))
			qualified = append(qualified, r.Table+"."+c)
		}
		ddl := fmt.Sprintf("CREATE UNIQUE INDEX %s ON %s (%s) WHERE status = 1%s",
			sqlIdentifier("sqlite", name), sqlIdentifier("sqlite", r.Table), strings.Join(names, ", "), filter)
		indexes = append(indexes, StorageUniqueIndex{
			Name: name, SQL: ddl, columns: columns,
			Conflict: "UNIQUE constraint failed: " + strings.Join(qualified, ", "),
		})
	}
	for _, f := range r.Fields {
		if f.Reference != nil && f.Column.Unique {
			c := f.Column.ColumnName
			add("ref__"+c, []string{c}, " AND "+sqlIdentifier("sqlite", c)+" <> ''")
		}
	}
	if len(r.UniqueTogether) > 0 {
		add("together", r.UniqueTogether, "")
	}
	return indexes
}

func sqliteString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// ActiveUniqueCheck is shared verbatim by migration replay and both apps.
// A second, unconditional UNIQUE on the same key would silently prevent
// re-linking after a soft delete. Detect it even if its column order differs.
func (r ResourceSpec) ActiveUniqueCheck() string {
	owned := "SELECT name, sql FROM sqlite_schema WHERE type='index' AND name GLOB " + sqliteString("sf_unique_"+r.Table+"__*")
	var rows []string
	for _, idx := range r.ActiveUniqueIndexes() {
		cols := slices.Sorted(slices.Values(idx.columns))
		rows = append(rows, fmt.Sprintf("(%s, %s, %s)", sqliteString(idx.Name), sqliteString(idx.SQL), sqliteString(strings.Join(cols, ","))))
	}
	if len(rows) == 0 {
		return "SELECT NOT EXISTS (" + owned + ") AS valid"
	}
	return fmt.Sprintf(`WITH owned AS (%s), expected(name, sql, columns) AS (VALUES %s)
SELECT (SELECT count(*) FROM owned) = (SELECT count(*) FROM expected) AND NOT EXISTS (
  SELECT 1 FROM expected e WHERE NOT EXISTS (
    SELECT 1 FROM owned a WHERE a.name = e.name AND a.sql = e.sql
  ) OR EXISTS (
    SELECT 1 FROM pragma_index_list(%s) i WHERE i."unique" AND NOT i.partial AND (
      SELECT group_concat(name, ',') FROM (SELECT name FROM pragma_index_info(i.name) ORDER BY name)
    ) = e.columns
  )
) AS valid`, owned, strings.Join(rows, ", "), sqliteString(r.Table))
}
