package plugin

import (
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Files returns only generation targets, in a stable order after protogen has
// finished resolving descriptors in dependency order.
func Files(gen *protogen.Plugin) []*protogen.File {
	var files []*protogen.File
	for _, f := range gen.Files {
		if f.Generate {
			files = append(files, f)
		}
	}
	slices.SortFunc(files, func(a, b *protogen.File) int {
		return strings.Compare(a.Desc.Path(), b.Desc.Path())
	})
	return files
}

// Go symbols share a namespace across all files with the same import path.
// Imported declarations can conflict with a helper even when their files
// are not themselves targets of this invocation.
type GoNames struct {
	symbols map[protogen.GoIdent]protoreflect.FullName
	files   map[string]string
}

func NewGoNames(gen *protogen.Plugin) *GoNames {
	names := &GoNames{symbols: make(map[protogen.GoIdent]protoreflect.FullName), files: make(map[string]string)}
	targets := make(map[protogen.GoImportPath]bool)
	for _, f := range gen.Files {
		if f.Generate {
			targets[f.GoImportPath] = true
		}
	}
	var reserve func([]*protogen.Message, []*protogen.Enum)
	reserve = func(messages []*protogen.Message, enums []*protogen.Enum) {
		for _, m := range messages {
			if !m.Desc.IsMapEntry() {
				names.symbols[m.GoIdent] = m.Desc.FullName()
				reserve(m.Messages, m.Enums)
			}
		}
		for _, e := range enums {
			names.symbols[e.GoIdent] = e.Desc.FullName()
			for _, v := range e.Values {
				names.symbols[v.GoIdent] = v.Desc.FullName()
			}
		}
	}
	for _, f := range gen.Files {
		if targets[f.GoImportPath] {
			reserve(f.Messages, f.Enums)
		}
	}
	return names
}

func (n *GoNames) File(f *protogen.File, suffix string) (string, error) {
	name := f.GeneratedFilenamePrefix + suffix
	if prior, ok := n.files[name]; ok {
		return "", fmt.Errorf("duplicate generated file %q from %s and %s", name, prior, f.Desc.Path())
	}
	n.files[name] = f.Desc.Path()
	return name, nil
}

func (n *GoNames) Declare(f *protogen.File, owner protoreflect.FullName, symbols ...string) error {
	for _, name := range symbols {
		id := f.GoImportPath.Ident(name)
		if prior, ok := n.symbols[id]; ok {
			return fmt.Errorf("generated Go identifier %s.%s conflicts between %s and %s", id.GoImportPath, name, prior, owner)
		}
		n.symbols[id] = owner
	}
	return nil
}
