package plugin

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/lint"
	"schema-first-demo/internal/semantics"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Application describes the selected contracts and the subset that requires
// versioned SQL migrations. Target plugins own both decisions.
type Application struct {
	Arch      *archir.Architecture
	Resources []*codegen.ResourceSpec
	Storage   []*codegen.ResourceSpec
}

func descriptors(gen *protogen.Plugin) []protoreflect.FileDescriptor {
	files := make([]protoreflect.FileDescriptor, 0, len(gen.Files))
	for _, file := range gen.Files {
		files = append(files, file.Desc)
	}
	return files
}

// ValidateSchemas applies the common option checks to plugins which only
// project one kind of annotation and do not build the full application graph.
func ValidateSchemas(gen *protogen.Plugin) error {
	if _, err := generationInputs(gen); err != nil {
		return err
	}
	return sfopts.ValidateSchemas(descriptors(gen))
}

func Architecture(gen *protogen.Plugin, fallback v2.TargetLanguage) (*archir.Architecture, error) {
	arch, err := archir.BuildFromFilesForInputs(descriptors(gen), fallback, func(path string) bool { return gen.FilesByPath[path].Generate })
	if err != nil {
		return nil, err
	}
	return arch, ValidateProjection(gen, arch, fallback)
}

// ValidateProjection also protects direct protoc and Buf invocations. Resolve
// the roots from the original wire request, independently of protogen.File.Generate.
func ValidateProjection(gen *protogen.Plugin, arch *archir.Architecture, fallback v2.TargetLanguage) error {
	if err := ValidateArchitecture(arch); err != nil {
		return err
	}
	roots, err := generationInputs(gen)
	if err != nil {
		return err
	}
	fds := &descriptorpb.FileDescriptorSet{File: gen.Request.GetProtoFile()}
	_, err = semantics.Check(fds, fallback, func(path string) bool { return roots[path] }, arch)
	return err
}

// Check the original protoc request for all built-in plugins. A boolean
// protogen.File.Generate bit alone cannot represent duplicate inputs.
func generationInputs(gen *protogen.Plugin) (map[string]bool, error) {
	roots := map[string]bool{}
	for _, path := range gen.Request.GetFileToGenerate() {
		if path == "" || roots[path] || gen.FilesByPath[path] == nil {
			return nil, fmt.Errorf("invalid FileToGenerate entry %q", path)
		}
		roots[path] = true
	}
	for _, file := range gen.Files {
		if file.Generate != roots[file.Desc.Path()] {
			return nil, fmt.Errorf("FileToGenerate mismatch for %q", file.Desc.Path())
		}
	}
	return roots, nil
}

// ValidateArchitecture returns diagnostics in a stable order for protoc.
func ValidateArchitecture(view *archir.Architecture) error {
	if issues := lint.CheckArchitecture(view, nil); len(issues) > 0 {
		var lines []string
		for _, issue := range issues {
			lines = append(lines, issue.String())
		}
		slices.Sort(lines)
		return errors.New(strings.Join(lines, "\n"))
	}
	return nil
}
