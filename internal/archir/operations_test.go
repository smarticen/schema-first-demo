package archir

import (
	"reflect"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
)

func operationFixture(port *v2.PortOptions) *pb.FileDescriptorSet {
	field := func(name string, number int32) *pb.FieldDescriptorProto {
		return &pb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(number),
			Type: pb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: pb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()}
	}
	method := func(name string, p *v2.PortOptions) *pb.MethodDescriptorProto {
		opts := &pb.MethodOptions{}
		proto.SetExtension(opts, v2.E_Port, p)
		return &pb.MethodDescriptorProto{Name: proto.String(name), InputType: proto.String(".shop.Request"),
			OutputType: proto.String(".shop.Item"), Options: opts}
	}
	opts := &pb.ServiceOptions{}
	proto.SetExtension(opts, v2.E_Cell, &v2.CellOptions{State: &v2.StateSpec{
		StateMessage: "shop.Item", AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE,
		Durability: &v2.DurabilitySpec{StorageRef: "db:items"},
	}})
	return &pb.FileDescriptorSet{File: []*pb.FileDescriptorProto{
		{Name: proto.String("app.proto"), Package: proto.String("shop"), Syntax: proto.String("proto3"),
			Dependency: []string{"reads.proto"},
			Service: []*pb.ServiceDescriptorProto{{Name: proto.String("Catalog"), Options: opts,
				Method: []*pb.MethodDescriptorProto{method("CreateItem", port), method("DeleteItem", &v2.PortOptions{})}}}},
		{Name: proto.String("reads.proto"), Package: proto.String("shop"), Syntax: proto.String("proto3"),
			MessageType: []*pb.DescriptorProto{
				{Name: proto.String("Request"), Field: []*pb.FieldDescriptorProto{field("tenant", 1)}},
				{Name: proto.String("Item"), Field: []*pb.FieldDescriptorProto{field("name", 1), field("id", 2)}},
			},
			Service: []*pb.ServiceDescriptorProto{{Name: proto.String("Reads"), Method: []*pb.MethodDescriptorProto{
				method("List", &v2.PortOptions{Operation: &v2.OperationSpec{Kind: v2.OperationSpec_KIND_QUERY, View: "items"}}),
				method("Get", &v2.PortOptions{Operation: &v2.OperationSpec{Kind: v2.OperationSpec_KIND_QUERY,
					View: "detail", Projection: []string{"name", "id"}, DeliveryGuard: "checkAccess"},
					Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{ScopeField: "tenant"}}}),
			}}},
		},
	}}
}

func TestOperationContracts(t *testing.T) {
	fds := operationFixture(&v2.PortOptions{Operation: &v2.OperationSpec{
		Kind: v2.OperationSpec_KIND_COMMAND, Invalidates: []string{"items", "detail"},
	}})
	fds.File[0].Options = &pb.FileOptions{}
	proto.SetExtension(fds.File[0].Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Units: []*v2.DeploymentUnitSpec{{Id: "remote", Cells: []string{"shop.Reads"}}}},
	}})
	arch, err := BuildForInputs(fds, 0, func(path string) bool { return path == "app.proto" })
	if err != nil {
		t.Fatal(err)
	}
	want := []Operation{
		{Service: "shop.Catalog", Method: "CreateItem", Input: "shop.Request", Output: "shop.Item", Kind: "command", Invalidates: []string{"detail", "items"}},
		{Service: "shop.Reads", Method: "Get", Input: "shop.Request", Output: "shop.Item", Kind: "query",
			View: "detail", Projection: []string{"id", "name"}, ScopeField: "tenant", DeliveryGuard: "checkAccess"},
		{Service: "shop.Reads", Method: "List", Input: "shop.Request", Output: "shop.Item", Kind: "query", View: "items"},
	}
	if !reflect.DeepEqual(arch.Operations, want) || !reflect.DeepEqual(arch.InputOperations(), want[:1]) {
		t.Fatalf("operations = %+v, input = %+v", arch.Operations, arch.InputOperations())
	}
}

func TestInvalidOperations(t *testing.T) {
	const query, command = v2.OperationSpec_KIND_QUERY, v2.OperationSpec_KIND_COMMAND
	for _, tc := range []struct {
		name  string
		spec  *v2.OperationSpec
		issue string
	}{
		{"missing kind", &v2.OperationSpec{}, "kind"},
		{"unknown kind", &v2.OperationSpec{Kind: 99}, "kind"},
		{"guard", &v2.OperationSpec{Kind: query, DeliveryGuard: "call()"}, "delivery_guard"},
		{"view", &v2.OperationSpec{Kind: query, View: "a.b"}, "invalid view"},
		{"collision", &v2.OperationSpec{Kind: query, View: "items"}, "duplicate view"},
		{"query effect", &v2.OperationSpec{Kind: query, Invalidates: []string{"items"}}, "only commands"},
		{"command view", &v2.OperationSpec{Kind: command, View: "other"}, "only queries"},
		{"command projection", &v2.OperationSpec{Kind: command, Projection: []string{"id"}}, "only queries"},
		{"missing view", &v2.OperationSpec{Kind: query, Projection: []string{"id"}}, "requires a view"},
		{"request field", &v2.OperationSpec{Kind: query, View: "other", Projection: []string{"tenant"}}, "unknown projection"},
		{"duplicate projection", &v2.OperationSpec{Kind: query, View: "other", Projection: []string{"id", "id"}}, "duplicate projection"},
		{"missing target", &v2.OperationSpec{Kind: command, Invalidates: []string{"missing"}}, "unknown view"},
		{"invalid target", &v2.OperationSpec{Kind: command, Invalidates: []string{""}}, "invalid view"},
		{"duplicate target", &v2.OperationSpec{Kind: command, Invalidates: []string{"items", "items"}}, "duplicate view"},
		{"scope", &v2.OperationSpec{Kind: command}, "scope_field"},
		{"internal", &v2.OperationSpec{Kind: command}, "public unary"},
		{"stream", &v2.OperationSpec{Kind: command}, "public unary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := &v2.PortOptions{Operation: tc.spec}
			if tc.name == "scope" {
				port.Policy = &v2.PolicySpec{Auth: &v2.AuthPolicySpec{ScopeField: "id"}}
			}
			fds := operationFixture(port)
			svc := fds.File[0].Service[0]
			switch tc.name {
			case "internal":
				proto.SetExtension(svc.Options, v2.E_Cell, &v2.CellOptions{Internal: true})
			case "stream":
				svc.Method[0].ServerStreaming = proto.Bool(true)
			}
			if _, err := Build(fds); err == nil || !strings.Contains(err.Error(), tc.issue) {
				t.Fatalf("want %q, got %v", tc.issue, err)
			}
		})
	}
}
