package migration

import (
	"fmt"
	"io/fs"
	"os"
	"path"
)

// SourceSQLDir prefers schema/sql/<dialect> when present. Single-dialect
// projects can keep their SQL directly in schema/sql. Never borrow inputs
// from a sibling dialect.
func SourceSQLDir(tree fs.FS, dialect string) (string, error) {
	const base = "schema/sql"
	switch dialect {
	case "", "none":
		dialect = "sqlite"
	case "sqlite", "postgres", "mysql":
	default:
		return "", fmt.Errorf("unknown SQL dialect %q", dialect)
	}
	scoped := path.Join(base, dialect)
	if _, err := fs.Stat(tree, scoped); err == nil {
		if _, err := SharedVersions(tree); err != nil {
			return "", err
		}
		return scoped, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	// A sibling dialect alone does not establish an unscoped SQL source.
	entries, err := fs.ReadDir(tree, base)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	var sibling bool
	for _, entry := range entries {
		switch entry.Name() {
		case "migrations", "queries", "sqlc_schema.sql":
			return base, nil
		case "sqlite", "postgres", "mysql":
			sibling = true
		}
	}
	if sibling {
		return scoped, nil
	}
	return base, nil
}
