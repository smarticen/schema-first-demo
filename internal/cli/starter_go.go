package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/templates"
)

// newGoResourceApp initializes a fresh staging directory after the API has
// been written. Only hash the initial schema here, never apply it to a database.
func newGoResourceApp(root string, data projectTemplateData, spec resourceSpec) error {
	// Render the resource-specific authentication hook before the generic
	// skeleton fills in missing files. Later generations preserve this hook.
	for _, rel := range []string{"sf.yaml", "README.md", "proto/conf/conf.proto", "internal/server/hooks.go"} {
		raw, err := templates.FS.ReadFile("kratos-layout/" + rel + ".tmpl")
		if err != nil {
			return err
		}
		if err := writeTemplateFile(filepath.Join(root, rel), raw, true, data, "", rel); err != nil {
			return err
		}
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return err
	}
	if err := BootstrapSkeleton(root, cfg); err != nil {
		return err
	}
	if err := SyncCompileTimeProtos(root, data.GoModule); err != nil {
		return err
	}
	if serverDB(data.DB) {
		return nil
	}
	return initialResourceMigration(root, spec)
}

func initialResourceMigration(root string, spec resourceSpec) error {
	return publishInitialMigration(root, migrationDir(root), "", []*resourceSpec{&spec})
}

// Hash a private directory, then publish both files together. Atlas never
// receives an existing application's migration directory for hashing.
func publishInitialMigration(root, dir, override string, resources []*resourceSpec) error {
	if len(resources) == 0 {
		return fmt.Errorf("cannot initialize an empty resource schema")
	}
	var sql []byte
	changed, err := codegen.TemplateChanged(override, "sql/resource_migration.sql.tmpl")
	if err != nil {
		return err
	}
	if hasCRUDModels(root) && !changed {
		sql, err = codegen.ModelSQLiteMigration(resources)
	} else {
		sql, err = codegen.InitialSQLiteMigrations(override, resources)
	}
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(root, ".sf-migrations-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	name := "001_create_resources.sql"
	if len(resources) == 1 {
		name = "001_create_" + resources[0].Table + ".sql"
	}
	if err := os.WriteFile(filepath.Join(stage, name), sql, 0644); err != nil {
		return err
	}
	if _, err := atlas(stage, "migrate", "hash", "--dir", migrationURL(stage)); err != nil {
		return err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return err
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = project.Close() }()
	if _, err := project.Lstat(rel); err == nil {
		return fmt.Errorf("refusing to replace existing migrations in %s", dir)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := project.MkdirAll(filepath.Dir(rel), 0755); err != nil {
		return err
	}
	if err := os.Chmod(stage, 0755); err != nil {
		return err
	}
	return project.Rename(filepath.Base(stage), rel)
}
