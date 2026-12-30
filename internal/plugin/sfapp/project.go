package sfapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"schema-first-demo/internal/backend"

	"github.com/gofrs/flock"
)

const (
	projectState  = ".sf/app.json"
	transaction   = ".sf/app.pending"
	projectLock   = ".sf/app.lock"
	historyPrefix = sqlRoot + "/migrations/"
)

// Files contains the last generator output, never a digest of the user's
// edits. This is the common ancestor for the next three-way comparison.
type projectStateFile struct {
	Version int               `json:"version"`
	Target  string            `json:"target"`
	Files   map[string]string `json:"files"`
}

type project struct {
	*os.Root
	old        projectStateFile
	state      []byte
	keepBackup bool
}

// Include the algorithm in the serialized content identifier. Bare entropy
// next to API-related filenames is otherwise ambiguous to secret scanners.
const digestPrefix = "sha256:"

func digest(b []byte) string { return digestPrefix + fmt.Sprintf("%x", sha256.Sum256(b)) }

// Earlier v1 manifests stored only the hex portion. Normalize once for both
// publication and recovery of the previous API's field numbers.
func (s *projectStateFile) decode(raw []byte) error {
	if err := json.Unmarshal(raw, s); err != nil || s.Version != 1 || len(s.Files) == 0 {
		return fmt.Errorf("invalid %s", projectState)
	}
	for name, stored := range s.Files {
		hash := strings.TrimPrefix(stored, digestPrefix)
		if b, err := hex.DecodeString(hash); err != nil || len(b) != sha256.Size {
			return fmt.Errorf("invalid file entry in %s: %q", projectState, name)
		}
		s.Files[name] = digestPrefix + hash
	}
	return nil
}

// Never traverse a symlink to reach an input, a write, or a deletion. Even
// symlinks within the project could alias a user's unrelated file.
func checkPath(root *os.Root, name string) error {
	for part := name; part != "."; part = path.Dir(part) {
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to follow symlink %s", part)
		}
	}
	return nil
}

func readProjectFile(root *os.Root, name string) ([]byte, error) {
	if err := checkPath(root, name); err != nil {
		return nil, err
	}
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular file at %s", name)
	}
	return root.ReadFile(name)
}

// PublishModule publishes an independently built Go module from a private
// workspace. Reuse the same ownership checks and rollback as project mode.
func PublishModule(stage, destination, target string) error {
	parent, name := filepath.Split(filepath.Clean(destination))
	if !validName(name) {
		return fmt.Errorf("invalid output directory %q", destination)
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	cfg := Config{Target: target, Project: name, moduleOnly: true}
	return withProjectAt(parent, cfg, func(p *project) error { return p.publish(stage, cfg) })
}

func withProject(cfg Config, build func(*project) error) error {
	return withProjectAt(".", cfg, build)
}

func withProjectAt(parent string, cfg Config, build func(*project) error) error {
	wd, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer func() { _ = wd.Close() }()
	if !validName(cfg.Project) || strings.Contains("/"+cfg.Project+"/", "/.git/") {
		return fmt.Errorf("invalid project path %q", cfg.Project)
	}
	if err := checkPath(wd, cfg.Project+"/.sf"); err != nil {
		return err
	}
	if err := wd.MkdirAll(cfg.Project+"/.sf", 0755); err != nil {
		return err
	}
	root, err := wd.OpenRoot(cfg.Project)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	p := &project{Root: root}
	// A sibling Buf plugin can fail and cancel this process mid-build.
	// Let the kernel release the lock even in that case.
	if err := checkPath(root, projectLock); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(parent, cfg.Project, projectLock))
	held, err := lock.TryLock()
	if err != nil {
		return err
	}
	if !held {
		return fmt.Errorf("another generator is updating %s", cfg.Project)
	}
	defer func() { _ = lock.Unlock() }()
	if _, err := root.Lstat(transaction); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("check interrupted publication in %s/%s before regenerating", cfg.Project, transaction)
	}
	if err := p.load(cfg); err != nil {
		return err
	}
	return build(p)
}

func ownedPath(name string) bool {
	if !validName(name) {
		return false
	}
	head, _, sub := strings.Cut(name, "/")
	switch head {
	case "api", "cmd", "configs", "internal", "proto", "web", "gen":
		return sub && !strings.Contains(name, "/.git/")
	case "go.mod", "go.sum", "openapi.yaml", "topology.c4", "topology.json", "topology.mmd":
		return !sub
	default:
		return false
	}
}

func (p *project) load(cfg Config) error {
	if err := checkPath(p.Root, historyPrefix+"atlas.sum"); err != nil {
		return err
	}
	raw, err := readProjectFile(p.Root, projectState)
	if err != nil {
		return err
	}
	if raw == nil {
		// Portable exports have no model sidecar. Its presence identifies a
		// previously managed tree whose ownership file must be restored.
		if _, err := p.Lstat(sqlRoot + "/crud-model.json"); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("restore %s before updating the managed SQL project", projectState)
		}
		return nil
	}
	p.state = raw
	if err := p.old.decode(raw); err != nil {
		return fmt.Errorf("%w, restore the committed generation state", err)
	}
	// A regenerated source module may gain or retire its TypeScript client.
	moduleSwitch := cfg.moduleOnly && p.old.Target != "" && backend.Lookup(p.old.Target).GoModule()
	if p.old.Target != cfg.Target && !moduleSwitch {
		return fmt.Errorf("%s already contains target %s, choose a different project for %s", cfg.Project, p.old.Target, cfg.Target)
	}
	for name, hash := range p.old.Files {
		if !ownedPath(name) || cfg.moduleOnly && !moduleFile(name) {
			return fmt.Errorf("invalid file entry in %s: %q", projectState, name)
		}
		// The planner must see the exact model and immutable migration
		// history last published, even if the whole SQL tree went missing.
		if !cfg.moduleOnly && protectedSQL(name) {
			data, err := readProjectFile(p.Root, name)
			if err != nil {
				return err
			}
			if data == nil || digest(data) != hash {
				return fmt.Errorf("missing or modified migration input %s, restore it before regenerating", name)
			}
		}
	}
	return nil
}

