package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
)

// Physical SQL types alone cannot distinguish int64 from uint64, or detect
// two fields whose column aliases have been exchanged. Persist the mapping
// next to the history, not in deployment data or a disposable build cache.
type crudSchema struct {
	Driver string                           `json:"driver"`
	Tables map[string]map[string]crudColumn `json:"tables"`
}
type crudColumn struct {
	Column    string `json:"column"`
	Kind      string `json:"kind"`
	Reference string `json:"reference,omitempty"`
	Required  bool   `json:"required,omitempty"`
	Unique    bool   `json:"unique,omitempty"`
}

func modelSchema(driver string, resources []*resourceSpec) crudSchema {
	s := crudSchema{driver, map[string]map[string]crudColumn{}}
	for _, r := range resources {
		fields := map[string]crudColumn{}
		for _, f := range r.Fields {
			c := crudColumn{Column: f.Column.ColumnName, Kind: f.Kind, Required: f.Required, Unique: f.Column.Unique}
			if ref := f.Reference; ref != nil {
				c.Reference = ref.Table
			}
			fields[f.Name] = c
		}
		s.Tables[r.Table] = fields
	}
	return s
}

func (s crudSchema) compatibleWith(old crudSchema) error {
	if old.Driver != s.Driver {
		return fmt.Errorf("migration history uses %s, requested %s", old.Driver, s.Driver)
	}
	for table, fields := range old.Tables {
		next, ok := s.Tables[table]
		if !ok {
			return fmt.Errorf("cannot drop table %s automatically", table)
		}
		for name, c := range fields {
			n, ok := next[name]
			if !ok || n.Kind != c.Kind || n.Column != c.Column || n.Reference != c.Reference {
				return fmt.Errorf("removal, remapping or type change of %s.%s needs a reviewed data migration", table, name)
			}
		}
		for name, n := range next {
			prior, exists := fields[name]
			needsValue := !exists && (n.Required || (n.Unique && n.Reference == ""))
			tightensReference := n.Reference != "" && n.Required && !prior.Required
			if needsValue || tightensReference {
				return fmt.Errorf("required or unique field %s.%s needs a backfill, add it as optional first", table, name)
			}
		}
	}
	return nil
}

// Only model-owned histories may be changed unattended. Also reject removal
// of extra columns/tables that are outside the descriptor projection.
var unsafeAtlasDDL = regexp.MustCompile(`(?i)\b(?:DROP\s+(?:SCHEMA|DATABASE|TABLE|COLUMN)|TRUNCATE|MODIFY\s+COLUMN|ALTER\s+COLUMN\s+\S+\s+TYPE|RENAME\s+(?:TABLE|COLUMN))\b`)

func planServerHistory(root string, cfg *ProjectConfig, resources []*resourceSpec, publish, preview bool) ([]byte, []byte, error) {
	desired, err := codegen.ServerSchema(cfg.DB, filepath.Join(root, cfg.Codegen.TemplateDir), resources)
	if err != nil {
		return nil, nil, err
	}
	dir := migrationDir(root)
	model := modelSchema(cfg.DB, resources)
	manifest := filepath.Join(filepath.Dir(dir), "crud-model.json")
	raw, err := os.ReadFile(manifest)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	var previous crudSchema
	if raw != nil {
		if err = json.Unmarshal(raw, &previous); err != nil || previous.Tables == nil {
			return nil, nil, fmt.Errorf("invalid %s, restore the reviewed model", manifest)
		}
		if err = model.compatibleWith(previous); err != nil {
			if !preview {
				return nil, nil, fmt.Errorf("%w. Inspect with sf migrate diff --dry-run, review the SQL and crud-model.json together", err)
			}
			fmt.Fprintln(os.Stderr, "Review required:", err)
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
	if _, err = atlas(stage, args...); err != nil {
		return nil, nil, err
	}
	file, body, err := pendingMigration(dir, work)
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
		if unsafeAtlasDDL.Match(body) {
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

func pendingMigration(dir, stage string) (string, []byte, error) {
	files, err := os.ReadDir(stage)
	if err != nil {
		return "", nil, err
	}
	var name string
	var body []byte
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(stage, f.Name()))
		if err != nil {
			return "", nil, err
		}
		old, err := os.ReadFile(filepath.Join(dir, f.Name()))
		switch {
		case os.IsNotExist(err) && name == "":
			name, body = f.Name(), data
		case err != nil || !bytes.Equal(old, data):
			return "", nil, fmt.Errorf("expected Atlas to append a single migration without rewriting %s", f.Name())
		}
	}
	return name, body, nil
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
		for _, name := range []string{"buf.yaml", "buf.lock", modelConfig, crudContracts, schemaAPIInputs} {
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
	}
	env := buildToolEnv()
	if err = prepareModelWorkspace(temp, cfg, env); err != nil {
		return err
	}
	fds, err := buildAPIDescriptors(temp, env)
	if err != nil {
		return err
	}
	arch, err := archir.BuildForInputs(fds, cfg.language(), apiInputs(temp))
	if err != nil {
		return err
	}
	resources, err := codegen.StarterResources(arch, cfg.language())
	if err != nil {
		return err
	}
	_, _, err = planServerHistory(root, cfg, resources, !preview, preview)
	return err
}
