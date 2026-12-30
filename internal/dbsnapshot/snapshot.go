// Package dbsnapshot materializes SQL DDL into an in-memory or file-backed pure-Go SQLite DB
// and introspects tables, columns, indexes, constraints, and foreign-key relations.
// Used by both `sf lint` (cross-schema validation without regexes) and `sf generate` (tbls JSON).
package dbsnapshot

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

type Schema struct {
	Name      string     `json:"name"`
	Desc      string     `json:"desc,omitempty"`
	Tables    []Table    `json:"tables"`
	Relations []Relation `json:"relations"`
	Driver    Driver     `json:"driver"`
}

type Driver struct {
	Name            string `json:"name"`
	DatabaseVersion string `json:"database_version"`
}

type Table struct {
	Name        string       `json:"name"`
	Type        string       `json:"type"`
	Columns     []Column     `json:"columns"`
	Indexes     []Index      `json:"indexes,omitempty"`
	Constraints []Constraint `json:"constraints,omitempty"`
}

type Column struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Nullable bool    `json:"nullable"`
	Default  *string `json:"default"`
}

type Index struct {
	Name    string   `json:"name"`
	Def     string   `json:"def"`
	Table   string   `json:"table"`
	Columns []string `json:"columns"`
}

type Constraint struct {
	Name              string   `json:"name"`
	Type              string   `json:"type"`
	Def               string   `json:"def"`
	Table             string   `json:"table"`
	Columns           []string `json:"columns,omitempty"`
	ReferencedTable   string   `json:"referenced_table,omitempty"`
	ReferencedColumns []string `json:"referenced_columns,omitempty"`
}

type Relation struct {
	Table         string   `json:"table"`
	Columns       []string `json:"columns"`
	ParentTable   string   `json:"parent_table"`
	ParentColumns []string `json:"parent_columns"`
	Def           string   `json:"def"`
	Cardinality   string   `json:"cardinality,omitempty"`
}

// OpenAndExec opens a SQLite DB (use ":memory:" for ephemeral linting) and executes schemaPath DDL.
func OpenAndExec(dsn, schemaPath string) (*sql.DB, error) {
	if dsn != ":memory:" && filepath.Ext(dsn) != "" {
		if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}
	ddl, err := os.ReadFile(schemaPath)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("read %s: %w", schemaPath, err)
	}
	if _, err := conn.Exec(string(ddl)); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("exec %s: %w", schemaPath, err)
	}
	return conn, nil
}