func protectedSQL(name string) bool {
	return strings.HasPrefix(name, historyPrefix) || name == sqlRoot+"/crud-model.json" || name == sqlRoot+"/snapshot/schema.sql"
}

type fileChange struct {
	name          string
	before, after []byte // nil denotes absence
}

func (p *project) publish(stage string, cfg Config) error {
	next := projectStateFile{Version: 1, Target: cfg.Target, Files: map[string]string{}}
	var changes []fileChange
	err := walkProject(stage, cfg.moduleOnly, func(name string, fresh []byte) error {
		if !ownedPath(name) {
			return fmt.Errorf("unsupported project output %s", name)
		}
		current, err := readProjectFile(p.Root, name)
		if err != nil {
			return err
		}
		base, tracked := p.old.Files[name]
		sum := digest(fresh)
		next.Files[name] = sum
		if current != nil && bytes.Equal(current, fresh) {
			return nil
		}
		if strings.HasPrefix(name, historyPrefix) && name != historyPrefix+"atlas.sum" && (tracked || current != nil) {
			return fmt.Errorf("cannot replace migration %s", name)
		}
		if current != nil && digest(current) != base {
			if !cfg.moduleOnly && tracked && base == sum && !protectedSQL(name) {
				return nil // only the user changed it
			}
			legacy, known := cfg.legacyFiles[name]
			if tracked || !known || !bytes.Equal(current, legacy) {
				return fmt.Errorf("local changes or untracked file at %s, reconcile with the generated version before retrying", name)
			}
		}
		changes = append(changes, fileChange{name, current, fresh})
		return nil
	})
	if err != nil {
		return err
	}
	for name, base := range p.old.Files {
		if _, ok := next.Files[name]; ok {
			continue
		}
		if !cfg.moduleOnly && protectedSQL(name) {
			return fmt.Errorf("cannot discard database history at %s", name)
		}
		current, err := readProjectFile(p.Root, name)
		if err != nil {
			return err
		}
		if current == nil {
			continue
		}
		if digest(current) != base {
			return fmt.Errorf("refusing to delete locally edited %s, move those changes out of the obsolete file", name)
		}
		changes = append(changes, fileChange{name, current, nil})
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	// Sort for reproducible publication. Commit ownership last.
	slices.SortFunc(changes, func(a, b fileChange) int { return strings.Compare(a.name, b.name) })
	if !bytes.Equal(raw, p.state) {
		changes = append(changes, fileChange{projectState, p.state, raw})
	}
	return p.commit(changes)
}

// Prepare all writes on the destination filesystem before the first rename.
// Keep originals until the entire change set and its manifest are installed.
func (p *project) commit(changes []fileChange) error {
	if len(changes) == 0 {
		return nil
	}
	if err := p.Mkdir(transaction, 0700); err != nil {
		return err
	}
	defer func() {
		if !p.keepBackup {
			_ = p.RemoveAll(transaction)
		}
	}()

	for _, c := range changes {
		if c.before != nil {
			if err := p.MkdirAll(path.Dir(transaction+"/old/"+c.name), 0700); err != nil {
				return err
			}
		}
		if c.after == nil {
			continue
		}
		if err := p.MkdirAll(path.Dir(c.name), 0755); err != nil {
			return err
		}
		if err := p.MkdirAll(path.Dir(transaction+"/new/"+c.name), 0700); err != nil {
			return err
		}
		if err := p.WriteFile(transaction+"/new/"+c.name, c.after, 0644); err != nil {
			return err
		}
	}
	rollback := func(n int, cause error) error {
		for i := n - 1; i >= 0; i-- {
			c := changes[i]
			var err error
			if c.before != nil {
				err = p.Rename(transaction+"/old/"+c.name, c.name)
			} else {
				err = p.Remove(c.name)
			}
			if err != nil {
				p.keepBackup = true
				cause = errors.Join(cause, fmt.Errorf("restore %s from %s: %w", c.name, transaction, err))
			}
		}
		return cause
	}
	for i, c := range changes {
		data, err := readProjectFile(p.Root, c.name)
		if err != nil {
			return rollback(i, err)
		}
		if (data == nil) != (c.before == nil) || !bytes.Equal(data, c.before) {
			return rollback(i, fmt.Errorf("%s changed during generation, retry", c.name))
		}
		if c.before != nil {
			if err := p.Rename(c.name, transaction+"/old/"+c.name); err != nil {
				return rollback(i, err)
			}
		}
		if c.after != nil {
			if err := p.Rename(transaction+"/new/"+c.name, c.name); err != nil {
				if c.before != nil {
					i++
				}
				return rollback(i, err)
			}
		}
	}
	for _, c := range changes {
		if c.after == nil {
			for dir := path.Dir(c.name); dir != "."; dir = path.Dir(dir) {
				if err := p.Remove(dir); err != nil {
					break
				}
			}
		}
	}
	return nil
}
