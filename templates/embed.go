// Package templates embeds application layouts, code generators and the documentation site.
package templates

import (
	"embed"
	"fmt"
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

// ReadCodegen resolves a public override key inside a target directory.
// Target directories organize the embedded sources only. Existing projects
// continue to override biz.go.tmpl, node_handler.ts.tmpl, pages/... etc.
func ReadCodegen(name string) ([]byte, error) {
	paths, err := fs.Glob(FS, "codegen/*/"+name)
	if err != nil {
		return nil, err
	}
	if len(paths) != 1 {
		return nil, fmt.Errorf("expected one codegen template for %q, found %v", name, paths)
	}
	return FS.ReadFile(paths[0])
}
