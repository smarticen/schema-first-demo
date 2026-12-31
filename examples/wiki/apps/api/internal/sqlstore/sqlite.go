package sqlstore

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func ensureSQLiteDir(source string) error {
	if source == ":memory:" || strings.HasPrefix(source, "file:") {
		return nil
	}
	dir := filepath.Dir(source)
	if dir == "" || dir == "." {
		return nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create sqlite dir: %w", err)
	}
	return nil
}

// Configure every physical connection, including those opened after a
// reconnect. Explicit modernc.org/sqlite options take precedence.
func SQLiteSource(source string) (string, error) {
	path, raw, _ := strings.Cut(source, "?")
	if err := ensureSQLiteDir(path); err != nil {
		return "", err
	}
	options, err := url.ParseQuery(raw)
	if err != nil {
		return "", err
	}
	if path == "" {
		path = "file:" // Anonymous temporary database.
	}
	setDefault := func(name, alias, value string) {
		if options.Has("_"+name) || options.Has(alias) {
			return
		}
		for _, pragma := range options["_pragma"] {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(pragma)), name) {
				return
			}
		}
		options.Set("_"+name, value)
	}
	setDefault("busy_timeout", "_timeout", "2000")
	setDefault("foreign_keys", "_fk", "on")
	return path + "?" + options.Encode(), nil
}
