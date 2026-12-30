package sfapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
)

const sqlRoot = "internal/data/sql"
const firstMigration = "001_create_resources.sql"

type storageModel struct {
	migration.Model
	// The checksum ties the model to its exact Atlas history. Refuse to
	// auto-diff against a different collection of application-owned tables.
	Checksum string `json:"checksum"`
}

func desiredSchema(db, override string, resources []*codegen.ResourceSpec) ([]byte, error) {
	if len(resources) == 0 {
		return []byte("-- No managed tables.\n"), nil
	}
	if db == "sqlite" {
		return codegen.InitialSQLiteMigrations(override, resources)
	}
	return codegen.ServerSchema(db, override, resources)
}

// A standalone build and a new managed project share the same initial SQL.
// Only a project with previous migrations needs Atlas's scratch database.
func renderMigrations(root, db, override string, resources []*codegen.ResourceSpec) error {
	if len(resources) == 0 {
		return fmt.Errorf("cannot initialize an empty resource schema")
	}
	ddl, err := desiredSchema(db, override, resources)
	if err != nil {
		return err
	}
	if err := writeFile(root, sqlRoot+"/migrations/"+firstMigration, ddl); err != nil {
		return err
	}
	if err := writeFile(root, sqlRoot+"/snapshot/schema.sql", ddl); err != nil {
		return err
	}
	return runGoTool(filepath.Join(root, sqlRoot), "atlas", "migrate", "hash", "--dir", "file://migrations")
}

func renderProjectMigrations(root string, cfg Config, resources []*codegen.ResourceSpec) error {
	if cfg.sourceHistory {
		dir := filepath.Join(root, sqlRoot, "migrations")
		var ddl, metadata []byte
		var err error
		if cfg.DB == "sqlite" {
			ddl, metadata, err = migration.ReplaySQLite(dir, cfg.Name)
		} else {
			ddl, metadata, err = migration.Atlas("atlas").InspectServer(dir, cfg.DB)
		}
		if err != nil {
			return err
		}
		if err := writeFile(root, sqlRoot+"/snapshot/schema.sql", ddl); err != nil {
			return err
		}
		return writeFile(root, sqlRoot+"/snapshot/schema.json", metadata)
	}
	if cfg.Project == "" {
		if len(resources) == 0 {
			return nil
		}
		return renderMigrations(root, cfg.DB, cfg.TemplateDir, resources)
	}
	project, err := os.OpenRoot(cfg.Project)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if project != nil {
		defer func() { _ = project.Close() }()
		if _, err = project.Stat(sqlRoot); err == nil {
			return updateHistory(root, cfg, resources, project.FS())
		}
		if !os.IsNotExist(err) {
			return err
		}
	}
	if len(resources) == 0 {
		return nil
	}
	initial := migration.Project(cfg.DB, resources)
	if _, err := migration.Evolve(migration.Model{Driver: cfg.DB}, &initial, resources); err != nil {
		return err
	}
	if err := renderMigrations(root, cfg.DB, cfg.TemplateDir, resources); err != nil {
		return err
	}
	return saveStorageModel(root, initial)
}

func saveStorageModel(root string, model migration.Model) error {
	sum, err := os.ReadFile(filepath.Join(root, sqlRoot, "migrations/atlas.sum"))
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(storageModel{model, checksum(sum)}, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(root, sqlRoot+"/crud-model.json", append(raw, '\n'))
}

func checksum(sum []byte) string {
	line, _, _ := strings.Cut(string(sum), "\n")
	return line
}

func stageHistory(root string, previous fs.FS) ([]byte, error) {
	const dir = sqlRoot + "/migrations"
	entries, err := fs.ReadDir(previous, dir)
	if err != nil {
		return nil, fmt.Errorf("restore the migration history: %w", err)
	}
	var sum []byte
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || name != "atlas.sum" && !strings.HasSuffix(name, ".sql") {
			return nil, fmt.Errorf("unexpected file in managed migration history: %s", name)
		}
		body, err := fs.ReadFile(previous, dir+"/"+name)
		if err != nil {
			return nil, err
		}
		if name == "atlas.sum" {
			sum = body
		}
		if err := writeFile(root, dir+"/"+name, body); err != nil {
			return nil, err
		}
	}
	if len(entries) < 2 || len(sum) == 0 {
		return nil, fmt.Errorf("restore SQL migrations and atlas.sum in %s", dir)
	}
	if err := validateHistory(filepath.Join(root, sqlRoot)); err != nil {
		return nil, err
	}
	return sum, nil
}

