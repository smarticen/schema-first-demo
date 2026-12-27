package cli

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/dbsnapshot"
)

// Table-only histories can already be verified from their model headers.
// For a column addition, use the physical columns in each revision to select
// the matching fields from the current model. The old SQL must be exactly
// reproducible, including aliases, type registrations, indexes and triggers.
func sqliteModelDelta(resources []*resourceSpec, scripts [][]byte) ([]byte, error) {
	added, err := codegen.NewModelTables(resources, scripts)
	if err != nil {
		return nil, err
	}
	if len(added) > 0 {
		return codegen.ModelSQLiteMigration(added)
	}
	if len(scripts) == 0 {
		return nil, nil
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	var previous []*resourceSpec
	for _, script := range scripts {
		if !bytes.HasPrefix(script, []byte("-- sf:model-")) {
			return nil, nil
		}
		if _, err := db.Exec(string(script)); err != nil {
			return nil, err
		}
		snapshot, err := dbsnapshot.IntrospectConn("", db)
		if err != nil {
			return nil, err
		}
		current := sqlitePriorFields(resources, snapshot)
		want, err := sqliteAdditions(previous, current)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(want, script) {
			return nil, nil
		}
		previous = current
	}
	return sqliteAdditions(previous, resources)
}

func sqlitePriorFields(resources []*resourceSpec, snapshot *dbsnapshot.Schema) []*resourceSpec {
	tables := make(map[string][]dbsnapshot.Column, len(snapshot.Tables))
	for _, t := range snapshot.Tables {
		tables[t.Name] = t.Columns
	}
	var previous []*resourceSpec
	for _, r := range resources {
		columns, ok := tables[r.Table]
		if !ok {
			continue
		}
		fields := make(map[string]resourceField, len(r.Fields))
		for _, f := range r.Fields {
			fields[f.Column.ColumnName] = f
		}
		old := *r
		old.Fields = nil
		for _, col := range columns {
			if f, ok := fields[col.Name]; ok {
				old.Fields = append(old.Fields, f)
			}
		}
		previous = append(previous, &old)
	}
	return previous
}

func sqliteAdditions(previous, current []*resourceSpec) ([]byte, error) {
	tables := make(map[string]*resourceSpec, len(previous))
	for _, r := range previous {
		tables[r.Table] = r
	}
	var newTables, base []*resourceSpec
	var extra bytes.Buffer
	for _, r := range current {
		old := tables[r.Table]
		if old == nil {
			newTables = append(newTables, r)
			// New tables use the original CREATE template. Include them on
			// both sides of the Atlas diff for cross-table references.
			base = append(base, r)
			continue
		}
		base = append(base, old)
		if len(r.Fields) == len(old.Fields) {
			continue
		}
		exists := make(map[string]bool, len(old.Fields))
		for _, f := range old.Fields {
			exists[f.Name] = true
		}
		delta := *r
		delta.Fields = nil
		for _, f := range r.Fields {
			if exists[f.Name] {
				continue
			}
			if f.Required || (f.Reference == nil && f.Column.Unique) {
				return nil, fmt.Errorf("new required or globally unique field %s.%s needs a reviewed backfill migration", r.Table, f.Name)
			}
			delta.Fields = append(delta.Fields, f)
		}
		// Atlas OSS compares physical schemas. Trigger bodies and type
		// registrations are generated from the resource model separately.
		for _, trigger := range delta.ReferenceTriggers() {
			fmt.Fprintf(&extra, "%s;\n", trigger.SQL)
		}
		// A missing or changed registration must fail the NOT NULL check
		// instead of silently assigning a new meaning to existing data.
		escape := func(raw string) string { return strings.ReplaceAll(raw, "'", "''") }
		fmt.Fprintf(&extra, `INSERT OR REPLACE INTO __sf_resource_types (table_name, field_types)
VALUES ('%s', CASE WHEN (SELECT field_types FROM __sf_resource_types WHERE table_name = '%s') = '%s'
  THEN '%s' END);
`, r.Table, r.Table, escape(old.StorageSignature()), escape(r.StorageSignature()))
	}
	var body []byte
	if len(newTables) > 0 {
		sql, err := codegen.ModelSQLiteMigration(newTables)
		if err != nil {
			return nil, err
		}
		body = sql
	}
	if extra.Len() == 0 {
		return body, nil
	}
	ddl, err := sqliteAtlasColumns(base, current)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString("-- sf:model-columns\n")
	out.Write(body)
	out.Write(ddl)
	out.WriteByte('\n')
	out.Write(extra.Bytes())
	return out.Bytes(), nil
}

func sqliteAtlasColumns(base, current []*resourceSpec) ([]byte, error) {
	dir, err := os.MkdirTemp("", "sf-atlas-columns-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for name, model := range map[string][]*resourceSpec{"base.sql": base, "desired.sql": current} {
		// Atlas v0.38 can propose dropping and recreating SQLite's unnamed
		// inline UNIQUE indexes under synthetic names. Their declarations
		// are already verified byte-for-byte and may not change here.
		// Exclude just those indexes from both sides of the column diff.
		shape := make([]*resourceSpec, 0, len(model))
		for _, resource := range model {
			r := *resource
			r.Fields = slices.Clone(r.Fields)
			for i, f := range r.Fields {
				if f.Reference == nil && f.Column.Unique {
					column := *f.Column
					column.Index, column.Unique = false, false
					r.Fields[i].Column = &column
				}
			}
			shape = append(shape, &r)
		}
		sql, err := codegen.InitialSQLiteMigrations("", shape)
		if err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(dir, name), sql, 0600); err != nil {
			return nil, err
		}
	}
	ddl, err := atlas(dir, "schema", "diff", "--from", "file://base.sql", "--to", "file://desired.sql", "--dev-url", atlasDevURL("sqlite"))
	if err != nil {
		return nil, err
	}
	if unsafeAtlasDDL.Match(ddl) || bytes.Contains(ddl, []byte("DROP INDEX ")) || !bytes.Contains(ddl, []byte(" ADD COLUMN ")) {
		return nil, fmt.Errorf("expected an additive SQLite migration from Atlas, review the table changes manually")
	}
	// The model and both application startup checks use double-quoted
	// identifiers for the exact partial-index DDL stored by SQLite.
	return bytes.ReplaceAll(ddl, []byte("\x60"), []byte(`"`)), nil
}
