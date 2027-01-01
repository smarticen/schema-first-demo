package server

import (
	"sync"

	"buf.build/go/protovalidate"
	metaschemav1 "example.com/wiki/api/metaschema/v1"
	refreshv1 "example.com/wiki/api/refresh/v1"
	embeddingindexv1 "example.com/wiki/api/retrieval/v1"
	sourcev1 "example.com/wiki/api/source/v1"
	spacev1 "example.com/wiki/api/space/v1"
	wikipagev1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/apphost"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	updatepb "google.golang.org/protobuf/types/known/fieldmaskpb"
)

// NewProtoValidator precompiles the buf.validate rules declared on every public RPC request message.
func NewProtoValidator() (protovalidate.Validator, error) {
	return compiledValidator()
}

// Validation and registration tests share the published protocol boundary.
func publishedFiles() []protoreflect.FileDescriptor {
	return []protoreflect.FileDescriptor{
		spacev1.File_space_v1_space_proto, metaschemav1.File_metaschema_v1_metaschema_proto,
		refreshv1.File_refresh_v1_refresh_proto, sourcev1.File_source_v1_source_proto,
		wikipagev1.File_wiki_v1_wiki_proto, embeddingindexv1.File_retrieval_v1_retrieval_proto,
	}
}

var compiledValidator = sync.OnceValues(func() (protovalidate.Validator, error) {
	var inputs []protoreflect.MessageDescriptor
	for _, file := range publishedFiles() {
		services := file.Services()
		for i := 0; i < services.Len(); i++ {
			methods := services.Get(i).Methods()
			for j := 0; j < methods.Len(); j++ {
				inputs = append(inputs, methods.Get(j).Input())
			}
		}
	}
	return protovalidate.New(
		protovalidate.WithMessageDescriptors(inputs...),
		protovalidate.WithDisableLazy(),
		protovalidate.WithFailFast(),
	)
})

// REQUIRED on the request envelope and identity always applies. Only
// selected resource fields participate in a partial update. Protovalidate
// still evaluates the complete request, including application CEL rules.
func validateRequired(msg proto.Message) error {
	var mask *updatepb.FieldMask
	var field string
	switch request := msg.(type) {
	case *spacev1.UpdateSpaceRequest:
		field, mask = "space", request.GetUpdateMask()
	case *sourcev1.UpdateSourceRequest:
		field, mask = "source", request.GetUpdateMask()
	}
	return apphost.RequiredFields(msg, field, mask)
}

var validatePolicyRequest = apphost.PolicyCheck(NewProtoValidator, validateRequired)
