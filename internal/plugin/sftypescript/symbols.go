package sftypescript

import (
	"regexp"
	"strconv"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// The SDK imports the names exposed by protoc-gen-es. Its descriptor names
// share a namespace with shapes, file descriptors and nested declarations.
type exports map[protoreflect.FileDescriptor]map[protoreflect.FullName]string

var fileSeparators = regexp.MustCompile("[^a-zA-Z0-9_]+")

func (symbols exports) name(d protoreflect.Descriptor) string {
	file := d.ParentFile()
	if symbols[file] == nil {
		symbols[file] = fileExports(file)
	}
	return symbols[file][d.FullName()]
}

func fileExports(file protoreflect.FileDescriptor) map[protoreflect.FullName]string {
	taken := make(map[string]bool)
	reserve := func(name string) string {
		// @bufbuild/protoplugin's safeIdentifier escapes reserved exports.
		switch name {
		case "break", "case", "catch", "class", "const", "continue", "debugger", "default",
			"delete", "do", "else", "export", "extends", "false", "finally", "for", "function",
			"if", "import", "in", "instanceof", "new", "null", "return", "super", "switch",
			"this", "throw", "true", "try", "typeof", "var", "void", "while", "with", "yield",
			"enum", "implements", "interface", "let", "package", "private", "protected", "public",
			"static", "Object", "bigint", "number", "boolean", "string", "object", "globalThis",
			"Uint8Array", "Partial":
			taken[name] = true
		}
		candidate := name
		if taken[candidate] {
			candidate = name + "$"
			for n := 1; taken[candidate]; n++ {
				candidate = name + "$" + strconv.Itoa(n)
			}
		}
		taken[candidate] = true
		return candidate
	}
	type export struct {
		key  protoreflect.FullName
		name string
	}
	var descriptors []export
	var visit func(protoreflect.MessageDescriptors, protoreflect.EnumDescriptors)
	add := func(d protoreflect.Descriptor) {
		local := strings.TrimPrefix(string(d.FullName()), string(file.Package())+".")
		name := strings.ReplaceAll(local, ".", "_")
		reserve(name)
		descriptors = append(descriptors, export{d.FullName(), name + "Schema"})
	}
	visit = func(messages protoreflect.MessageDescriptors, enums protoreflect.EnumDescriptors) {
		for i := 0; i < messages.Len(); i++ {
			m := messages.Get(i)
			if !m.IsMapEntry() {
				add(m)
				visit(m.Messages(), m.Enums())
			}
		}
		for i := 0; i < enums.Len(); i++ {
			add(enums.Get(i))
		}
	}
	visit(file.Messages(), file.Enums())
	reserve("file_" + fileSeparators.ReplaceAllString(strings.TrimSuffix(file.Path(), ".proto"), "_"))
	result := make(map[protoreflect.FullName]string)
	for _, desc := range descriptors {
		result[desc.key] = reserve(desc.name)
	}
	for i := 0; i < file.Services().Len(); i++ {
		svc := file.Services().Get(i)
		result[svc.FullName()] = reserve(string(svc.Name()))
	}
	return result
}

func modulePath(file protoreflect.FileDescriptor) string {
	path := file.Path()
	// Protobuf-ES supplies well-known types with the runtime.
	switch path {
	case "google/protobuf/any.proto", "google/protobuf/descriptor.proto", "google/protobuf/duration.proto",
		"google/protobuf/empty.proto", "google/protobuf/field_mask.proto", "google/protobuf/struct.proto",
		"google/protobuf/timestamp.proto", "google/protobuf/wrappers.proto", "google/protobuf/compiler/plugin.proto":
		return "@bufbuild/protobuf/wkt"
	case "google/protobuf/api.proto", "google/protobuf/source_context.proto", "google/protobuf/type.proto":
		return "@bufbuild/protobuf/wkt/" + strings.TrimSuffix(path, ".proto") + "_pb.js"
	}
	return "../../src/gen/" + strings.TrimSuffix(path, ".proto") + "_pb.js"
}

func (symbols exports) message(m protoreflect.MessageDescriptor) messageRef {
	return messageRef{Module: modulePath(m.ParentFile()), Symbol: symbols.name(m)}
}
