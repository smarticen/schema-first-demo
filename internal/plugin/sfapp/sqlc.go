package sfapp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
)

// SQLCLayout supplies trusted settings to the shared sqlc and data templates.
type SQLCLayout struct {
	SharedQueries   bool
	SQLCAlternative string
	SQLC            bool
	SQLCSchema      bool
}

// StageSQLC keeps sqlc configuration under generator control. A binding supplies SQL
// inputs only, never a plugin, command or output path.
func StageSQLC(source, db, root string, b *codegen.Bindings) (SQLCLayout, error) {
	var layout SQLCLayout
	if b == nil || !b.SQLC {
		return layout, nil
	}
	if source == "" || db == "none" {
		return layout, fmt.Errorf("sqlc bindings require an application source with a database")
	}
	src, err := os.OpenRoot(source)
	if err != nil {
		return layout, err
	}
	defer func() { _ = src.Close() }()
	layout.SQLC = b.SQLC
	base, err := migration.SourceSQLDir(src.FS(), db)
	if err != nil {
		return layout, err
	}
	if b.SQLCAlternative != "" {
		if db != "sqlite" || b.SQLCAlternative != "postgres" {
			return layout, fmt.Errorf("sqlc_alternative requires sqlite with postgres")
		}
		layout.SQLCAlternative = b.SQLCAlternative
		for _, dialect := range []string{"sqlite", "postgres"} {
			dest := filepath.Join(root, sqlRoot, dialect, "migrations")
			if err := migration.AssembleHistory(src.FS(), "schema/sql/"+dialect+"/migrations", dest); err != nil {
				return layout, err
			}
			if err := migration.Atlas("atlas").CheckHistory(dest); err != nil {
				return layout, err
			}
		}
		if base != "schema/sql" {
			if err := copySourceTree(src.FS(), "schema/sql/queries", root, sqlRoot+"/shared"); err == nil {
				layout.SharedQueries = true
				for _, dir := range []string{"queries", "postgres/queries"} {
					if err := os.MkdirAll(filepath.Join(root, sqlRoot, dir), 0755); err != nil {
						return layout, err
					}
				}
			} else if !os.IsNotExist(err) {
				return layout, err
			}
		}
		if err := copySourceTree(src.FS(), "schema/sql/postgres/queries", root, sqlRoot+"/postgres/queries"); err != nil && (!layout.SharedQueries || !os.IsNotExist(err)) {
			return layout, err
		}
	}
	schema := base + "/sqlc_schema.sql"
	if _, err := src.Stat(schema); err == nil {
		if err := copySourceFile(src.FS(), schema, root, sqlRoot+"/sqlc_schema.sql"); err != nil {
			return layout, err
		}
		layout.SQLCSchema = true
	} else if !os.IsNotExist(err) {
		return layout, err
	}
	return layout, nil
}

// CheckOutputs prevents sqlc from overwriting a package emitted by custom templates.
func (layout SQLCLayout) CheckOutputs(root string) error {
	if !layout.SQLC {
		return nil
	}
	if layout.SharedQueries {
		shared, err := os.ReadDir(filepath.Join(root, sqlRoot, "shared"))
		if err != nil {
			return err
		}
		for _, entry := range shared {
			if !strings.HasSuffix(entry.Name(), ".sql") {
				continue
			}
			for _, dir := range []string{"queries", "postgres/queries"} {
				if _, err := os.Stat(filepath.Join(root, sqlRoot, dir, entry.Name())); err == nil {
					return fmt.Errorf("shared sqlc query file %q conflicts with %s", entry.Name(), dir)
				} else if !os.IsNotExist(err) {
					return err
				}
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "internal", "queries")); err == nil {
		return fmt.Errorf("sqlc would overwrite existing internal/queries")
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}
