package codegen

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Only starter layers that still match the last render can be refreshed.
// Resolve every collision before updating any of these editable files.
const layerManifest = ".sf/crud-layers.json"

type crudLayers struct {
	root    string
	hashes  map[string]string
	pending []layerChange
}

type layerChange struct {
	name  string
	body  []byte
	prior []byte
}

func loadCRUDLayers(root string) (*crudLayers, error) {
	l := &crudLayers{root: root, hashes: map[string]string{}}
	raw, err := os.ReadFile(filepath.Join(root, layerManifest))
	if os.IsNotExist(err) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &l.hashes) != nil || l.hashes == nil {
		return nil, fmt.Errorf("invalid %s", layerManifest)
	}
	return l, nil
}

func layerDigest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))))
}

func (l *crudLayers) plan(name string, body []byte) error {
	current, err := os.ReadFile(filepath.Join(l.root, name))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next := layerDigest(body)
	if err == nil {
		prior, actual := l.hashes[name], layerDigest(current)
		switch {
		case actual == next:
			l.hashes[name] = next
			return nil
		case prior == "" || prior == next:
			// A pre-existing implementation, or an edit with no model change.
			return nil
		case prior != actual:
			return fmt.Errorf("local changes in %s conflict with the new CRUD model. Save your changes separately, remove the file and regenerate before merging", name)
		}
	}
	l.hashes[name] = next
	l.pending = append(l.pending, layerChange{name, body, current})
	return nil
}

func (l *crudLayers) write() error {
	root, err := os.OpenRoot(l.root)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	stage, err := os.MkdirTemp(l.root, ".sf-layers-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	data, err := json.MarshalIndent(l.hashes, "", "  ")
	if err != nil {
		return err
	}
	if err = root.MkdirAll(".sf", 0755); err != nil {
		return err
	}
	for _, change := range l.pending {
		if err = root.MkdirAll(filepath.Dir(change.name), 0755); err != nil {
			return err
		}
		tmp := filepath.Join(filepath.Base(stage), "layer")
		if err = root.WriteFile(tmp, change.body, 0644); err != nil {
			return err
		}
		if change.prior == nil {
			if err = root.Link(tmp, change.name); err != nil {
				return err
			}
			if err = root.Remove(tmp); err != nil {
				return err
			}
			continue
		}
		now, err := root.ReadFile(change.name)
		if err != nil || !bytes.Equal(change.prior, now) {
			return fmt.Errorf("file changed during generation: %s", change.name)
		}
		if err = root.Rename(tmp, change.name); err != nil {
			return err
		}
	}
	tmp := filepath.Join(filepath.Base(stage), "manifest")
	if err = root.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return err
	}
	return root.Rename(tmp, layerManifest)
}