// IntrospectSQLFile executes schemaPath in an in-memory SQLite DB and returns its structured schema.
func IntrospectSQLFile(name, schemaPath string) (*Schema, error) {
	conn, err := OpenAndExec(":memory:", schemaPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	return IntrospectConn(name, conn)
}

// IntrospectSQLDir executes all *.sql files in schemaDir (sorted) inside an in-memory SQLite DB.
func IntrospectSQLDir(name, schemaDir string) (*Schema, error) {
	entries, err := os.ReadDir(schemaDir)
	if err != nil {
		return nil, fmt.Errorf("read schema dir %s: %w", schemaDir, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	defer func() { _ = conn.Close() }()
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		p := filepath.Join(schemaDir, e.Name())
		ddl, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		if _, err := conn.Exec(string(ddl)); err != nil {
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}
	return IntrospectConn(name, conn)
}

// TableColumnMap converts an introspected Schema into table -> column -> exists for fast linting.
func (s *Schema) TableColumnMap() map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(s.Tables))
	for _, t := range s.Tables {
		cols := make(map[string]bool, len(t.Columns))
		for _, c := range t.Columns {
			cols[c.Name] = true
		}
		out[t.Name] = cols
	}
	return out
}

// WriteTBLSJSON writes the introspected schema to outJSONPath for official `tbls doc`.
func (s *Schema) WriteTBLSJSON(outJSONPath string) error {
	if err := os.MkdirAll(filepath.Dir(outJSONPath), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outJSONPath, b, 0o644)
}

func IntrospectConn(name string, conn *sql.DB) (*Schema, error) {
	sc := &Schema{
		Name:   name,
		Desc:   "Auto-generated database dictionary and ER diagram from migration replay",
		Driver: Driver{Name: "sqlite", DatabaseVersion: "modernc.org/sqlite"},
	}
	rows, err := conn.Query(`SELECT name FROM pragma_table_list WHERE schema = 'main' AND type IN ('table','virtual')
 AND name NOT GLOB 'sqlite_*' AND name <> 'atlas_schema_revisions' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var tableNames []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		tableNames = append(tableNames, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, tblName := range tableNames {
		t := Table{Name: tblName, Type: "BASE TABLE"}
		var pkCols []string

		cRows, err := conn.Query(fmt.Sprintf(`PRAGMA table_info(%q)`, tblName))
		if err != nil {
			return nil, err
		}
		for cRows.Next() {
			var cid, notNull, pk int
			var colName, colType string
			var dflt sql.NullString
			if err := cRows.Scan(&cid, &colName, &colType, &notNull, &dflt, &pk); err != nil {
				_ = cRows.Close()
				return nil, err
			}
			var defPtr *string
			if dflt.Valid {
				v := dflt.String
				defPtr = &v
			}
			t.Columns = append(t.Columns, Column{
				Name:     colName,
				Type:     colType,
				Nullable: notNull == 0 && pk == 0,
				Default:  defPtr,
			})
			if pk > 0 {
				pkCols = append(pkCols, colName)
			}
		}
		_ = cRows.Close()

		if len(pkCols) > 0 {
			t.Constraints = append(t.Constraints, Constraint{
				Name:    tblName + "_pkey",
				Type:    "PRIMARY KEY",
				Def:     fmt.Sprintf("PRIMARY KEY (%v)", pkCols),
				Table:   tblName,
				Columns: pkCols,
			})
		}

		iRows, err := conn.Query(fmt.Sprintf(`SELECT name, sql FROM sqlite_master WHERE type='index' AND tbl_name=%q AND sql IS NOT NULL ORDER BY name`, tblName))
		if err == nil {
			for iRows.Next() {
				var idxName, idxSQL string
				if err := iRows.Scan(&idxName, &idxSQL); err == nil {
					t.Indexes = append(t.Indexes, Index{
						Name:  idxName,
						Def:   idxSQL,
						Table: tblName,
					})
				}
			}
			_ = iRows.Close()
		}

		fRows, err := conn.Query(fmt.Sprintf(`PRAGMA foreign_key_list(%q)`, tblName))
		if err != nil {
			return nil, err
		}
		for fRows.Next() {
			var id, seq int
			var parent, fromCol, onUpd, onDel, match string
			var ref sql.NullString
			if err := fRows.Scan(&id, &seq, &parent, &fromCol, &ref, &onUpd, &onDel, &match); err != nil {
				_ = fRows.Close()
				return nil, err
			}
			toCol := ref.String
			def := fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s (%s) ON DELETE %s", fromCol, parent, toCol, onDel)
			sc.Relations = append(sc.Relations, Relation{
				Table:         tblName,
				Columns:       []string{fromCol},
				ParentTable:   parent,
				ParentColumns: []string{toCol},
				Def:           def,
				Cardinality:   "zero_or_more",
			})
			t.Constraints = append(t.Constraints, Constraint{
				Name:              fmt.Sprintf("fk_%s_%s", tblName, fromCol),
				Type:              "FOREIGN KEY",
				Def:               def,
				Table:             tblName,
				Columns:           []string{fromCol},
				ReferencedTable:   parent,
				ReferencedColumns: []string{toCol},
			})
		}
		_ = fRows.Close()
		sc.Tables = append(sc.Tables, t)
	}
	return sc, nil
}

// SQLiteDDL exports persisted definitions only. SQLite owns implicit indexes
// and virtual table shadow tables (recreated by CREATE VIRTUAL TABLE),
// and the Atlas revision ledger belongs to the migration tool.
func SQLiteDDL(conn *sql.DB) ([]byte, error) {
	rows, err := conn.Query(`SELECT sql FROM sqlite_schema
 WHERE sql IS NOT NULL AND name NOT GLOB 'sqlite_*' AND tbl_name <> 'atlas_schema_revisions'
 AND tbl_name NOT IN (SELECT name FROM pragma_table_list WHERE schema = 'main' AND type = 'shadow')
 ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'index' THEN 1 WHEN 'view' THEN 2 ELSE 3 END, rowid`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ddl strings.Builder
	ddl.WriteString("-- Generated from migrations. DO NOT EDIT.\n")
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		ddl.WriteString(s + ";\n")
	}
	return []byte(ddl.String()), rows.Err()
}
