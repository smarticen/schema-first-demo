package cli

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/types/descriptorpb"
)

// inferStarterStorage runs after the model is copied and before rendering
// DB-dependent configuration and Wire providers. Only an unconfigured model
// with an explicit CRUD starter can initialize a new SQLite history.
func inferStarterStorage(outDir string, cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet, include func(string) bool, mappings []string) error {
	if !cfg.inferredNoDB || cfg.Target == targetTypeScript {
		return nil
	}
	candidate := *cfg
	candidate.DB = "sqlite"
	resources, err := sqliteStarter(&candidate, fds, include, mappings)
	if err != nil {
		return err
	}
	sqlDir := filepath.Join(outDir, "internal", "data", "sql")
	if len(resources) == 0 {
		if dirExists(sqlDir) {
			return fmt.Errorf("db: none cannot reuse SQL output at %s, select a clean --out directory", outDir)
		}
		return nil
	}

	// An existing app may have lost its entire migration directory, not
	// just a file. Never manufacture a new reviewed history in its place.
	dir := filepath.Join(sqlDir, "migrations")
	if dirExists(sqlDir) || fileExists(filepath.Join(outDir, "sf.yaml")) || fileExists(filepath.Join(outDir, "go.mod")) {
		if err := checkHistory(dir); err != nil {
			return fmt.Errorf("restore the existing SQLite history or select a clean --out directory: %w", err)
		}
	} else {
		override := filepath.Join(outDir, cfg.Codegen.TemplateDir)
		if err := publishInitialMigration(outDir, dir, override, resources); err != nil {
			return err
		}
	}
	cfg.DB = candidate.DB
	cfg.inferredNoDB = false
	return nil
}

// Starter selection and field projection belong to the same model used by
// the Go plugin. Imported services cannot select a database for this app.
func sqliteStarter(cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet, include func(string) bool, mappings []string) ([]*resourceSpec, error) {
	if cfg.DB != "sqlite" || cfg.Target == targetTypeScript {
		return nil, nil
	}
	if !slices.ContainsFunc(fds.GetFile(), func(f *descriptorpb.FileDescriptorProto) bool {
		return len(f.GetService()) > 0 && (include == nil || include(f.GetName()))
	}) {
		return nil, nil
	}
	p, err := codegen.ParseDescriptors(codegen.Options{
		GoOnly: true, GoModule: cfg.GoModule, GoMappings: mappings,
		IncludeFile: include, DefaultLanguage: cfg.language(), DB: cfg.DB,
	}, fds)
	if err != nil {
		return nil, err
	}
	return p.StarterStorage()
}

func checkStarterStorage(db *sql.DB, r *resourceSpec) error {
	var actual string
	err := db.QueryRow("SELECT field_types FROM __sf_resource_types WHERE table_name = ?", r.Table).Scan(&actual)
	if err != nil {
		return fmt.Errorf("SQLite types for %s: %w. Review existing data and add a new migration to register its types:\n%s\n%s", r.Table, err, r.StorageCatalog(), r.StorageRegistration())
	}
	if expected := r.StorageSignature(); actual != expected {
		return fmt.Errorf("SQLite types for %s: migrations specify %s, Protobuf requires %s. Add a reviewed migration converting the data and updating __sf_resource_types", r.Table, actual, expected)
	}
	check, err := db.Prepare(r.StorageColumnCheck())
	if err != nil {
		return err
	}
	defer func() { _ = check.Close() }()
	for _, field := range r.Fields {
		c := field.SQLiteColumn()
		var valid bool
		if err := check.QueryRow(r.Table, c.ColumnName, c.Index, c.Unique).Scan(&valid); err != nil {
			return fmt.Errorf("inspect SQLite column %s.%s: %w", r.Table, c.ColumnName, err)
		}
		if !valid {
			return fmt.Errorf("SQLite schema for %s.%s does not match the Protobuf column or index options. Add a reviewed migration", r.Table, c.ColumnName)
		}
	}
	var validUnique bool
	if err := db.QueryRow(r.ActiveUniqueCheck()).Scan(&validUnique); err != nil {
		return fmt.Errorf("inspect SQLite relationship indexes for %s: %w", r.Table, err)
	}
	if !validUnique {
		return fmt.Errorf("SQLite relationship uniqueness mismatch for %s. Add a reviewed migration", r.Table)
	}
	triggers := r.ReferenceTriggers()
	for _, trigger := range triggers {
		var ddl string
		if err := db.QueryRow("SELECT sql FROM sqlite_schema WHERE type='trigger' AND name=?", trigger.Name).Scan(&ddl); err != nil || ddl != trigger.SQL {
			return fmt.Errorf("SQLite reference trigger %s missing or changed. Add a reviewed migration", trigger.Name)
		}
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='trigger' AND name GLOB ?", r.ReferenceTriggerPattern()).Scan(&count); err != nil || count != len(triggers) {
		return fmt.Errorf("unexpected SQLite reference triggers for %s. Add a reviewed migration", r.Table)
	}
	if query := r.ReferenceViolationCheck(); query != "" {
		var violation bool
		if err := db.QueryRow(query).Scan(&violation); err != nil {
			return fmt.Errorf("check SQLite references for %s: %w", r.Table, err)
		}
		if violation {
			return fmt.Errorf("active rows of %s reference a missing or deleted parent. Add a reviewed migration", r.Table)
		}
	}
	return nil
}
