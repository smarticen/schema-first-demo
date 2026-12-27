package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"

	"google.golang.org/protobuf/types/descriptorpb"
)

// Enumerate the original API module so a file omitted during staging or
// compilation is still required by the proof.
func proofAPIFiles(dir string) ([]string, error) {
	root := apiRoot(dir)
	tree := os.DirFS(root)
	var entries []string
	err := fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		mode := d.Type()
		if mode&fs.ModeSymlink != 0 {
			// Buf follows directory links. WalkDir would silently skip them.
			target, err := fs.Stat(tree, path)
			if err != nil {
				return err
			}
			if target.IsDir() {
				return fmt.Errorf("cannot enumerate API directory symlink %q, use a real directory or --descriptor-set", path)
			}
			mode = target.Mode()
		}
		if strings.HasSuffix(path, ".proto") {
			if !mode.IsRegular() {
				return fmt.Errorf("expected a regular API source at %q", path)
			}
			entries = append(entries, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("enumerate API module %s: %w", root, err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no .proto inputs in API module %s", root)
	}
	return entries, nil
}

// An excluded source can still have a namesake in the FDS if a dependency
// supplied that import. Check Buf's direct inputs and their physical paths.
func checkBufInputs(dir string, entries []string) error {
	module := protoPaths(dir).api
	cmd := exec.Command("buf", "ls-files", module, "--format", "json")
	cmd.Dir, cmd.Env = dir, buildToolEnv()
	raw, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return fmt.Errorf("buf ls-files %s: %w: %s", module, err, bytes.TrimSpace(exit.Stderr))
		}
		return fmt.Errorf("buf ls-files %s: %w", module, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	direct := make(map[string]bool, len(entries))
	for dec.More() {
		var file struct {
			Path   string `json:"path"`
			Name   string `json:"import_path"`
			Import bool   `json:"is_import"`
		}
		if err := dec.Decode(&file); err != nil {
			return fmt.Errorf("read buf ls-files: %w", err)
		}
		if file.Import || file.Path != module+"/"+file.Name || direct[file.Name] {
			return fmt.Errorf("unexpected Buf API input %q as %q", file.Path, file.Name)
		}
		direct[file.Name] = true
	}
	for _, name := range entries {
		if !direct[name] {
			return fmt.Errorf("missing direct Buf API input %q from %s, check module paths and excludes", name, module)
		}
	}
	if len(direct) != len(entries) {
		return fmt.Errorf("unexpected Buf API inputs %q for %s files %q", slices.Sorted(maps.Keys(direct)), module, entries)
	}
	return nil
}

func (o proveOptions) proofInputs(fds *descriptorpb.FileDescriptorSet) ([]string, error) {
	available := make(map[string]bool, len(fds.GetFile()))
	for _, f := range fds.GetFile() {
		name := f.GetName()
		if name == "" || available[name] {
			return nil, fmt.Errorf("empty or duplicate file name %q in descriptor set", name)
		}
		available[name] = true
	}
	entries := slices.Clone(o.files)
	if o.input == "" {
		var err error
		entries, err = proofAPIFiles(o.dir)
		if err != nil {
			return nil, err
		}
	} else if len(entries) == 0 {
		// No FileToGenerate in a standalone FDS means every descriptor,
		// including imports. Keep the nil predicate in projection for this case.
		return slices.Sorted(maps.Keys(available)), nil
	}
	slices.Sort(entries)
	for i, name := range entries {
		if !available[name] {
			if o.input == "" {
				return nil, fmt.Errorf("API input %q from %s missing from the descriptor set, check Buf module paths and excludes", name, apiRoot(o.dir))
			}
			return nil, fmt.Errorf("--file-to-generate %q is missing from the descriptor set", name)
		}
		if i > 0 && name == entries[i-1] {
			return nil, fmt.Errorf("duplicate --file-to-generate %q", name)
		}
	}
	if o.input == "" && !isSchemaOnlyDir(o.dir) {
		if err := checkBufInputs(o.dir, entries); err != nil {
			return nil, err
		}
	}
	return entries, nil
}
