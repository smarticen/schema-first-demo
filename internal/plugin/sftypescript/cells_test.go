package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func workerRequest(t *testing.T, model v2.ConcurrencyModel, pressure *v2.BackpressureSpec) *protogen.Plugin {
	t.Helper()
	opts := &descriptorpb.ServiceOptions{}
	state := &v2.StateSpec{StateMessage: "mesh.v1.State", AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE}
	concurrency := &v2.ConcurrencySpec{Model: model}
	switch model {
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED:
		concurrency.ShardCount, concurrency.PartitionKeyExpr = 17, "msg.tenant_id"
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE:
		state = &v2.StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS}
		concurrency.Parallelism = 3
	}
	proto.SetExtension(opts, v2.E_Cell, &v2.CellOptions{
		Internal:    true,
		Deployment:  &v2.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT},
		State:       state,
		Concurrency: concurrency,
		Ports: []*v2.PortDeclaration{{
			PortName: "inbox", Direction: v2.PortDirection_PORT_DIRECTION_IN,
			Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
			MessageType: "mesh.v1.Event.Command", Backpressure: pressure,
		}},
	})
	f := &descriptorpb.FileDescriptorProto{
		Name: proto.String("mesh/v1/work.proto"), Package: proto.String("mesh.v1"), Syntax: proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/mesh/v1;meshv1")},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("State")},
			{Name: proto.String("Event"), NestedType: []*descriptorpb.DescriptorProto{
				{Name: proto.String("Command"), Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("tenant_id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				}},
			}},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("WorkerService"), Options: opts}},
	}
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		ProtoFile: []*descriptorpb.FileDescriptorProto{f}, FileToGenerate: []string{f.GetName()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return gen
}

func TestNodeKernelGeneration(t *testing.T) {
	gen := workerRequest(t, v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, &v2.BackpressureSpec{
		Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 19,
	})
	if err := generate(gen, "", true); err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, file := range gen.Response().File {
		files[file.GetName()] = file.GetContent()
	}
	if warnings := files["__sf_node/warnings.txt"]; warnings != "" {
		t.Fatalf("supported worker rejected: %s", warnings)
	}
	for name, parts := range map[string][]string{
		"__sf_node/gen/cells.ts":                   {"Event_CommandSchema", "StateSchema", "capacity: 19", "block: true", "tenant_id", ", 17)"},
		"__sf_node/gen/registry.ts":                {"openCells()", "RegistryOptions", "cell.close()"},
		"__sf_node/cells/mesh.v1.WorkerService.ts": {"Commands", "Code.Unimplemented"},
		"__sf_node/gen/cell_contract.test.ts":      {"mesh.v1.WorkerService"},
	} {
		for _, part := range parts {
			if !strings.Contains(files[name], part) {
				t.Errorf("%s: missing %q", name, part)
			}
		}
	}
	if strings.Contains(files["sdk.ts"], "WorkerService") {
		t.Fatal("internal worker exposed in SDK")
	}
}

func TestNodePipelineDefaultsAndUnsupportedCells(t *testing.T) {
	for _, test := range []struct {
		model        v2.ConcurrencyModel
		backpressure *v2.BackpressureSpec
		unsupported  string
	}{
		{v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE, nil, ""},
		{v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER, &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED}, "UNBOUNDED"},
		{v2.ConcurrencyModel_CONCURRENCY_MODEL_CRDT_CONCURRENT, nil, "CRDT_CONCURRENT"},
	} {
		gen := workerRequest(t, test.model, test.backpressure)
		arch, err := archir.BuildFromFilesWithLanguage([]protoreflect.FileDescriptor{gen.Files[0].Desc}, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT)
		if err != nil {
			t.Fatal(err)
		}
		cells, warnings := nodeCells(gen.Files, arch)
		if test.unsupported != "" {
			if len(cells) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0], test.unsupported) {
				t.Fatalf("unsupported %s: cells=%+v warnings=%v", test.unsupported, cells, warnings)
			}
		} else if len(cells) != 1 || cells[0].Capacity != 256 || cells[0].Parallelism != 3 || !cells[0].Block {
			t.Fatalf("pipeline defaults: cells=%+v warnings=%v", cells, warnings)
		}
	}
}

func TestNodeShardedMailboxDefaults(t *testing.T) {
	for _, tc := range []struct {
		pressure *v2.BackpressureSpec
		capacity uint32
		block    bool
	}{
		{nil, 256, true},
		{&v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, Capacity: 1}, 1, false},
	} {
		req := workerRequest(t, v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, tc.pressure).Request
		contract := proto.GetExtension(req.ProtoFile[0].Service[0].Options, v2.E_Cell).(*v2.CellOptions)
		contract.Concurrency.ShardCount = 0
		gen, err := (protogen.Options{}).New(req)
		if err != nil {
			t.Fatal(err)
		}
		arch, err := archir.BuildFromFiles([]protoreflect.FileDescriptor{gen.Files[0].Desc})
		if err != nil {
			t.Fatal(err)
		}
		cells, warnings := nodeCells(gen.Files, arch)
		if len(warnings) != 0 || len(cells) != 1 || cells[0].Shards != 4 || cells[0].Capacity != tc.capacity || cells[0].Block != tc.block {
			t.Fatalf("cells=%+v warnings=%v", cells, warnings)
		}
	}
}

func TestNodeStarterCounterAndSDKIsolation(t *testing.T) {
	req := workerRequest(t, v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER, nil).Request
	file := req.ProtoFile[0]
	contracts := proto.GetExtension(file.Service[0].Options, v2.E_Cell).(*v2.CellOptions)
	contracts.State.StateMessage = "mesh.v1.WorkerState"
	contracts.Ports[0].MessageType = "mesh.v1.WorkerCommand"
	value := func(number int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{Name: proto.String("value"), Number: &number, Type: descriptorpb.FieldDescriptorProto_TYPE_UINT64.Enum()}
	}
	file.MessageType = []*descriptorpb.DescriptorProto{
		{Name: proto.String("WorkerState"), Field: []*descriptorpb.FieldDescriptorProto{value(1)}},
		{Name: proto.String("WorkerCommand"), Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("key"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
			value(2),
		}},
	}
	for _, node := range []bool{true, false} {
		gen, err := (protogen.Options{}).New(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := generate(gen, "", node); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, out := range gen.Response().File {
			if out.GetName() == "__sf_node/cells/mesh.v1.WorkerService.ts" {
				found = strings.Contains(out.GetContent(), "state.value + command.value")
			}
			if !node && out.GetName() != "sdk.ts" {
				t.Fatalf("unexpected SDK output: %s", out.GetName())
			}
		}
		if found != node {
			t.Fatalf("server=%v counter kernel present=%v", node, found)
		}
	}
}
