package cli

import (
	"database/sql"
	"fmt"
	"path/filepath"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
	"schema-first-demo/internal/plugin/sfgo"

	"google.golang.org/protobuf/types/descriptorpb"
)

// starterResources resolves the storage requirement without initializing any
// SQL history. The read-only plan and the generator share this decision.
func starterResources(cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet, include func(string) bool, mappings []string) ([]*resourceSpec, error) {
	resources, err := sfgo.InferStorage(codegen.Options{
		GoModule: cfg.GoModule, GoMappings: mappings, IncludeFile: include,
	}, fds)
	if err == nil && len(resources) == 0 && cfg.DB == "sqlite" {
		return nil, fmt.Errorf("db: sqlite requires migrations in schema/sql/migrations or a CRUD model")
	}
	return resources, err
}

// inferStarterStorage runs after the model is copied and before rendering
// DB-dependent configuration and Wire providers. Only an unconfigured model
// with an explicit CRUD starter can initialize a new SQLite history.
func inferStarterStorage(outDir string, cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet, include func(string) bool, mappings []string) error {
	if !cfg.inferredNoDB || cfg.plan().NodeServer() {
		return nil
	}
	resources, err := starterResources(cfg, fds, include, mappings)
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
	cfg.DB = "sqlite"
	cfg.inferredNoDB = false
	return nil
}

func checkStarterStorage(db *sql.DB, r *resourceSpec) error {
	return migration.CheckSQLiteStorage(db, r)
}
