package scaffold

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Kind scopes template names. Individual roles and languages are directories.
type Kind string

const (
	App    Kind = "app"
	Module Kind = "module"
)

func Kinds() []Kind { return []Kind{App, Module} }

func (k Kind) Dir() string { return string(k) + "s" }

// TemplateDirs are copied intact when distributing a project layout.
func TemplateDirs() []string {
	dirs := []string{"languages"}
	for _, kind := range Kinds() {
		dirs = append(dirs, kind.Dir())
	}
	return dirs
}

func Deferred(rel string) bool {
	rest, ok := strings.CutPrefix(rel, "templates/")
	if !ok {
		return false
	}
	dir, _, _ := strings.Cut(rest, "/")
	return slices.Contains(TemplateDirs(), dir)
}

func ValidPath(p string) bool {
	return ValidatePath(p) == nil && !strings.Contains("/"+strings.ToLower(p)+"/", "/.git/")
}

func ValidName(s string) bool {
	return ValidPath(s) && !strings.Contains(s, "/")
}

type Pattern struct {
	Name, Language, Source string
	Files                  fs.FS
	Local                  bool
}

// Catalog returns one kind in resolution order. A local generic template
// shadows all built-in variants of that name, but not other template kinds.
func Catalog(project, builtin fs.FS, kind Kind) ([]Pattern, error) {
	if !slices.Contains(Kinds(), kind) {
		return nil, fmt.Errorf("unknown template kind %q, choose app or module", kind)
	}
	var patterns []Pattern
	seen := make(map[[2]string]bool)
	for _, tree := range []struct {
		files  fs.FS
		prefix string
		local  bool
	}{{project, "templates", true}, {builtin, ".", false}} {
		if tree.files == nil {
			continue
		}
		languages, err := dirs(tree.files, path.Join(tree.prefix, "languages"))
		if err != nil {
			return nil, err
		}
		for _, lang := range append(languages, "") {
			base := tree.prefix
			if lang != "" {
				base = path.Join(base, "languages", lang)
			}
			base = path.Join(base, kind.Dir())
			names, err := dirs(tree.files, base)
			if err != nil {
				return nil, err
			}
			for _, name := range names {
				key := [2]string{lang, name}
				if seen[key] || seen[[2]string{"", name}] {
					continue
				}
				seen[key] = true
				dir := path.Join(base, name)
				files, err := fs.Sub(tree.files, dir)
				if err != nil {
					return nil, err
				}
				patterns = append(patterns, Pattern{Name: name, Language: lang, Source: dir, Files: files, Local: tree.local})
			}
		}
	}
	return patterns, nil
}

func dirs(tree fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(tree, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !ValidName(e.Name()) {
			continue
		}
		if e.Type()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("template directory cannot be a symlink: %s/%s", dir, e.Name())
		}
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// ForLanguage selects the first matching variant of each name in catalog
// order. An empty language selects only generic templates.
func ForLanguage(patterns []Pattern, language string) []Pattern {
	seen := make(map[string]bool)
	var selected []Pattern
	for _, p := range patterns {
		if seen[p.Name] || (p.Language != "" && p.Language != language) {
			continue
		}
		seen[p.Name] = true
		selected = append(selected, p)
	}
	return selected
}

// Resolve uses the same selection as the language-filtered template list.
func Resolve(project, builtin fs.FS, kind Kind, name, language string) (Pattern, error) {
	patterns, err := Catalog(project, builtin, kind)
	if err != nil {
		return Pattern{}, err
	}
	for _, p := range ForLanguage(patterns, language) {
		if p.Name == name {
			return p, nil
		}
	}
	var available []string
	for _, p := range patterns {
		if p.Name == name {
			available = append(available, p.Language)
		}
	}
	if len(available) > 0 {
		slices.Sort(available)
		return Pattern{}, fmt.Errorf("no matching %s template %q, choose --lang from %s", kind, name, strings.Join(available, ", "))
	}
	return Pattern{}, fmt.Errorf("unknown %s template %q, see sf template list --kind %s", kind, name, kind)
}
