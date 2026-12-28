package sfapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
)

// Older projects recorded the storage projection without wire numbers. Recover
// the original identity before comparing edits, including removed columns.
func restoreFieldNumbers(previous fs.FS, old *migration.Model, resources []*codegen.ResourceSpec) error {
	var missing []string
	for table, columns := range old.Tables {
		for _, c := range columns {
			if c.Number == 0 {
				missing = append(missing, table)
				break
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	current := migration.Project(old.Driver, resources)
	numbered := false
	for _, columns := range current.Tables {
		for _, c := range columns {
			numbered = numbered || c.Number != 0
		}
	}
	if !numbered {
		// Synthetic, unnumbered models retain their existing checks. Removing
		// the last real resource still requires recovering its retired tags.
		if len(resources) != 0 {
			return nil
		}
		if _, err := fs.Stat(previous, projectState); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
	}
	saved, err := savedResources(previous)
	if err != nil {
		return fmt.Errorf("restore previous resource field numbers: %w", err)
	}
	prior := migration.Project(old.Driver, saved)
	for table := range prior.Tables {
		if old.Tables[table] == nil {
			return fmt.Errorf("saved API table %s is absent from crud-model.json", table)
		}
	}
	tables := maps.Clone(old.Tables)
	keys := make(map[string]string)
	maps.Copy(keys, old.Resources)
	slices.Sort(missing)
	for _, table := range missing {
		source := prior
		handwritten := source.Tables[table] == nil
		if handwritten {
			// Handwritten service contracts were never copied to proto/api.
			// Only an exact match can establish their initial wire mapping.
			source = current
		}
		key := source.Resources[table]
		columns := maps.Clone(old.Tables[table])
		matches := len(columns) == len(source.Tables[table])
		for name, c := range columns {
			candidate := source.Tables[table][name]
			if c.Number == 0 {
				c.Number, c.Composite = candidate.Number, candidate.Composite
				if handwritten {
					// The new rule has not run against the old rows.
					candidate.Backfill = false
				}
				columns[name] = c
			}
			matches = matches && c.Number != 0 && c == candidate
		}
		if !matches || key == "" || (old.Resources[table] != "" && old.Resources[table] != key) {
			if handwritten {
				return fmt.Errorf("cannot recover field numbers for %s, regenerate once with the original model before editing it", table)
			}
			return fmt.Errorf("saved API for %s differs from crud-model.json, restore the reviewed project", table)
		}
		tables[table], keys[table] = columns, key
	}
	old.Tables, old.Resources = tables, keys
	return nil
}

// The manifest pins the exact expanded API saved by the previous generation.
// Untracked files in the application tree never contribute schema declarations.
func savedResources(previous fs.FS) ([]*codegen.ResourceSpec, error) {
	raw, err := fs.ReadFile(previous, projectState)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state projectStateFile
	if err := json.Unmarshal(raw, &state); err != nil || state.Version != 1 || len(state.Files) == 0 {
		return nil, fmt.Errorf("invalid %s", projectState)
	}
	sources := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(state.Files)) {
		rel, ok := strings.CutPrefix(name, "proto/api/")
		if !ok || !strings.HasSuffix(rel, ".proto") {
			continue
		}
		if !validName(rel) {
			return nil, fmt.Errorf("invalid saved API path %q", name)
		}
		body, err := fs.ReadFile(previous, name)
		if err != nil || digest(body) != state.Files[name] {
			return nil, fmt.Errorf("missing or modified saved API %s, restore the last generated version", name)
		}
		sources[rel] = string(body)
	}
	if len(sources) == 0 {
		return nil, nil
	}
	fds, err := compileProtos(sources, slices.Sorted(maps.Keys(sources)))
	if err != nil {
		return nil, err
	}
	lang := v2.TargetLanguage_TARGET_LANGUAGE_GO
	if state.Target == "typescript" {
		lang = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	}
	arch, err := archir.BuildForInputs(fds, lang, func(name string) bool {
		_, present := sources[name]
		return present
	})
	if err != nil {
		return nil, err
	}
	return codegen.StarterResources(arch, lang)
}
