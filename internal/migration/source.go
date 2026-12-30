package migration

import (
	"fmt"
	"io/fs"
	"os"
	"path"
)

// SourceSQLDir selects one complete set of SQL inputs. A legacy migration
// history must never be replayed with queries from a dialect subdirectory.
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
		case "migrations", "queries", "schema", "sqlc_schema.sql":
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
