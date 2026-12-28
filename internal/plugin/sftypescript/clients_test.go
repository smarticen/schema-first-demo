package sftypescript

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestClientRequestKeepsImportedMessagesAndServiceComments(t *testing.T) {
	const source = "app/v1/service.proto"
	const shared = "shared/v1/row.proto"
	wkt := protodesc.ToFileDescriptorProto(timestamppb.File_google_protobuf_timestamp_proto)
	ext := &descriptorpb.FileDescriptorProto{
		Name: proto.String(shared), Package: proto.String("shared.v1"), Syntax: proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/shared/v1")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Row")}},
		Service:     []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("UnusedService")}},
	}
	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String(source), Package: proto.String("app.v1"), Syntax: proto.String("proto3"),
		Options:    &descriptorpb.FileOptions{GoPackage: proto.String("example.com/app/v1")},
		Dependency: []string{shared, wkt.GetName()},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{Name: proto.String("PrivateService")},
			{Name: proto.String("PublicService"), Method: []*descriptorpb.MethodDescriptorProto{{
				Name: proto.String("Read"), InputType: proto.String(".shared.v1.Row"), OutputType: proto.String(".google.protobuf.Timestamp"),
			}}},
		},
		SourceCodeInfo: &descriptorpb.SourceCodeInfo{Location: []*descriptorpb.SourceCodeInfo_Location{
			{Path: []int32{6, 0}, Span: []int32{0, 0, 10}, LeadingComments: proto.String("Private")},
			{Path: []int32{6, 1, 2, 0}, Span: []int32{3, 0, 10}, LeadingComments: proto.String("Read")},
		}},
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{source}, ProtoFile: []*descriptorpb.FileDescriptorProto{wkt, ext, app},
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	original := proto.CloneOf(req)
	p := Plan{gen: gen, Services: ServicePlan{Excluded: []string{"app.v1.PrivateService", "shared.v1.UnusedService"}}}
	es, query := p.ClientRequest(true), p.ClientRequest(false)
	if !slices.Equal(es.FileToGenerate, []string{shared, source}) || !slices.Equal(query.FileToGenerate, []string{source}) {
		t.Fatalf("unexpected roots for ES and Query: %v, %v", es.FileToGenerate, query.FileToGenerate)
	}
	for _, sdk := range []*pluginpb.CodeGeneratorRequest{es, query} {
		file := sdk.ProtoFile[2]
		if len(file.Service) != 1 || file.Service[0].GetName() != "PublicService" || len(sdk.ProtoFile[1].Service) != 0 || len(sdk.ProtoFile[1].MessageType) != 1 {
			t.Fatal("service filtering removed SDK messages or exposed an internal service")
		}
		loc := file.SourceCodeInfo.Location
		if len(loc) != 1 || !slices.Equal(loc[0].Path, []int32{6, 0, 2, 0}) || loc[0].GetLeadingComments() != "Read" {
			t.Fatalf("comments attached to the wrong method: %v", loc)
		}
	}
	if !proto.Equal(req, original) {
		t.Fatal("projecting SDK inputs changed the backend descriptors")
	}
}
