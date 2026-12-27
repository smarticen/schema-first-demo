package lint

import (
	"strings"
	"testing"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func svcOpt(internal bool, deps, consumes []string) *descriptorpb.ServiceOptions {
	var body []byte
	for _, d := range deps {
		body = protowire.AppendTag(body, 5, protowire.BytesType)
		body = protowire.AppendString(body, d)
	}
	if internal {
		body = protowire.AppendTag(body, 7, protowire.VarintType)
		body = protowire.AppendVarint(body, 1)
	}
	for _, c := range consumes {
		body = protowire.AppendTag(body, 8, protowire.BytesType)
		body = protowire.AppendString(body, c)
	}
	var wrap []byte
	wrap = protowire.AppendTag(wrap, sfopts.ExtService, protowire.BytesType)
	wrap = protowire.AppendBytes(wrap, body)
	out := &descriptorpb.ServiceOptions{}
	_ = proto.Unmarshal(wrap, out)
	return out
}

func mtdOpt(emits []string, httpGet string) *descriptorpb.MethodOptions {
	var out descriptorpb.MethodOptions
	var wrap []byte
	if len(emits) > 0 {
		var body []byte
		for _, e := range emits {
			body = protowire.AppendTag(body, 8, protowire.BytesType)
			body = protowire.AppendString(body, e)
		}
		wrap = protowire.AppendTag(wrap, sfopts.ExtMethod, protowire.BytesType)
		wrap = protowire.AppendBytes(wrap, body)
	}
	if httpGet != "" {
		var hbody []byte
		hbody = protowire.AppendTag(hbody, 2, protowire.BytesType)
		hbody = protowire.AppendString(hbody, httpGet)
		wrap = protowire.AppendTag(wrap, sfopts.ExtHTTPRule, protowire.BytesType)
		wrap = protowire.AppendBytes(wrap, hbody)
	}
	_ = proto.Unmarshal(wrap, &out)
	return &out
}

func hasCode(vs []TopologyViolation, code string) bool {
	for _, v := range vs {
		if v.Code == code {
			return true
		}
	}
	return false
}

func TestCheckTopologyValidAndViolations(t *testing.T) {
	// Valid graph: OrderService -> AuditService (internal), db:orders, cache:redis, emits OrderCreated consumed by AuditService
	validFDS := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:    proto.String("audit/v1/audit.proto"),
				Package: proto.String("audit.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("Req")},
					{Name: proto.String("Resp")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("AuditService"),
						Options: svcOpt(true, nil, []string{"order.v1.OrderCreated"}),
						Method: []*descriptorpb.MethodDescriptorProto{
							{Name: proto.String("Record"), InputType: proto.String(".audit.v1.Req"), OutputType: proto.String(".audit.v1.Resp")},
						},
					},
				},
			},
			{
				Name:    proto.String("order/v1/order.proto"),
				Package: proto.String("order.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("OrderCreated")},
					{Name: proto.String("CreateReq")},
					{Name: proto.String("CreateResp")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("OrderService"),
						Options: svcOpt(false, []string{"audit.v1.AuditService", "db:orders", "cache:redis"}, nil),
						Method: []*descriptorpb.MethodDescriptorProto{
							{
								Name:       proto.String("Create"),
								InputType:  proto.String(".order.v1.CreateReq"),
								OutputType: proto.String(".order.v1.CreateResp"),
								Options:    mtdOpt([]string{"order.v1.OrderCreated"}, "/v1/orders"),
							},
						},
					},
				},
			},
		},
	}

	vs, err := CheckTopology(validFDS, map[string]bool{"orders": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("expected 0 violations, got %v", vs)
	}

	// Invalid graph covering all 6 violation codes
	invalidFDS := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:    proto.String("a/v1/a.proto"),
				Package: proto.String("a.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("M")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("AService"),
						Options: svcOpt(true, []string{"b.v1.BService", "missing.v1.Ghost", "db:missing_tbl"}, []string{"no.such.Event"}),
						Method: []*descriptorpb.MethodDescriptorProto{
							{
								Name:       proto.String("Call"),
								InputType:  proto.String(".a.v1.M"),
								OutputType: proto.String(".a.v1.M"),
								Options:    mtdOpt([]string{"no.such.Emitted"}, "/v1/a"),
							},
						},
					},
				},
			},
			{
				Name:    proto.String("b/v1/b.proto"),
				Package: proto.String("b.v1"),
				Syntax:  proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{
					{Name: proto.String("M")},
				},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{
						Name:    proto.String("BService"),
						Options: svcOpt(false, []string{"a.v1.AService"}, nil),
						Method: []*descriptorpb.MethodDescriptorProto{
							{Name: proto.String("Call"), InputType: proto.String(".b.v1.M"), OutputType: proto.String(".b.v1.M")},
						},
					},
				},
			},
		},
	}

	vs, err = CheckTopology(invalidFDS, map[string]bool{"orders": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{
		"INTERNAL_HTTP_BINDING",
		"INTERNAL_DEP_ON_PUBLIC",
		"UNKNOWN_SERVICE_DEP",
		"UNKNOWN_DB_DEP",
		"UNKNOWN_EVENT",
		"DEPENDENCY_CYCLE",
	} {
		if !hasCode(vs, code) {
			var lines []string
			for _, v := range vs {
				lines = append(lines, v.String())
			}
			t.Errorf("expected violation %s, got:\n%s", code, strings.Join(lines, "\n"))
		}
	}
}

func TestCheckTopologyArchV2Invariants(t *testing.T) {
	// 1. Valid cyclic Actor mesh with ASYNC_MESSAGE + FEEDBACK and power-of-two ring buffer must PASS.
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, sfarchv2.E_FileArch, &sfarchv2.FileArchOptions{
		Manifest: &sfarchv2.ArchitectureManifest{
			ArchId: "actor-mesh",
			Topology: &sfarchv2.TopologySpec{
				Name: "mesh",
				Channels: []*sfarchv2.ChannelSpec{
					{
						Id:           "a-to-b",
						Src:          &sfarchv2.EndpointRef{Cell: "mesh.v1.ActorA", Port: "out"},
						Dst:          &sfarchv2.EndpointRef{Cell: "mesh.v1.ActorB", Port: "in"},
						MessageType:  "mesh.v1.Msg",
						Interaction:  sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
						Backpressure: &sfarchv2.BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_SPSC, Capacity: 1024},
						Locality:     sfarchv2.LocalityMode_LOCALITY_MODE_MOVE_COMPUTE_TO_DATA,
					},
					{
						Id:          "b-to-a",
						Src:         &sfarchv2.EndpointRef{Cell: "mesh.v1.ActorB", Port: "out"},
						Dst:         &sfarchv2.EndpointRef{Cell: "mesh.v1.ActorA", Port: "in"},
						MessageType: "mesh.v1.Msg",
						Interaction: sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
						Combinator:  sfarchv2.CompositionCombinator_COMPOSITION_COMBINATOR_FEEDBACK,
						Locality:    sfarchv2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM,
					},
				},
			},
		},
	})
	mkCell := func(zone string) *descriptorpb.ServiceOptions {
		o := &descriptorpb.ServiceOptions{}
		proto.SetExtension(o, sfarchv2.E_Cell, &sfarchv2.CellOptions{
			Internal:    true,
			Concurrency: &sfarchv2.ConcurrencySpec{Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER},
			Deployment:  &sfarchv2.DeploymentSpec{Unit: "u1", LocalityZone: zone},
		})
		return o
	}
	validActor := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:        proto.String("mesh/v1/mesh.proto"),
				Package:     proto.String("mesh.v1"),
				Syntax:      proto.String("proto3"),
				Options:     fileOpts,
				MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Msg")}},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{Name: proto.String("ActorA"), Options: mkCell("rack-0")},
					{Name: proto.String("ActorB"), Options: mkCell("rack-0")},
				},
			},
		},
	}
	vs, err := CheckTopology(validActor, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("expected 0 violations for cyclic async Actor mesh, got %v", vs)
	}

	// 2. Invalid arch.v2 contracts: non-power-of-two ring buffer, zone mismatch, unknown endpoint/message/supervisor, bad sharded/CRDT cells.
	badFileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(badFileOpts, sfarchv2.E_FileArch, &sfarchv2.FileArchOptions{
		Manifest: &sfarchv2.ArchitectureManifest{
			ArchId: "bad",
			Topology: &sfarchv2.TopologySpec{
				Channels: []*sfarchv2.ChannelSpec{
					{
						Id:           "bad-ring",
						Src:          &sfarchv2.EndpointRef{Cell: "bad.v1.A"},
						Dst:          &sfarchv2.EndpointRef{Cell: "bad.v1.B"},
						MessageType:  "bad.v1.Missing",
						Interaction:  sfarchv2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
						Backpressure: &sfarchv2.BackpressureSpec{Kind: sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_MPSC, Capacity: 1000},
						Locality:     sfarchv2.LocalityMode_LOCALITY_MODE_MOVE_COMPUTE_TO_DATA,
					},
					{
						Id:  "bad-ep",
						Src: &sfarchv2.EndpointRef{Cell: "bad.v1.Ghost"},
						Dst: &sfarchv2.EndpointRef{Cell: "bad.v1.A"},
					},
				},
			},
		},
	})
	optA := &descriptorpb.ServiceOptions{}
	proto.SetExtension(optA, sfarchv2.E_Cell, &sfarchv2.CellOptions{
		Concurrency: &sfarchv2.ConcurrencySpec{Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, ShardCount: 4},
		Supervision: &sfarchv2.SupervisionSpec{SupervisorCell: "bad.v1.NoSup"},
		Deployment:  &sfarchv2.DeploymentSpec{LocalityZone: "zone-a"},
	})
	optB := &descriptorpb.ServiceOptions{}
	proto.SetExtension(optB, sfarchv2.E_Cell, &sfarchv2.CellOptions{
		State:       &sfarchv2.StateSpec{StateMessage: "bad.v1.PlainState"},
		Concurrency: &sfarchv2.ConcurrencySpec{Model: sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_CRDT_CONCURRENT},
		Deployment:  &sfarchv2.DeploymentSpec{LocalityZone: "zone-b"},
	})
	badFDS := &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{
			{
				Name:        proto.String("bad/v1/bad.proto"),
				Package:     proto.String("bad.v1"),
				Syntax:      proto.String("proto3"),
				Options:     badFileOpts,
				MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("PlainState")}},
				Service: []*descriptorpb.ServiceDescriptorProto{
					{Name: proto.String("A"), Options: optA},
					{Name: proto.String("B"), Options: optB},
				},
			},
		},
	}
	vs, err = CheckTopology(badFDS, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{
		"INVALID_RING_BUFFER_CAPACITY",
		"LOCALITY_ZONE_MISMATCH",
		"UNKNOWN_CHANNEL_ENDPOINT",
		"UNKNOWN_CHANNEL_MESSAGE",
		"UNKNOWN_SUPERVISOR",
		"INVALID_CELL_CONTRACT",
	} {
		if !hasCode(vs, code) {
			t.Errorf("expected violation %s, got %v", code, vs)
		}
	}
}