func validateHistory(work string) error {
	return runGoTool(work, "atlas", "migrate", "validate", "--dir", "file://migrations")
}

func updateHistory(root string, cfg Config, resources []*codegen.ResourceSpec, previous fs.FS) error {
	sum, err := stageHistory(root, previous)
	if err != nil {
		return err
	}
	before, err := fs.ReadFile(previous, sqlRoot+"/snapshot/schema.sql")
	if err != nil {
		return fmt.Errorf("restore the previous schema snapshot: %w", err)
	}
	old, err := priorStorageModel(previous, cfg, resources, sum, before)
	if err != nil {
		return err
	}
	if cfg.DB == "none" && len(resources) == 0 {
		cfg.DB = old.Driver
	}
	current := migration.Project(cfg.DB, resources)
	evolution, err := migration.Evolve(old, &current, resources)
	if err != nil {
		return err
	}
	desired, err := desiredSchema(cfg.DB, cfg.TemplateDir, resources)
	if err != nil {
		return err
	}
	if err := writeFile(root, sqlRoot+"/snapshot/schema.sql", desired); err != nil {
		return err
	}
	if !bytes.Equal(before, desired) || evolution.HasSteps() {
		work := filepath.Join(root, sqlRoot)
		switch cfg.DB {
		case "sqlite":
			err = planSQLiteChanges(work, before, desired, resources, evolution)
		case "postgres", "mysql":
			if evolution.HasSteps() {
				err = evolution.StageServerChange(work, cfg.DB, "snapshot/schema.sql")
			} else {
				err = runGoTool(work, "atlas", "migrate", "diff", "update_resources",
					"--dir", "file://migrations", "--dev-url", migration.DevURL(cfg.DB),
					"--to", "file://snapshot/schema.sql")
			}
		default:
			return fmt.Errorf("unsupported migration driver %q", cfg.DB)
		}
		if err != nil {
			return err
		}
		if err := validateHistory(work); err != nil {
			return err
		}
		name, body, err := migration.PendingMigration(filepath.Join(cfg.Project, sqlRoot, "migrations"), filepath.Join(work, "migrations"))
		if err != nil {
			return err
		}
		if name != "" {
			if evolution.NeedsReview(cfg.DB, body) {
				fmt.Fprintf(os.Stderr, "WARNING: %s contains potentially destructive changes. Review SQL and back up data before applying.\n", name)
			} else {
				fmt.Fprintf(os.Stderr, "Review %s before applying.\n", name)
			}
		}
	}
	return saveStorageModel(root, current)
}

// Older one-shot builds had no model sidecar. Adopt them only with the
// original inputs and matching baseline. The project reconciler separately
// checks the model-derived service, SDK and binding files before publication.
func priorStorageModel(previous fs.FS, cfg Config, resources []*codegen.ResourceSpec, sum, before []byte) (migration.Model, error) {
	var prior storageModel
	raw, err := fs.ReadFile(previous, sqlRoot+"/crud-model.json")
	if os.IsNotExist(err) {
		entries, err := fs.ReadDir(previous, sqlRoot+"/migrations")
		if err != nil {
			return migration.Model{}, err
		}
		baseline, err := fs.ReadFile(previous, historyPrefix+firstMigration)
		if err != nil {
			return migration.Model{}, fmt.Errorf("cannot adopt history without %s: %w", firstMigration, err)
		}
		want, err := desiredSchema(cfg.DB, cfg.TemplateDir, resources)
		if err != nil {
			return migration.Model{}, err
		}
		if len(entries) != 2 || !bytes.Equal(before, baseline) || !bytes.Equal(before, want) {
			return migration.Model{}, fmt.Errorf("regenerate the original model before adopting a one-shot project")
		}
		return migration.Project(cfg.DB, resources), nil
	}
	if err != nil {
		return migration.Model{}, err
	}
	if err := json.Unmarshal(raw, &prior); err != nil || prior.Tables == nil || prior.Driver == "" || prior.Checksum == "" {
		return migration.Model{}, fmt.Errorf("invalid crud-model.json, restore the reviewed model")
	}
	if prior.Checksum != checksum(sum) {
		return migration.Model{}, fmt.Errorf("atlas.sum no longer matches crud-model.json, restore the reviewed history")
	}
	if err := restoreFieldNumbers(previous, &prior.Model, resources); err != nil {
		return migration.Model{}, err
	}
	return prior.Model, nil
}
