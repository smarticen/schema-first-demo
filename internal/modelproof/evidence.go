package modelproof

import (
	"bytes"
	_ "embed"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"schema-first-demo/formal"
)

//go:embed replay.sh
var replay []byte

//go:embed evidence.md
var guide []byte

func writeProject(root string, project fs.FS, files map[string][]byte) error {
	if err := os.CopyFS(root, project); err != nil {
		return err
	}
	for file, contents := range files {
		if err := os.WriteFile(filepath.Join(root, file), contents, 0600); err != nil {
			return err
		}
	}
	return nil
}

func replayFor(marker string) []byte {
	return bytes.ReplaceAll(replay, []byte("@SF_AUDIT@"), []byte(marker))
}

// MatchEvidence compares a saved run against a freshly derived project,
// including the unprojected observations. No path, program or toolchain
// from the saved run is used to build or execute the proof.
func (p *Proof) MatchEvidence(dir string) error {
	files, marker, err := p.auditFiles()
	if err != nil {
		return err
	}
	project, err := fs.Sub(formal.FS, "lean")
	if err != nil {
		return err
	}
	files["replay.sh"], files["README.md"] = replayFor(marker), guide
	if err := fs.WalkDir(project, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		files[path], err = fs.ReadFile(project, path)
		return err
	}); err != nil {
		return err
	}
	return matchFiles(dir, files)
}

func matchFiles(dir string, expected map[string][]byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	// Check the closed set of files before opening any of them. In
	// particular a narrower scope cannot ignore another backend's report.
	seen := make(map[string]bool)
	if err := fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != "." && path != "SfCore" {
				return fmt.Errorf("unexpected evidence directory %s", path)
			}
			return nil
		}
		want, ok := expected[path]
		if !ok || !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected evidence file or link %s", path)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() != int64(len(want)) {
			return fmt.Errorf("evidence differs from fresh check: %s", path)
		}
		seen[path] = true
		return nil
	}); err != nil {
		return err
	}
	for _, path := range slices.Sorted(maps.Keys(expected)) {
		if !seen[path] {
			return fmt.Errorf("missing evidence file %s", path)
		}
		raw, err := root.ReadFile(filepath.FromSlash(path))
		if err != nil {
			return err
		}
		if !bytes.Equal(expected[path], raw) {
			return fmt.Errorf("evidence differs from fresh check: %s", path)
		}
	}
	return nil
}

func exportEvidence(dir string, project fs.FS, files map[string][]byte, marker string) (err error) {
	if err = os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		return err
	}
	// Avoid overwriting existing evidence or mixing reports from different runs.
	if err = os.Mkdir(dir, 0700); err != nil {
		return fmt.Errorf("expected a new evidence directory: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	if err = writeProject(dir, project, files); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "README.md"), guide, 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "replay.sh"), replayFor(marker), 0700)
}
