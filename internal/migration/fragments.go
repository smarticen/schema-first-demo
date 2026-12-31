package migration

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// SharedVersions checks the shared migration directory when a dialect
// directory is in use. Only versioned fragments can be shared. Each
// dialect owns its assembled history and checksum.
func SharedVersions(tree fs.FS) (bool, error) {
	entries, err := fs.ReadDir(tree, "schema/sql/migrations")
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if !e.IsDir() || !versionDir(e.Name()) {
			return false, fmt.Errorf("conflicting SQL histories: expected only version directories under schema/sql/migrations, found %s", e.Name())
		}
	}
	if len(entries) == 0 {
		return false, fmt.Errorf("conflicting SQL histories: empty schema/sql/migrations alongside dialect directory")
	}
	return true, nil
}

func versionDir(name string) bool {
	prefix, _, _ := strings.Cut(name, "_")
	return prefix != "" && strings.Trim(prefix, "0123456789") == "" && !strings.HasSuffix(name, ".sql")
}

// AssembleHistory concatenates source bytes in filename order, without adding
// delimiters or changing transaction directives, line endings or checksums.
func AssembleHistory(tree fs.FS, dir, dest string) error {
	dirs := []string{dir}
	if dir != "schema/sql/migrations" {
		shared, err := SharedVersions(tree)
		if err != nil {
			return err
		}
		if shared {
			dirs = append(dirs, "schema/sql/migrations")
		}
	}
	files := map[string]string{}
	groups := map[string]map[string]string{}
	for _, base := range dirs {
		entries, err := fs.ReadDir(tree, base)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			full := path.Join(base, name)
			if !e.IsDir() {
				if !e.Type().IsRegular() {
					return fmt.Errorf("invalid migration file %s", full)
				}
				files[name] = full
				continue
			}
			if !versionDir(name) {
				return fmt.Errorf("invalid migration version directory %s", full)
			}
			out := name + ".sql"
			if groups[out] == nil {
				groups[out] = map[string]string{}
			}
			parts, err := fs.ReadDir(tree, full)
			if err != nil {
				return err
			}
			for _, part := range parts {
				if !part.Type().IsRegular() || !strings.HasSuffix(part.Name(), ".sql") {
					return fmt.Errorf("invalid migration fragment %s/%s", full, part.Name())
				}
				if _, ok := groups[out][part.Name()]; ok {
					return fmt.Errorf("duplicate migration fragment %s/%s", name, part.Name())
				}
				groups[out][part.Name()] = path.Join(full, part.Name())
			}
		}
	}
	if err := os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	for name, parts := range groups {
		if _, ok := files[name]; ok || len(parts) == 0 {
			return fmt.Errorf("conflicting or empty migration %s", name)
		}
		var body []byte
		for _, part := range slices.Sorted(maps.Keys(parts)) {
			raw, err := fs.ReadFile(tree, parts[part])
			if err != nil {
				return err
			}
			body = append(body, raw...)
		}
		if err := os.WriteFile(filepath.Join(dest, name), body, 0644); err != nil {
			return err
		}
	}
	for name, source := range files {
		raw, err := fs.ReadFile(tree, source)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dest, name), raw, 0644); err != nil {
			return err
		}
	}
	return nil
}

// MaterializedHistory gives Atlas a flat, disposable directory only when
// reviewing dialect sources. Callers keep using flat standalone trees as-is.
func MaterializedHistory(dir string) (string, func(), error) {
	noop := func() {}
	base := filepath.Dir(dir)
	parent := filepath.Dir(base)
	if filepath.Base(dir) != "migrations" || filepath.Base(parent) != "sql" || filepath.Base(filepath.Dir(parent)) != "schema" {
		return dir, noop, nil
	}
	dialect := filepath.Base(base)
	if dialect != "sqlite" && dialect != "postgres" && dialect != "mysql" {
		return dir, noop, nil
	}
	tree := os.DirFS(filepath.Dir(filepath.Dir(parent)))
	shared, err := SharedVersions(tree)
	if err != nil {
		return "", noop, err
	}
	if !shared {
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			return "", noop, err
		}
		if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.IsDir() }) {
			return dir, noop, nil
		}
	}
	temp, err := os.MkdirTemp("", "sf-history-*")
	if err != nil {
		return "", noop, err
	}
	cleanup := func() { _ = os.RemoveAll(temp) }
	if err := AssembleHistory(tree, "schema/sql/"+dialect+"/migrations", temp); err != nil {
		cleanup()
		return "", noop, err
	}
	return temp, cleanup, nil
}
