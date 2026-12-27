package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestNodeComposesOnlyCompleteLocalPipelines(t *testing.T) {
	const bounded = v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK
	const async = v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE
	request := workerRequest(t, v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE,
		&v2.BackpressureSpec{Kind: bounded, Capacity: 5}).Request
	file := request.ProtoFile[0]
	head := file.Service[0]
	first := proto.GetExtension(head.Options, v2.E_Cell).(*v2.CellOptions)
	first.Ports = append(first.Ports, &v2.PortDeclaration{
		PortName: "out", Direction: v2.PortDirection_PORT_DIRECTION_OUT,
		MessageType: first.Ports[0].MessageType, Interaction: async,
	})
	tail := proto.Clone(head).(*descriptorpb.ServiceDescriptorProto)
	tail.Name = proto.String("ConvertService")
	last := proto.GetExtension(tail.Options, v2.E_Cell).(*v2.CellOptions)
	last.Ports[0].Backpressure = nil
	last.Ports[1].MessageType = "mesh.v1.State"
	last.Concurrency.Parallelism = 2
	last.State.AccessMode = v2.StateAccessMode_STATE_ACCESS_MODE_SHARED_READ_VIEW
	file.Service = []*descriptorpb.ServiceDescriptorProto{tail, head}
	link := &v2.ChannelSpec{
		Id: "ref", Interaction: async,
		Src:          &v2.EndpointRef{Cell: "mesh.v1.WorkerService", Port: "out"},
		Dst:          &v2.EndpointRef{Cell: "mesh.v1.ConvertService", Port: "inbox"},
		Combinator:   v2.CompositionCombinator_COMPOSITION_COMBINATOR_PIPELINE,
		Transport:    v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT,
		Backpressure: &v2.BackpressureSpec{Kind: bounded, Capacity: 7},
	}
	proto.SetExtension(file.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Channels: []*v2.ChannelSpec{link}},
	}})
	render := func() map[string]string {
		t.Helper()
		gen, err := (protogen.Options{}).New(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := generate(gen, "", true); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		for _, file := range gen.Response().File {
			files[file.GetName()] = file.GetContent()
		}
		return files
	}
	files := render()
	if warnings := files["__sf_node/warnings.txt"]; warnings != "" {
		t.Fatal(warnings)
	}
	for path, parts := range map[string][]string{
		"gen/cells.ts": {"Event_CommandSchema as command0", "StateSchema as output1",
			"capacity: 5, parallelism: 3", "capacity: 7, parallelism: 2",
			"handle0, step1", "handle1, pipelineOutput(output1)", `"mesh.v1.WorkerService": { send:`},
		"cells/mesh.v1.WorkerService.ts":  {"Promise<Output>", "return command;"},
		"cells/mesh.v1.ConvertService.ts": {"Promise<Output>", "Code.Unimplemented"},
	} {
		for _, part := range parts {
			if !strings.Contains(files["__sf_node/"+path], part) {
				t.Errorf("%s: missing %q", path, part)
			}
		}
	}
	if strings.Contains(files["__sf_node/gen/cells.ts"], `"mesh.v1.ConvertService": { send:`) ||
		strings.Contains(files["sdk.ts"], "mesh.v1.") {
		t.Fatal("an internal pipeline stage escaped into a public registry")
	}
	link.Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY
	files = render()
	if files["__sf_node/warnings.txt"] == "" || files["__sf_node/gen/cells.ts"] != "" {
		t.Fatal("unsupported delivery silently became executable")
	}
}
