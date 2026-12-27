package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	schemaAPIInputs = ".sf/schema-inputs.json"
	crudContracts   = ".sf/crud-contracts.json"
)

// syncSchemaAPI tracks only the .proto files copied from the source model. Reusing
// --out must not keep a removed service registered or erase local additions.
func syncSchemaAPI(src, out string) error {
	return syncProtoTree(src, out, protoPaths(out).api, schemaAPIInputs)
}

// Application imports resolve shared types without generating handlers for
// dependency services. The three built-in option schemas are managed by sf.
func syncModelInputs(model, out string) error {
	in := sourceProtoPaths(model)
	const imports = ".sf/schema-imports.json"
	deps := filepath.Join(model, in.deps)
	for _, file := range []string{"errors/errors.proto", "sf/v1/options.proto", "sf/arch/v2/arch.proto"} {
		if fileExists(filepath.Join(deps, file)) {
			return fmt.Errorf("duplicate built-in schema %s in model imports", file)
		}
	}
	if hasCRUDModels(model) || fileExists(filepath.Join(out, ".sf/schema-models.json")) {
		if err := syncProtoTree(filepath.Join(model, crudModels), out, crudModels, ".sf/schema-models.json"); err != nil {
			return err
		}
	}
	src := filepath.Join(model, in.api)
	var skip func(string) bool
	if in == rawModule || in == protoModule {
		skip = func(name string) bool { return skipSourceDir(src, name, out) }
	}
	if err := syncProtoFiles(src, out, protoPaths(out).api, schemaAPIInputs, skip); err != nil {
		return err
	}
	if _, err := os.Stat(deps); os.IsNotExist(err) && !fileExists(filepath.Join(out, imports)) {
		return nil
	}
	return syncProtoTree(deps, out, protoPaths(out).deps, imports)
}

func syncProtoTree(src, out, rel, manifest string) error {
	return syncProtoFiles(src, out, rel, manifest, nil)
}

func inputOwners(root *os.Root, manifest string) (map[string]string, error) {
	files := map[string]string{}
	raw, err := root.ReadFile(manifest)
	if os.IsNotExist(err) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &files); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", manifest, err)
	}
	return files, nil
}

func syncProtoFiles(src, out, rel, manifest string, skip func(string) bool) error {
	root, err := os.OpenRoot(out)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	previous, err := inputOwners(root, manifest)
	if err != nil {
		return err
	}
	next := map[string]string{}
	// Inaccessible input must not look like a deliberate deletion.
	if info, statErr := os.Stat(src); statErr == nil {
		if !info.IsDir() {
			return fmt.Errorf("expected a Protobuf source directory at %s", src)
		}
		next, err = protoDigests(os.DirFS(src), skip)
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	} else if rel == protoPaths(out).api && (manifest != schemaAPIInputs || !hasCRUDModels(out)) {
		return fmt.Errorf("missing API source directory %s", src)
	}
	// An API path has one owner. Otherwise either source can delete it
	// on regeneration, even if the two files were byte-identical today.
	if manifest == crudContracts || manifest == schemaAPIInputs {
		other := crudContracts
		if manifest == crudContracts {
			other = schemaAPIInputs
		}
		owned, err := inputOwners(root, other)
		if err != nil {
			return err
		}
		for file := range next {
			if _, ok := owned[file]; ok {
				return fmt.Errorf("%s is declared by both proto/model and proto/api, keep one source", filepath.Join(rel, file))
			}
		}
	}
	if err := root.MkdirAll(rel, 0755); err != nil {
		return err
	}
	dest, err := root.OpenRoot(rel)
	if err != nil {
		return err
	}
	defer func() { _ = dest.Close() }()
	current, err := protoDigests(dest.FS(), nil)
	if err != nil {
		return err
	}
	var stale []string
	for path, sum := range current {
		old, owned := previous[path]
		want, keep := next[path]
		if sum == want || (!owned && !keep) {
			continue
		}
		if !owned || sum != old {
			if manifest == crudContracts {
				return fmt.Errorf("local edits in %s, reconcile with the source in %s", filepath.Join(out, rel, path), crudModels)
			}
			return fmt.Errorf("local edits in %s, reconcile them with %s before regenerating", filepath.Join(out, rel, path), src)
		}
		if !keep {
			stale = append(stale, path)
		}
	}
	// Only copy contracts. A README or helper in an input module must not
	// replace a file owned by the generated application.
	for path, sum := range next {
		if current[path] == sum {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, path))
		if err != nil {
			return err
		}
		local := filepath.FromSlash(path)
		if err = dest.MkdirAll(filepath.Dir(local), 0755); err != nil {
			return err
		}
		if err = dest.WriteFile(local, data, 0644); err != nil {
			return err
		}
	}
	for _, path := range stale {
		if err := dest.Remove(filepath.FromSlash(path)); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err = root.MkdirAll(".sf", 0755); err != nil {
		return err
	}
	return root.WriteFile(manifest, append(raw, '\n'), 0644)
}

func protoDigests(tree fs.FS, skip func(string) bool) (map[string]string, error) {
	files := make(map[string]string)
	err := fs.WalkDir(tree, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skip != nil && skip(path) {
				return fs.SkipDir
			}
			return nil
		}
		if skip != nil && !strings.HasSuffix(path, ".proto") {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("expected a regular file in the Protobuf source directory, found %s", path)
		}
		if !strings.HasSuffix(path, ".proto") {
			return nil
		}
		raw, err := fs.ReadFile(tree, path)
		if err == nil {
			files[path] = fmt.Sprintf("%x", sha256.Sum256(raw))
		}
		return err
	})
	return files, err
}
