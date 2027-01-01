package scaffold

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Extract creates a starter from explicitly selected text files. There is no
// directory walk or inference about the language, dependencies or other files.
func Extract(source *os.Root, paths []string, name string, pascal bool, examples ...string) ([]File, error) {
	if !ValidName(name) || strings.ContainsAny(name, "{}") {
		return nil, fmt.Errorf("expected the original name, use --name")
	}
	// Escape existing template syntax (including Go literals and JSX). A
	// literal opening brace next to a substitution also needs escaping.
	pairs := []string{"{{", `{{"{{"}}`, "{" + name, `{{"{"}}{{.Name}}`, name, "{{.Name}}"}
	tokens := []string{name}
	if title := PascalName(name); pascal && title != name {
		if title == "" {
			return nil, fmt.Errorf("empty PascalCase name for %q", name)
		}
		pairs = append(pairs, "{"+title, `{{"{"}}{{pascal .Name}}`, title, "{{pascal .Name}}")
		tokens = append(tokens, title)
	}
	replace := strings.NewReplacer(pairs...)
	matched := false
	seen := make(outputPaths)
	files := make([]File, 0, len(paths))
	for _, rel := range paths {
		if !ValidPath(rel) || strings.Contains(rel, "__name__") {
			return nil, fmt.Errorf("invalid source path %q", rel)
		}
		for dir := range strings.SplitSeq(path.Dir(rel), "/") {
			if skipTemplateDir(dir) {
				return nil, fmt.Errorf("template expansion skips directory %q in %s", dir, rel)
			}
		}
		out := strings.ReplaceAll(rel, name, "__name__") + ".tmpl"
		if err := seen.add(out); err != nil {
			return nil, err
		}
		src := filepath.FromSlash(rel)
		info, err := source.Lstat(src)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected a regular file at %s", rel)
		}
		raw, err := source.ReadFile(src)
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			return nil, fmt.Errorf("expected UTF-8 text at %s", rel)
		}
		matched = matched || strings.Contains(rel, name)
		for _, token := range tokens {
			matched = matched || bytes.Contains(raw, []byte(token))
		}
		body := []byte(replace.Replace(string(raw)))
		files = append(files, File{Path: out, Body: body, Mode: fileMode(info)})
	}
	if !matched {
		return nil, fmt.Errorf("name %q not found in selected paths or text", name)
	}
	for _, id := range append([]string{name}, examples...) {
		if err := checkExample(source, files, id); err != nil {
			return nil, fmt.Errorf("cannot reproduce %q: %w", id, err)
		}
	}
	return files, nil
}

func checkExample(source *os.Root, files []File, id string) error {
	if !ValidName(id) {
		return fmt.Errorf("invalid example name")
	}
	var expected []File
	seen := make(outputPaths)
	for _, file := range files {
		out, err := outputPath(file.Path, id)
		if err != nil {
			return err
		}
		if err := seen.add(out); err != nil {
			return err
		}
		body, err := Render(file.Path, file.Body, Component{Name: id})
		if err != nil {
			return err
		}
		expected = append(expected, File{Path: out, Body: body})
	}
	return Check(source, expected)
}
