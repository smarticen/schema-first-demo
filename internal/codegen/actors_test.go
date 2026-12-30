package codegen_test

import (
	"go/format"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTypedMailboxObservation(t *testing.T) {
	const input, state = "book.v1.Nested.Command", "book.v1.State"
	service := func(name string, model v2.ConcurrencyModel) *descriptorpb.ServiceDescriptorProto {
		opt := &descriptorpb.ServiceOptions{}
		cell := &v2.CellOptions{
			Internal:    true,
			State:       &v2.StateSpec{StateMessage: state, AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE},
			Concurrency: &v2.ConcurrencySpec{Model: model},
			Ports:       []*v2.PortDeclaration{{Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: input, PortName: "inbox"}},
		}
		if model == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED {
			cell.Concurrency.PartitionKeyExpr = "msg.tenant_id"
			cell.Ports[0].Backpressure = &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, Capacity: 7}
		}
		if name == "PersistentService" {
			cell.State.Durability = &v2.DurabilitySpec{StorageRef: "db:books"}
		}
		proto.SetExtension(opt, v2.E_Cell, cell)
		return &descriptorpb.ServiceDescriptorProto{Name: proto.String(name), Options: opt}
	}
	command := &descriptorpb.DescriptorProto{
		Name: proto.String("Command"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("tenant_id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
			{Name: proto.String("region_id"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name: proto.String("book/v1/app.proto"), Package: proto.String("book.v1"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Nested"), NestedType: []*descriptorpb.DescriptorProto{command}},
			{Name: proto.String("State")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			service("LedgerService", v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED),
			service("CounterService", v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER),
			service("PersistentService", v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER),
		},
	}}}
	options := codegen.Options{GoModule: "example.org/catalog", GoOnly: true}
	model, err := codegen.ParseDescriptors(options, fds)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := codegen.RenderTemplate("", "arch_runtime.go.tmpl", model)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = format.Source(raw)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, want := range []string{"NewLedgerMailbox", "NewCounterMailbox", "sup, 4, 7, true", ".GetTenantId", "256", "sup, 1, 256, false"} {
		if !strings.Contains(body, want) {
			t.Fatalf("generated arch_runtime.go missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "NewPersistentMailbox") {
		t.Fatalf("unexpected durable worker generated:\n%s", body)
	}
}
