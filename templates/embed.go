// Package templates embeds the default kratos-layout v3 project template
// and the overridable codegen templates (templates/codegen/*.tmpl).
package templates

import (
	"embed"
	"io/fs"
	"strings"
)

//go:embed all:kratos-layout all:codegen all:typescript all:resource all:todo
var FS embed.FS

// Walk visits template roots in overlay order. Keeping the sample in its
// own tree lets new layout files reach every app without a CLI allowlist.
func Walk(roots []string, visit func(rel string, raw []byte) error) error {
	for _, root := range roots {
		err := fs.WalkDir(FS, root, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			raw, err := FS.ReadFile(name)
			if err != nil {
				return err
			}
			return visit(strings.TrimPrefix(name, root+"/"), raw)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
