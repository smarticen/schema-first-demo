package integration

import (
	"context"
	"testing"

	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/biz"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	pb "google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

// In-process tests have only a request. Reject ambiguous inputs instead of guessing the RPC.
func checkDelivery(work domain.Application, ctx context.Context, request protoreflect.Message) error {
	input := request.Descriptor()
	services := input.ParentFile().Services()
	var path string
	for i := range services.Len() {
		service := services.Get(i)
		methods := service.Methods()
		for j := range methods.Len() {
			method := methods.Get(j)
			if method.Input() != input {
				continue
			}
			if path != "" {
				return biz.Denied()
			}
			path = "/" + string(service.FullName()) + "/" + string(method.Name())
		}
	}
	if path == "" {
		return biz.Denied()
	}
	return domain.CheckOperationDelivery(ctx, work, path, request, nil)
}

func TestDeliveryRejectsAmbiguousRequest(t *testing.T) {
	service := &pb.ServiceDescriptorProto{Name: proto.String("Test")}
	for _, name := range []string{"A", "B"} {
		service.Method = append(service.Method, &pb.MethodDescriptorProto{
			Name: proto.String(name), InputType: proto.String(".Shared"), OutputType: proto.String(".Shared"),
		})
	}
	file, err := protodesc.NewFile(&pb.FileDescriptorProto{
		Name: proto.String("shared.proto"), Syntax: proto.String("proto3"),
		MessageType: []*pb.DescriptorProto{{Name: proto.String("Shared")}},
		Service:     []*pb.ServiceDescriptorProto{service},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if checkDelivery(new(biz.Workspace), t.Context(), dynamicpb.NewMessage(file.Messages().Get(0))) == nil {
		t.Fatal("ambiguous request silently selected a method")
	}
}
