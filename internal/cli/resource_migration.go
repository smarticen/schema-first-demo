package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
)

type resourceFile struct {
	path string
	body []byte
}

// resourceMigration runs only on explicit request. The resulting file belongs
// to the application. Neither sf generate nor sf verify rewrites or hashes it.
func resourceMigration(project string, cfg *ProjectConfig, table string, fields []resourceField, softDelete bool) (resourceFile, error) {
	if strings.HasPrefix(table, "sqlite_") {
		return resourceFile{}, fmt.Errorf("SQLite reserves table names beginning with sqlite_")
	}
	dir := cfg.migrationDir(project)
	latest, err := checkedResourceHistory(project, dir, table)
	if err != nil {
		return resourceFile{}, err
	}
	// Atlas writes atlas.sum as well as the empty migration. Ask it for a
	// filename in isolation so the project's reviewed checksum stays intact.
	tmp, err := os.MkdirTemp("", "sf-migration-*")
	if err != nil {
		return resourceFile{}, err
	}
	defer os.RemoveAll(tmp)
	if _, err := atlas(tmp, "migrate", "new", "--dir", migrationURL(tmp), "create_"+table); err != nil {
		return resourceFile{}, err
	}
	names, err := filepath.Glob(filepath.Join(tmp, "*_create_"+table+".sql"))
	if err != nil || len(names) != 1 {
		return resourceFile{}, fmt.Errorf("expected one new Atlas migration for %s, got %d", table, len(names))
	}
	filename := filepath.Base(names[0])
	version, _, _ := strings.Cut(filename, "_")
	if version <= latest {
		return resourceFile{}, fmt.Errorf("migration version %s must follow %s, check the migration history or retry in a second", version, latest)
	}

	override := modelTemplateDir(project, cfg)
	body, err := codegen.RenderTemplate(override, "resource_migration.sql.tmpl", resourceSpec{Table: table, Fields: fields, SoftDelete: softDelete})
	if err != nil {
		return resourceFile{}, err
	}
	return resourceFile{filepath.Join(dir, filename), body}, nil
}

// Validate checksums without executing SQL or consulting a deployment URL.
func checkedResourceHistory(project, dir, table string) (string, error) {
	root, err := os.OpenRoot(project)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	rel, err := filepath.Rel(project, dir)
	if err != nil {
		return "", err
	}
	f, err := root.Open(rel)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil // The first migration in a new project.
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	files, err := f.ReadDir(-1)
	if err != nil {
		return "", err
	}
	latest := ""
	hasHistory := false
	for _, file := range files {
		name := file.Name()
		if name != "atlas.sum" && !strings.HasSuffix(name, ".sql") {
			continue
		}
		if !file.Type().IsRegular() {
			return "", fmt.Errorf("migration entry %s must be a regular file", name)
		}
		hasHistory = true
		if name == "atlas.sum" {
			continue
		}
		version, action, _ := strings.Cut(strings.TrimSuffix(name, ".sql"), "_")
		if action == "create_"+table {
			return "", fmt.Errorf("migration for %s already exists in %s", table, name)
		}
		latest = max(latest, version)
	}
	if hasHistory {
		if err := checkHistory(dir); err != nil {
			return "", err
		}
	}
	return latest, nil
}

// Root confines every create to the project. Exclusive creation and rollback
// protect existing migrations and leave no partial resources on ordinary errors.
func createResourceFiles(project string, files []resourceFile) (err error) {
	root, err := os.OpenRoot(project)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	var created []string
	defer func() {
		if err != nil {
			for _, path := range created {
				_ = root.Remove(path)
			}
		}
	}()
	for _, file := range files {
		rel, err := filepath.Rel(project, file.path)
		if err != nil {
			return err
		}
		if err := root.MkdirAll(filepath.Dir(rel), 0755); err != nil {
			return err
		}
		f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		created = append(created, rel)
		_, writeErr := f.Write(file.body)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return err
		}
	}
	if info, err := root.Lstat("buf.yaml"); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("buf.yaml must be a regular file")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := EnsureBufProtovalidateDep(project); err != nil {
		return err
	}
	for _, file := range files {
		fmt.Printf("[ADD] created %s\n", file.path)
	}
	return nil
}
