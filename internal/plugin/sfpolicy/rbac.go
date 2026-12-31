package sfpolicy

import (
	"fmt"
	"path"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Emit a single independent package so policies in other services can import
// it without creating cycles between their Protobuf packages.
func generateRBAC(gen *protogen.Plugin, files []*protogen.File, overrideDir string) (protogen.GoImportPath, error) {
	roots := make([]protoreflect.FileDescriptor, len(files))
	for i, f := range files {
		roots[i] = f.Desc
	}
	set, err := archir.CollectRoles(roots)
	if err != nil || len(set.Roles) == 0 {
		return "", err
	}
	owner := gen.FilesByPath[set.File]
	pkg := owner.GoImportPath + "/rbac"
	dir := path.Join(path.Dir(owner.GeneratedFilenamePrefix), "rbac")
	for _, f := range gen.Files {
		if f.GoImportPath == pkg || (f.Generate && path.Dir(f.GeneratedFilenamePrefix) == dir) {
			return "", fmt.Errorf("%s: generated RBAC package %s conflicts with %s", set.File, pkg, f.Desc.Path())
		}
	}
	source, err := codegen.RenderTemplate(overrideDir, "go/rbac.go.tmpl", set)
	if err != nil {
		return "", err
	}
	out := gen.NewGeneratedFile(path.Join(dir, "roles_policy.pb.go"), pkg)
	_, err = out.Write(source)
	return pkg, err
}
