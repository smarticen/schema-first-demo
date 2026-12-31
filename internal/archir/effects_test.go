package archir

import (
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
)

func TestNeedsUsesActualMethodDescriptors(t *testing.T) {
	for _, variant := range []string{"direct", "writer", "images", "unknown", "method", "malformed", "duplicate", "public", "stream", "remote", "node", "event", "empty", "self", "auth", "idempotency", "transaction", "emits", "delivery", "backpressure", "shared"} {
		t.Run(variant, func(t *testing.T) {
			files := operationFixture(&v2.PortOptions{})
			consumer := files.File[0].Service[0]
			target := files.File[1].Service[0]
			consumer.Method = nil
			target.Method = target.Method[:1]
			call := target.Method[0]
			port := &v2.PortOptions{}
			needs := &v2.EffectRequirements{Rpc: []string{"shop.Reads.List"}}
			use := &v2.CellOptions{Needs: needs}
			impl := &v2.CellOptions{Internal: true}
			valid := false
			switch variant {
			case "direct":
				port.Policy = &v2.PolicySpec{TimeoutMs: 1000}
				port.Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE
				valid = true
			case "delivery":
				port.Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_EXACTLY_ONCE
			case "backpressure":
				port.Backpressure = &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 1}
			case "shared":
				port.Locality = v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM
			case "auth":
				port.Policy = &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Permissions: []string{"read"}}}
			case "idempotency":
				port.Policy = &v2.PolicySpec{Idempotent: true}
			case "transaction":
				port.Policy = &v2.PolicySpec{Transaction: "atomic"}
			case "emits":
				port.EmitsEvents = []string{"changed"}
			case "images":
				needs.Rpc, needs.Embeddings, valid = nil, true, true
			case "writer", "event":
				port.Interaction = v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE
				port.Backpressure = &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 8}
				if variant == "writer" {
					valid = true
					impl.State = &v2.StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_APPEND_ONLY_LOG}
					impl.Concurrency = &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER}
				}
			case "unknown":
				needs.Rpc[0] = "shop.Credits.List"
			case "method":
				needs.Rpc[0] = "shop.Reads.Write"
			case "malformed":
				needs.Rpc[0] = "shop.Reads.List()"
			case "duplicate":
				needs.Rpc = append(needs.Rpc, needs.Rpc[0])
			case "public":
				impl.Internal = false
			case "stream":
				call.ServerStreaming = proto.Bool(true)
			case "remote":
				impl.Deployment = &v2.DeploymentSpec{Unit: "other"}
			case "node":
				use.Deployment = &v2.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, Unit: "client"}
			case "empty":
				needs.Rpc = nil
			case "self":
				needs.Rpc[0] = "shop.Catalog.List"
			}
			proto.SetExtension(call.Options, v2.E_Port, port)
			consumer.Options, target.Options = &pb.ServiceOptions{}, &pb.ServiceOptions{}
			proto.SetExtension(consumer.Options, v2.E_Cell, use)
			proto.SetExtension(target.Options, v2.E_Cell, impl)
			arch, err := Build(files)
			if !valid {
				if err == nil || !strings.Contains(err.Error(), "needs") {
					t.Fatalf("expected needs error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(arch.CellByFullName["shop.Catalog"].DependsOn, "shop.Reads"); got != !needs.Embeddings {
				t.Fatal("incorrect inferred service dependency")
			}
			if !needs.Embeddings {
				if len(arch.Channels) != 1 || arch.Channels[0].Delivery != v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE ||
					arch.Channels[0].Backpressure != convertBackpressure(port.GetBackpressure()) {
					t.Fatalf("inferred channel disagrees with handler: %+v", arch.Channels)
				}
			}
		})
	}
}

func TestDirectEffectChecksExplicitChannel(t *testing.T) {
	files := operationFixture(&v2.PortOptions{})
	user, target := files.File[0].Service[0], files.File[1].Service[0]
	user.Method, target.Method = nil, target.Method[:1]
	target.Method[0].Options = nil // The fixture's public view is not an internal handler.
	user.Options, target.Options = &pb.ServiceOptions{}, &pb.ServiceOptions{}
	proto.SetExtension(user.Options, v2.E_Cell, &v2.CellOptions{Needs: &v2.EffectRequirements{Rpc: []string{"shop.Reads.List"}}})
	proto.SetExtension(target.Options, v2.E_Cell, &v2.CellOptions{Internal: true})
	ch := &v2.ChannelSpec{
		Id: "lookup", Src: &v2.EndpointRef{Cell: "shop.Catalog", Port: "read"},
		Dst:         &v2.EndpointRef{Cell: "shop.Reads", Port: "List"},
		Interaction: v2.InteractionKind_INTERACTION_KIND_SYNC_RPC,
		Transport:   v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT,
	}
	files.File[0].Options = &pb.FileOptions{}
	proto.SetExtension(files.File[0].Options, v2.E_FileArch, &v2.FileArchOptions{
		Manifest: &v2.ArchitectureManifest{Topology: &v2.TopologySpec{Channels: []*v2.ChannelSpec{ch}}},
	})
	if _, err := Build(files); err != nil {
		t.Fatal(err)
	}
	ch.Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_LEAST_ONCE
	if _, err := Build(files); err == nil || !strings.Contains(err.Error(), "lookup") {
		t.Fatalf("accepted unsupported delivery: %v", err)
	}
}
