package sfgo

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
)

// CodegenConfig is the application-owned input section of sf.yaml.
type CodegenConfig struct {
	BusinessDir string                   `yaml:"business_dir"`
	TemplateDir string                   `yaml:"template_dir"`
	Custom      []codegen.CustomTemplate `yaml:"custom"`
}

func ValidateBusinessDir(rel string) error {
	rel = filepath.ToSlash(rel)
	if !fs.ValidPath(rel) || !filepath.IsLocal(rel) || rel == "." || strings.Split(rel, "/")[0] == "out" || strings.ContainsAny(rel, "\\\r\n") {
		return fmt.Errorf("codegen.business_dir must be a source directory outside out/, got %q", rel)
	}
	return nil
}

// BoundLayout reports files supplied by the application's provider bindings.
func BoundLayout(name string) bool {
	switch name {
	case "cmd/server/wire.go", "internal/server/hooks.go", "internal/server/grpc.go", "internal/server/http.go":
		return true
	}
	return false
}
