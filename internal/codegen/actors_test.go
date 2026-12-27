package codegen_test

import (
	"go/format"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/conformance"
	"schema-first-demo/internal/semantics"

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
	src, err := semantics.Read(fds, v2.TargetLanguage_TARGET_LANGUAGE_GO, nil)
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
	root := t.TempDir()
	path := filepath.Join(root, "internal", "biz", "arch_runtime_gen.go")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	observe := func(body string) []semantics.Worker {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		got, err := conformance.GoWorkers(root, options, fds, src)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	want := []semantics.Worker{
		{Service: "book.v1.CounterService", Input: input, State: state, Capacity: 256, Parallelism: 1, Shards: 1, Block: true},
		{Service: "book.v1.LedgerService", Input: input, State: state, Capacity: 7, Parallelism: 1, Shards: 4, KeyField: "tenant_id"},
	}
	if got := observe(string(raw)); !slices.Equal(got, want) {
		t.Fatalf("observed %+v", got)
	}
	// The observation must report what was really wired. The proof compares
	// these rows to independent source-side defaults and field names.
	changed := strings.NewReplacer("sup, 4, 7, true", "sup, 3, 11, false", ".GetTenantId, handle", ".GetRegionId, handle").Replace(string(raw))
	want[1].Shards, want[1].Capacity, want[1].Block, want[1].KeyField = 3, 11, true, "region_id"
	if got := observe(changed); !slices.Equal(got, want) {
		t.Fatalf("did not observe modified arguments: %+v", got)
	}
}
