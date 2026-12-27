package tsprobe

import (
	"bytes"
	"maps"
	"strings"
	"testing"

	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// A decoder can return an apparently valid message while losing entries
// or unrecognized tags. Keep the same descriptors throughout this test.
func TestBinarySamplesRejectDataLoss(t *testing.T) {
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		protodesc.ToFileDescriptorProto(structpb.File_google_protobuf_struct_proto),
		protodesc.ToFileDescriptorProto(wrapperspb.File_google_protobuf_wrappers_proto),
		protodesc.ToFileDescriptorProto(emptypb.File_google_protobuf_empty_proto),
	}}
	owned := map[string]bool{}
	for _, fd := range fds.File {
		owned[fd.GetName()] = true
	}
	s, err := samples(&semantics.Source{Descriptors: fds, Files: owned}, nil)
	if err != nil {
		t.Fatal(err)
	}
	output := map[string][]byte{}
	for name, want := range s.want {
		got := want.New().Interface()
		if err := proto.Unmarshal(s.input[name], got); err != nil {
			t.Fatal(err)
		}
		proto.Merge(got, proto.Clone(got))
		output[name], err = proto.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = s.check(output); err != nil {
		t.Fatal(err)
	}
	for name, data := range s.input {
		broken := maps.Clone(output)
		broken[name] = data
		if err := s.check(broken); err == nil || !strings.Contains(err.Error(), "unchanged wire challenge") {
			t.Errorf("accepted copied input for %s: %v", name, err)
		}
	}
	for drop, name := range map[string]string{
		"map": "google.protobuf.Struct", "unknown": "google.protobuf.Empty",
		"scalar": "google.protobuf.DoubleValue", "list": "google.protobuf.ListValue",
	} {
		m := proto.CloneOf(s.want[name])
		switch drop {
		case "unknown":
			m.SetUnknown(nil)
		case "list":
			m.Mutable(m.Descriptor().Fields().Get(0)).List().Truncate(1)
		default:
			m.Clear(m.Descriptor().Fields().Get(0))
		}
		broken := maps.Clone(output)
		broken[name], err = proto.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.check(broken); err == nil {
			t.Errorf("accepted missing %s fields", drop)
		}
	}
	// Keeping the correct doubled unknown marker must not mask byte-for-byte
	// forwarding of the shadowed scalar prefix.
	const name = "google.protobuf.StringValue"
	shadow := scalarShadows(s.want[name], output[name])
	if !bytes.HasPrefix(s.input[name], shadow) || len(shadow) == 0 {
		t.Fatal("missing scalar shadow")
	}
	broken := maps.Clone(output)
	broken[name] = append(shadow, output[name]...)
	if err := s.check(broken); err == nil || !strings.Contains(err.Error(), "duplicate singular field") {
		t.Errorf("accepted copied scalar: %v", err)
	}
}
