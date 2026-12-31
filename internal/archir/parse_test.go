package archir

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestBuildCellDependenciesAndEvents(t *testing.T) {
	auditOpts := &descriptorpb.ServiceOptions{}
	proto.SetExtension(auditOpts, sfarchv2.E_Cell, &sfarchv2.CellOptions{
		Domain:         "audit",
		Internal:       true,
		ConsumesEvents: []string{"order.v1.OrderCreated"},
	})
	orderOpts := &descriptorpb.ServiceOptions{}
	proto.SetExtension(orderOpts, sfarchv2.E_Cell, &sfarchv2.CellOptions{
		Domain:    "order",
		DependsOn: []string{"audit.v1.AuditService"},
		State: &sfarchv2.StateSpec{
			StateMessage: "order.v1.Order", AccessMode: sfarchv2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE,
			Durability: &sfarchv2.DurabilitySpec{StorageRef: "db:orders"},
		},
	})
	createOpts := &descriptorpb.MethodOptions{}
	proto.SetExtension(createOpts, sfarchv2.E_Port, &sfarchv2.PortOptions{
		EmitsEvents: []string{"order.v1.OrderCreated"},
	})

	fds := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:    proto.String("audit/v1/audit.proto"),
				Package: proto.String("audit.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("M")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("AuditService"),
						Options: auditOpts,
						Method:  []*descriptorpb.MethodDescriptorProto{{Name: proto.String("Log"), InputType: proto.String(".audit.v1.M"), OutputType: proto.String(".audit.v1.M")}},
					},
				},
			},
			{
				Name:    proto.String("order/v1/order.proto"),
				Package: proto.String("order.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("OrderCreated")},
					{Name: proto.String("Order")},
					{Name: proto.String("M")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("OrderService"),
						Options: orderOpts,
						Method:  []*descriptorpb.MethodDescriptorProto{{Name: proto.String("CreateOrder"), InputType: proto.String(".order.v1.M"), OutputType: proto.String(".order.v1.Order"), Options: createOpts}},
					},
				},
			},
		},
	}

	arch, err := Build(fds)
	if err != nil {
		t.Fatal(err)
	}
	if len(arch.Cells) != 2 {
		t.Fatalf("expected 2 cells, got %d", len(arch.Cells))
	}
	order := arch.CellByFullName["order.v1.OrderService"]
	if order == nil || order.ResourceName != "Order" || order.State.StorageRef != "db:orders" || order.State.AccessMode != sfarchv2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE || order.Concurrency.Model != sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_STATELESS_PARALLEL {
		t.Fatalf("unexpected projected order cell: %+v", order)
	}
	var hasRPC, hasPubSub bool
	for _, ch := range arch.Channels {
		if ch.Synthetic && ch.Interaction == sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC && ch.Src.Cell == "order.v1.OrderService" && ch.Dst.Cell == "audit.v1.AuditService" {
			hasRPC = true
		}
		if ch.Synthetic && ch.Interaction == sfarchv2.InteractionKind_INTERACTION_KIND_PUBSUB && ch.MessageType == "order.v1.OrderCreated" {
			hasPubSub = true
		}
	}
	if !hasRPC || !hasPubSub {
		t.Fatalf("expected synthetic SYNC_RPC and PUBSUB channels, got %+v", arch.Channels)
	}
}

func TestBuildFromModelProtos(t *testing.T) {
	protoc, err := exec.LookPath("protoc")
	if err != nil {
		t.Skip("protoc not installed")
	}
	out := filepath.Join(t.TempDir(), "models.binpb")
	cmd := exec.CommandContext(t.Context(), protoc,
		"-I", "../../proto",
		"-I", "../../proto/testdata",
		"--include_imports", "--descriptor_set_out="+out,
		"feedback/v1/feedback.proto", "ring/v1/ring.proto", "pipeline/v1/pipeline.proto", "shard/v1/shard.proto", "remote/v1/remote.proto")
	if buf, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("protoc failed: %v\n%s", err, string(buf))
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &fds); err != nil {
		t.Fatal(err)
	}
	arch, err := Build(&fds)
	if err != nil {
		t.Fatal(err)
	}
	if len(arch.Cells) < 8 {
		t.Fatalf("expected >=8 cells across the models, got %d", len(arch.Cells))
	}
	var hasRingBuf, hasNearData, hasFeedback bool
	for _, ch := range arch.Channels {
		if ch.Backpressure.IsRingBuffer() && ch.Backpressure.Capacity == 65536 {
			hasRingBuf = true
		}
		if ch.Locality == sfarchv2.LocalityMode_LOCALITY_MODE_MOVE_COMPUTE_TO_DATA {
			hasNearData = true
		}
		if ch.Combinator == sfarchv2.CompositionCombinator_COMPOSITION_COMBINATOR_FEEDBACK {
			hasFeedback = true
		}
	}
	if !hasRingBuf || !hasNearData || !hasFeedback {
		t.Fatalf("missing expected channel semantics: ring=%t near=%t feedback=%t", hasRingBuf, hasNearData, hasFeedback)
	}
	for _, language := range []sfarchv2.TargetLanguage{sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO, sfarchv2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT} {
		a, err := BuildWithLanguage(&fds, language)
		if err != nil {
			t.Fatal(err)
		}
		plans, warnings := a.LocalPipelines(language)
		if len(warnings) > 0 || len(plans) != 1 || plans[0].Name != "pipeline.v1.InspectService" || len(plans[0].Stages) != 3 {
			t.Fatalf("plans for %s: %#v, %v", language, plans, warnings)
		}
		for i, stage := range plans[0].Stages {
			if stage.Capacity != []uint32{64, 32, 16}[i] || stage.Parallelism != []uint32{2, 4, 1}[i] || stage.Input.MessageType != "pipeline.v1.BatchRef" {
				t.Fatalf("unexpected %s step %d: %+v", language, i, stage)
			}
		}
	}
}

func TestApplicationInputsOverrideNamespaceHeuristics(t *testing.T) {
	files := new(descriptorpb.FileDescriptorSet)
	for _, pkg := range []string{"buf.catalog.v1", "google.cloud.example.v1", "imported.v1"} {
		files.File = append(files.File, &descriptorpb.FileDescriptorProto{
			Name: proto.String(pkg + ".proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
			Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("ReadService")}},
		})
	}
	arch, err := BuildForInputs(files, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO, func(path string) bool {
		return path != "imported.v1.proto"
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(arch.Cells) != 2 || arch.CellByFullName["buf.catalog.v1.ReadService"] == nil || arch.CellByFullName["google.cloud.example.v1.ReadService"] == nil {
		t.Fatalf("input selection was overridden by a package name: %+v", arch.CellByFullName)
	}
}
