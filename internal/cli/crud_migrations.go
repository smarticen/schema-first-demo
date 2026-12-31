package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
)

// Only generate can append model changes. Lint, validation, and ordinary
// regeneration keep using read-only replay. Missing or invalid checksums are
// never repaired, and existing migration files are never opened for writing.
func inspectResourceHistory(root string, cfg *ProjectConfig, resources []*resourceSpec, publish bool) ([]byte, []byte, error) {
	dir := cfg.migrationDir(root)
	if serverDB(cfg.DB) && len(resources) > 0 {
		return planServerHistory(root, cfg, resources, publish, false)
	}
	ddl, meta, original := inspectHistory(dir, cfg, resources...)
	if original == nil || cfg.DB != "sqlite" || len(resources) == 0 || !hasCRUDModels(root) {
		return ddl, meta, original
	}
	changed, err := codegen.TemplateChanged(modelTemplateDir(root, cfg), "sql/resource_migration.sql.tmpl")
	if err != nil {
		return nil, nil, err
	}
	if changed {
		return ddl, meta, original
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = project.Close() }()
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return nil, nil, err
	}
	history, err := project.OpenRoot(rel)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = history.Close() }()
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	var scripts [][]byte
	var sum []byte
	for _, file := range files {
		name := file.Name()
		if !file.Type().IsRegular() || (name != "atlas.sum" && !strings.HasSuffix(name, ".sql")) {
			return nil, nil, original
		}
		data, err := history.ReadFile(name)
		if err != nil {
			return nil, nil, err
		}
		if name == "atlas.sum" {
			sum = data
			continue
		}
		if !strings.HasPrefix(name, fmt.Sprintf("%03d_", len(scripts)+1)) {
			return nil, nil, original
		}
		scripts = append(scripts, data)
	}
	// Ask Atlas to validate and hash a private copy. Replay the entire
	// candidate before publishing the new SQL and replacing its checksum.
	stage, err := os.MkdirTemp(root, ".sf-add-resources-*")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err = os.CopyFS(stage, history.FS()); err != nil {
		return nil, nil, err
	}
	if err = checkHistory(stage); err != nil {
		return nil, nil, err
	}
	body, err := sqliteModelDelta(resources, scripts)
	if err != nil {
		return nil, nil, err
	}
	if len(body) == 0 {
		return nil, nil, original
	}
	name := fmt.Sprintf("%03d_add_resources.sql", len(scripts)+1)
	if err = os.WriteFile(filepath.Join(stage, name), body, 0644); err != nil {
		return nil, nil, err
	}
	if _, err = atlas(stage, "migrate", "hash", "--dir", migrationURL(stage)); err != nil {
		return nil, nil, err
	}
	ddl, meta, err = inspectHistory(stage, cfg, resources...)
	if err != nil {
		return nil, nil, err
	}
	if !publish {
		fmt.Printf("[%s] Replayed pending migration %s in isolation. Run sf generate to append it.\n", cfg.Name, name)
		return ddl, meta, nil
	}
	if err = checkHistory(dir); err != nil {
		return nil, nil, err
	}
	if current, err := history.ReadFile("atlas.sum"); err != nil || !bytes.Equal(sum, current) {
		return nil, nil, fmt.Errorf("migration history changed during generation, retry after reviewing it")
	}
	tmp := filepath.Base(stage)
	if err = project.Link(filepath.Join(tmp, name), filepath.Join(rel, name)); err != nil {
		return nil, nil, err
	}
	if err = project.Rename(filepath.Join(tmp, "atlas.sum"), filepath.Join(rel, "atlas.sum")); err != nil {
		return nil, nil, errors.Join(err, history.Remove(name))
	}
	fmt.Printf("[%s] Appended %s. Review before applying.\n", cfg.Name, name)
	return ddl, meta, nil
}
