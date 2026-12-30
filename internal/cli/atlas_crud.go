package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
)

type crudSchema migration.Model

func modelSchema(driver string, resources []*resourceSpec) crudSchema {
	return crudSchema(migration.Project(driver, resources))
}

func (s crudSchema) compatibleWith(old crudSchema) error {
	return migration.Model(s).Check(migration.Model(old), false)
}

var unsafeAtlasDDL = migration.UnsafeDDL

func planServerHistory(root string, cfg *ProjectConfig, resources []*resourceSpec, publish, preview bool) ([]byte, []byte, error) {
	desired, err := codegen.ServerSchema(cfg.DB, filepath.Join(root, cfg.Codegen.TemplateDir), resources)
	if err != nil {
		return nil, nil, err
	}
	dir := cfg.migrationDir(root)
	model := modelSchema(cfg.DB, resources)
	manifest := filepath.Join(filepath.Dir(dir), "crud-model.json")
	raw, err := os.ReadFile(manifest)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	var previous crudSchema
	var evolution *migration.Evolution
	if raw != nil {
		if err = json.Unmarshal(raw, &previous); err != nil || previous.Tables == nil {
			return nil, nil, fmt.Errorf("invalid %s, restore the reviewed model", manifest)
		}
		// Old CLI manifests did not record field numbers. Only bind those
		// inputs by name after checking the original physical projection.
		if len(previous.Resources) == 0 {
			if err := model.compatibleWith(previous); err != nil {
				if !preview {
					return nil, nil, fmt.Errorf("restore the original model to record field numbers: %w", err)
				}
				fmt.Fprintln(os.Stderr, "Review required:", err)
			} else {
				for table, fields := range previous.Tables {
					for name, c := range fields {
						c.Number = model.Tables[table][name].Number
						c.Composite = model.Tables[table][name].Composite
						fields[name] = c
					}
				}
			}
		}
		evolution, err = migration.Evolve(migration.Model(previous), (*migration.Model)(&model), resources)
		if err != nil {
			return nil, nil, err
		}
		if evolution.Review != "" && !preview {
			return nil, nil, fmt.Errorf("%s. Inspect with sf migrate diff --dry-run", evolution.Review)
		}
	}
	stage, err := os.MkdirTemp(root, ".sf-atlas-*")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	work := filepath.Join(stage, "migrations")
	if err = os.Mkdir(work, 0755); err != nil {
		return nil, nil, err
	}
	var sum []byte
	if dirExists(dir) || raw != nil || fileExists(filepath.Join(filepath.Dir(dir), "snapshot", "schema.sql")) {
		if err = checkHistory(dir); err != nil {
			return nil, nil, err
		}
		if sum, err = os.ReadFile(filepath.Join(dir, "atlas.sum")); err != nil {
			return nil, nil, err
		}
		if err = os.CopyFS(work, os.DirFS(dir)); err != nil {
			return nil, nil, err
		}
		if err = checkHistory(work); err != nil {
			return nil, nil, err
		}
	}
	if err = os.WriteFile(filepath.Join(stage, "desired.sql"), desired, 0644); err != nil {
		return nil, nil, err
	}
	name := "update_resources"
	if sum == nil {
		name = "create_resources"
	}
	args := []string{"migrate", "diff", name, "--dir", migrationURL(work), "--dev-url", atlasDevURL(cfg.DB), "--to", "file://desired.sql"}
	if evolution != nil && evolution.HasSteps() {
		err = evolution.StageServerChange(stage, cfg.DB, "desired.sql")
	} else {
		_, err = atlas(stage, args...)
	}
	if err != nil {
		return nil, nil, err
	}
	file, body, err := migration.PendingMigration(dir, work)
	if err != nil {
		return nil, nil, err
	}
	if preview {
		if file == "" {
			fmt.Println("No schema changes")
		} else {
			fmt.Print(string(body))
		}
		return nil, nil, nil
	}
	if file != "" {
		if sum != nil && raw == nil {
			return nil, nil, fmt.Errorf("refusing to change application-owned SQL without %s, review sf migrate diff --dry-run", manifest)
		}
		if evolution.NeedsReview(cfg.DB, body) {
			return nil, nil, fmt.Errorf("destructive Atlas change detected, review sf migrate diff --dry-run and write a data migration")
		}
	}
	ddl, metadata, err := inspectHistory(work, cfg)
	if err != nil {
		return nil, nil, err
	}
	if !publish || (raw == nil && sum != nil) {
		if file != "" {
			fmt.Printf("[%s] Replayed pending migration %s in isolation\n", cfg.Name, file)
		}
		return ddl, metadata, nil
	}
	next, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	next = append(next, '\n')
	if file != "" || !bytes.Equal(next, raw) {
		if err = os.WriteFile(filepath.Join(stage, "crud-model.json"), next, 0644); err != nil {
			return nil, nil, err
		}
		if err = publishAtlasPlan(root, dir, work, file, sum, raw); err != nil {
			return nil, nil, err
		}
		if file != "" {
			fmt.Printf("[%s] Appended %s. Review before applying.\n", cfg.Name, file)
		}
	}
	return ddl, metadata, nil
}

