// Package templates embeds application layouts, code generators and the documentation site.
package templates

import (
	"embed"
	"io/fs"
	"strings"
)

//go:embed all:kratos-layout all:codegen all:typescript all:resource all:docs
var FS embed.FS

// Walk visits files relative to a single template root.
func Walk(root string, visit func(rel string, raw []byte) error) error {
	return fs.WalkDir(FS, root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := FS.ReadFile(name)
		if err != nil {
			return err
		}
		return visit(strings.TrimPrefix(name, root+"/"), raw)
	})
}

// ReadCodegen reads a path relative to the exported codegen tree.
func ReadCodegen(name string) ([]byte, error) {
	return FS.ReadFile("codegen/" + name)
}
