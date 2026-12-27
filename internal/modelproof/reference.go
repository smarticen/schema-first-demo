package modelproof

import (
	"sync"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Reference declarations come from sf's pinned bindings, never from the
// application being certified. Lean compares shapes after independently
// decoding each side. Leave the evolving Protovalidate payload to its
// official compiler, while still pinning its extension identities in Lean.
var optionReference = sync.OnceValue(func() []byte {
	var set descriptorpb.FileDescriptorSet
	for _, file := range []protoreflect.FileDescriptor{
		v1.File_sf_v1_options_proto,
		v2.File_sf_arch_v2_arch_proto,
		kerrors.File_errors_errors_proto,
		annotations.File_google_api_annotations_proto,
		annotations.File_google_api_http_proto,
		annotations.File_google_api_field_behavior_proto,
	} {
		set.File = append(set.File, protodesc.ToFileDescriptorProto(file))
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(&set)
	if err != nil {
		panic(err)
	}
	return raw
})