// Recheck both inputs immediately before publishing. New files are linked
// without replacement. Prior versions are never opened for writing.
func publishAtlasPlan(root, dir, work, file string, sum, manifest []byte) error {
	project, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = project.Close() }()
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return err
	}
	stage, err := filepath.Rel(root, work)
	if err != nil {
		return err
	}
	base := filepath.Dir(rel)
	model := filepath.Join(base, "crud-model.json")
	if err = project.MkdirAll(base, 0755); err != nil {
		return err
	}
	current, err := project.ReadFile(model)
	if (err != nil && !os.IsNotExist(err)) || !bytes.Equal(manifest, current) {
		return fmt.Errorf("model changed during Atlas planning, retry")
	}
	saveModel := func() error { return project.Rename(filepath.Join(filepath.Dir(stage), "crud-model.json"), model) }
	if sum == nil {
		if _, err = project.Lstat(rel); !os.IsNotExist(err) {
			return fmt.Errorf("refusing to replace migrations in %s", dir)
		}
		if err = project.Rename(stage, rel); err != nil {
			return err
		}
		if err = saveModel(); err != nil {
			return errors.Join(err, project.Rename(rel, stage))
		}
		return nil
	}
	if err = checkHistory(dir); err != nil {
		return err
	}
	checksum := filepath.Join(rel, "atlas.sum")
	if cur, err := project.ReadFile(checksum); err != nil || !bytes.Equal(sum, cur) {
		return fmt.Errorf("history changed during Atlas planning, retry")
	}
	if file == "" {
		return saveModel()
	}
	path := filepath.Join(rel, file)
	if err = project.Link(filepath.Join(stage, file), path); err != nil {
		return err
	}
	if err = project.Rename(filepath.Join(stage, "atlas.sum"), checksum); err != nil {
		return errors.Join(err, project.Remove(path))
	}
	if err = saveModel(); err != nil {
		return errors.Join(err, project.Remove(path), project.WriteFile(checksum, sum, 0644))
	}
	return nil
}

// Build the descriptor graph in a scratch copy, including CRUD expansion.
// Even a dry-run against an edited model must leave generated APIs intact.
func diffCRUDModel(root, source string, preview bool) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return err
	}
	if isSchemaOnlyDir(root) || !serverDB(cfg.DB) {
		return fmt.Errorf("sf migrate diff requires a generated postgres or mysql application in --dir")
	}
	temp, err := os.MkdirTemp("", "sf-model-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temp) }()
	env := buildToolEnv()
	if source != "" {
		source, err = filepath.Abs(source)
		if err != nil {
			return err
		}
		src, err := loadBuildConfig(source, cfg.Target, cfg.DB)
		if err != nil {
			return err
		}
		if err = materializeSchemaDir(source, temp, src); err != nil {
			return err
		}
	} else {
		for _, name := range []string{"proto", cfg.Codegen.TemplateDir} {
			if !projectSubdir(name) {
				return fmt.Errorf("expected a project-local directory for %s", name)
			}
			if dir := filepath.Join(root, name); dirExists(dir) {
				if err = copyDirRecursive(dir, filepath.Join(temp, name)); err != nil {
					return err
				}
			}
		}
		for _, name := range []string{"buf.yaml", "buf.lock", "buf.gen.yaml", modelConfig, crudContracts, schemaAPIInputs} {
			if data, err := os.ReadFile(filepath.Join(root, name)); err == nil {
				to := filepath.Join(temp, name)
				if err = os.MkdirAll(filepath.Dir(to), 0755); err != nil {
					return err
				}
				if err = os.WriteFile(to, data, 0644); err != nil {
					return err
				}
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		if err = prepareModelWorkspace(temp, cfg, env); err != nil {
			return err
		}
	}
	fds, err := buildAPIDescriptors(temp, env)
	if err != nil {
		return err
	}
	app, err := prepareApplication(temp, cfg, fds)
	if err != nil {
		return err
	}
	_, _, err = planServerHistory(root, cfg, app.Storage, !preview, preview)
	return err
}
