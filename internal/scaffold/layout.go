package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Layout describes the whole repository. Each component chooses its own language.
type Layout struct {
	Name string
	Data any
}

// Component is the render context for both runnable apps and reusable modules.
type Component struct {
	Kind                                   Kind
	Name, Path, Pattern, Purpose, Language string
	Data                                   any
}

type File struct {
	Path string
	Body []byte
	Mode fs.FileMode
}

func fileMode(info fs.FileInfo) fs.FileMode {
	if info.Mode()&0111 != 0 {
		return 0755
	}
	return 0644
}

func skipTemplateDir(name string) bool {
	return name == ".git" || name == "node_modules" || name == ".build"
}

func outputPath(name, id string) (string, error) {
	out := strings.TrimSuffix(name, ".tmpl")
	if strings.Contains(out, "__name__") {
		if !ValidName(id) {
			return "", fmt.Errorf("invalid filename component %q", id)
		}
		out = strings.ReplaceAll(out, "__name__", id)
	}
	return out, nil
}

type outputPaths map[string]bool

func (seen outputPaths) add(out string) error {
	if !ValidPath(out) || seen[out] {
		return fmt.Errorf("invalid or duplicate template output %q", out)
	}
	seen[out] = true
	return nil
}

// Expand plans the new files without writing. Returning true from skip leaves
// an existing file alone even if its original input is no longer available.
func Expand(source fs.FS, data any, skip func(string) (bool, error)) ([]File, error) {
	layout, isLayout := data.(Layout)
	var files []File
	seen := make(outputPaths)
	err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if skipTemplateDir(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("expected regular template file %s", name)
		}
		out := name
		deferred := isLayout && Deferred(name)
		render := !deferred && strings.HasSuffix(name, ".tmpl")
		if render {
			id := layout.Name
			if component, ok := data.(Component); ok {
				id = component.Name
			}
			out, err = outputPath(name, id)
			if err != nil {
				return err
			}
		}
		if err := seen.add(out); err != nil {
			return err
		}
		if skip != nil {
			ignore, err := skip(out)
			if err != nil || ignore {
				return err
			}
		}
		body, err := fs.ReadFile(source, name)
		if err != nil {
			return err
		}
		if render {
			body, err = Render(name, body, data)
			if err != nil {
				return err
			}
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files = append(files, File{Path: out, Body: body, Mode: fileMode(info)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("empty template directory")
	}
	return files, nil
}

// Check compares only the files owned by this template. Other files in the
// same directory can belong to different instances or to the application.
func Check(root *os.Root, files []File) error {
	var differences []error
	for _, file := range files {
		path := filepath.FromSlash(file.Path)
		info, err := root.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			differences = append(differences, fmt.Errorf("missing %s", file.Path))
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected file at %s", file.Path)
		}
		raw, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(raw, file.Body) {
			differences = append(differences, fmt.Errorf("differs %s", file.Path))
		}
	}
	return errors.Join(differences...)
}

// CreateDirectory reserves a new destination only after every file has been
// planned. In particular, extracting a template cannot update one in place.
func CreateDirectory(root *os.Root, dest string, files []File) error {
	if err := root.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	if err := root.Mkdir(dest, 0755); err != nil {
		return err
	}
	output, err := root.OpenRoot(dest)
	if err != nil {
		return err
	}
	err = Create(output, files)
	_ = output.Close()
	if err != nil {
		_ = root.Remove(dest)
	}
	return err
}

// Create never replaces files. All paths are relative to the chosen output
// root so a nested symlink cannot redirect an update to another module.
func Create(root *os.Root, files []File) (err error) {
	created := make([]string, 0, len(files))
	defer func() {
		if err != nil {
			for _, name := range created {
				_ = root.Remove(name)
			}
		}
	}()
	for _, file := range files {
		name := filepath.FromSlash(file.Path)
		if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, file.Mode)
		if err != nil {
			return err
		}
		created = append(created, name)
		_, writeErr := f.Write(file.Body)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return err
		}
	}
	return nil
}

// Init renders one repository layout and preserves its templates for later use.
func Init(target string, layout fs.FS, data Layout) error {
	plan, err := Expand(layout, data, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(target)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return Create(root, plan)
}
