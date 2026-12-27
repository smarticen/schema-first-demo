package semantics

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// CompareFile compares the reflected Protobuf contract with its source. Buf
// managed mode may set language-specific file options. Preserve *all* custom
// options, unknown validation rules, oneofs, wire numbers and streaming flags.
func (s *Source) CompareFile(want, got *descriptorpb.FileDescriptorProto) error {
	if want == nil || got == nil {
		return fmt.Errorf("missing descriptor %q (observed %q)", want.GetName(), got.GetName())
	}
	a, b := wireFile(want), wireFile(got)
	if proto.Equal(a, b) {
		return nil
	}
	// A protogen request can contain dynamically resolved option values
	// where the wire decoder retained unknown bytes (e.g. buf.validate).
	// Re-decode both against one registry so field order and resolution
	// history are immaterial. Repeated field order still matters.
	if s.Descriptors != nil {
		files, err := protodesc.NewFiles(s.Descriptors)
		if err != nil {
			return err
		}
		opts := proto.UnmarshalOptions{Resolver: dynamicpb.NewTypes(files)}
		for _, f := range []*descriptorpb.FileDescriptorProto{a, b} {
			data, err := proto.Marshal(f)
			if err != nil {
				return err
			}
			if err = opts.Unmarshal(data, f); err != nil {
				return fmt.Errorf("decode %s options: %w", want.GetName(), err)
			}
		}
		if proto.Equal(a, b) {
			return nil
		}
	}
	for _, pair := range []struct {
		label       string
		left, right []proto.Message
	}{
		{"message", asMessages(a.MessageType), asMessages(b.MessageType)},
		{"enum", asMessages(a.EnumType), asMessages(b.EnumType)},
		{"service", asMessages(a.Service), asMessages(b.Service)},
	} {
		if len(pair.left) != len(pair.right) {
			return fmt.Errorf("%s: expected %d %ss, got %d", a.GetName(), len(pair.left), pair.label, len(pair.right))
		}
		for i, x := range pair.left {
			if !proto.Equal(x, pair.right[i]) {
				return fmt.Errorf("%s: %s %s differs from source descriptor", a.GetName(), pair.label, x.(interface{ GetName() string }).GetName())
			}
		}
	}
	return fmt.Errorf("%s: file descriptor metadata, imports or options differ", a.GetName())
}

func asMessages[T proto.Message](xs []T) []proto.Message {
	out := make([]proto.Message, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func wireFile(in *descriptorpb.FileDescriptorProto) *descriptorpb.FileDescriptorProto {
	f := proto.CloneOf(in)
	f.SourceCodeInfo = nil
	if opt := f.Options; opt != nil {
		m := opt.ProtoReflect()
		m.Range(func(field protoreflect.FieldDescriptor, _ protoreflect.Value) bool {
			if field.IsExtension() {
				return true
			}
			switch field.Name() {
			case "java_package", "java_outer_classname", "java_multiple_files", "java_string_check_utf8",
				"go_package", "objc_class_prefix", "csharp_namespace", "swift_prefix", "php_namespace", "php_metadata_namespace", "ruby_package":
				m.Clear(field)
			}
			return true
		})
		if proto.Size(opt) == 0 {
			f.Options = nil
		}
	}
	return f
}
