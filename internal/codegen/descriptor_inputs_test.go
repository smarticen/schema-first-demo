package codegen

import (
	"slices"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestDescriptorInputsPreferServicesAndManifestsOverPathConventions(t *testing.T) {
	config := new(descriptorpb.FileOptions)
	proto.SetExtension(config, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{ArchId: "app"}})
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		{Name: proto.String("google/orders/v1/order.proto"), Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("OrderService")}}},
		{Name: proto.String("buf/store/v1/app.proto"), Options: config},
		{Name: proto.String("sf/store/v1/app.proto"), Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("StoreService")}}},
		{Name: proto.String("google/api/annotations.proto")},
		{Name: proto.String("buf/validate/validate.proto")},
		{Name: proto.String("sf/arch/v2/arch.proto")},
	}}
	opts := Options{}
	names, mappings := opts.DescriptorInputs(fds)
	if !slices.Equal(names, []string{"google/orders/v1/order.proto", "buf/store/v1/app.proto", "sf/store/v1/app.proto"}) || len(mappings) != 3 {
		t.Fatalf("unexpected inputs %v, mappings %v", names, mappings)
	}
	opts.IncludeFile = func(path string) bool { return path == "buf/store/v1/app.proto" }
	names, _ = opts.DescriptorInputs(fds)
	if !slices.Equal(names, []string{"buf/store/v1/app.proto"}) {
		t.Fatalf("ignored explicit application inputs: %v", names)
	}
}

func TestMixedGoPackageAliases(t *testing.T) {
	const module = "example.org/shop"
	msg, service := "item/v1/message.proto", "item/v1/service.proto"
	d := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		{Name: &msg, Package: proto.String("item.v1"), Syntax: proto.String("proto3")},
		{Name: &service, Package: proto.String("item.v1"), Syntax: proto.String("proto3"), Options: &descriptorpb.FileOptions{GoPackage: proto.String(module + "/api/item/v1;itempb")}},
	}}
	for _, tc := range []struct {
		want     string
		mappings []string
	}{
		{"itempb", nil},
		{"catalog", []string{"M" + service + "=" + module + "/api/item/v1;catalog"}},
	} {
		opts := Options{GoModule: module, GoMappings: tc.mappings}
		gen, err := opts.NewPlugin(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range gen.Files {
			if string(f.GoPackageName) != tc.want {
				t.Fatalf("Go package name for %s: %s, want %s", f.Desc.Path(), f.GoPackageName, tc.want)
			}
		}
	}
	if d.File[0].GetOptions().GetGoPackage() != "" {
		t.Fatal("changed the input descriptor")
	}
}
