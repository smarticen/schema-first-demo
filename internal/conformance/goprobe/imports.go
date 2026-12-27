package goprobe

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Imported files may contain unrelated services and private siblings. Compare
// just the referenced declarations but retain each original observed file for
// the wire certificate. Never merge imported services into the registrar.
func (o *observation) checkImports(s *semantics.Source, refs map[string]bool) error {
	if len(refs) == 0 {
		return nil
	}
	seen := map[string]*descriptorpb.FileDescriptorProto{}
	for _, fd := range o.descriptors {
		seen[fd.GetName()] = fd
	}
	var actual []*descriptorpb.FileDescriptorProto
	for _, path := range slices.Sorted(maps.Keys(o.Imports)) {
		fd := new(descriptorpb.FileDescriptorProto)
		if err := proto.Unmarshal(o.Imports[path], fd); err != nil {
			return fmt.Errorf("compiled Go import %s: %w", path, err)
		}
		if fd.GetName() != path || s.Files[path] {
			return fmt.Errorf("unexpected Go import %s as %s", path, fd.GetName())
		}
		if prior := seen[path]; prior == nil {
			o.descriptors = append(o.descriptors, fd)
		} else if !proto.Equal(prior, fd) {
			return fmt.Errorf("conflicting compiled Go import %s", path)
		}
		actual = append(actual, fd)
	}
	want, got := importedTypes(s.Descriptors.GetFile(), refs), importedTypes(actual, refs)
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		if err := s.CompareFile(want[name], got[name]); err != nil {
			return fmt.Errorf("compiled Go import %s: %w", name, err)
		}
	}
	return nil
}

// Give each selected type its own descriptor view. Nested types are checked
// under their full names, independently of whether the parent is reachable.
func importedTypes(files []*descriptorpb.FileDescriptorProto, refs map[string]bool) map[string]*descriptorpb.FileDescriptorProto {
	out := map[string]*descriptorpb.FileDescriptorProto{}
	for _, f := range files {
		view := func() *descriptorpb.FileDescriptorProto {
			return &descriptorpb.FileDescriptorProto{Name: f.Name, Package: f.Package, Syntax: f.Syntax, Edition: f.Edition, Options: f.Options}
		}
		var visit func(string, []*descriptorpb.DescriptorProto, []*descriptorpb.EnumDescriptorProto)
		visit = func(prefix string, messages []*descriptorpb.DescriptorProto, enums []*descriptorpb.EnumDescriptorProto) {
			for _, enum := range enums {
				name := prefix + enum.GetName()
				if refs[name] {
					v := view()
					v.EnumType = []*descriptorpb.EnumDescriptorProto{enum}
					out[name] = v
				}
			}
			for _, m := range messages {
				name := prefix + m.GetName()
				if refs[name] {
					v, decl := view(), proto.CloneOf(m)
					decl.NestedType, decl.EnumType = nil, nil
					v.MessageType = []*descriptorpb.DescriptorProto{decl}
					out[name] = v
				}
				visit(name+".", m.NestedType, m.EnumType)
			}
		}
		visit(strings.TrimPrefix(f.GetPackage()+".", "."), f.MessageType, f.EnumType)
	}
	return out
}
