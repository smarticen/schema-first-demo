package sftopology

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestManifestOnlyTargetAndDiagramCollisions(t *testing.T) {
	file := func(name, pkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{
			Name: proto.String(name + ".proto"), Syntax: proto.String("proto3"), Package: proto.String(pkg),
			Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.org/" + name)},
			Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Reader")}, {Name: proto.String("Unused")}},
		}
	}
	a, b, manifest := file("first", "a.b_v1"), file("second", "a_b.v1"), file("main", "main.v1")
	manifest.Service = nil
	manifest.Dependency = []string{a.GetName(), b.GetName()}
	const from, to = "a.b_v1.Reader", "a_b.v1.Reader"
	link := &v2.ChannelSpec{
		Id: "call", Interaction: v2.InteractionKind_INTERACTION_KIND_SYNC_RPC,
		Src: &v2.EndpointRef{Cell: from, Port: "request"}, Dst: &v2.EndpointRef{Cell: to, Port: "receive"},
		Transport: v2.WireTransport_WIRE_TRANSPORT_GRPC,
	}
	proto.SetExtension(manifest.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Channels: []*v2.ChannelSpec{link}, Units: []*v2.DeploymentUnitSpec{
			{Id: "core-a", Cells: []string{from}}, {Id: "core_a", Cells: []string{to}},
		}},
	}})
	build := func() (*pluginpb.CodeGeneratorResponse, error) {
		gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
			FileToGenerate: []string{manifest.GetName()}, ProtoFile: []*descriptorpb.FileDescriptorProto{a, b, manifest},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := Generate(gen); err != nil {
			return nil, err
		}
		return gen.Response(), nil
	}
	response, err := build()
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, f := range response.File {
		files[f.GetName()] = f.GetContent()
	}
	var graph Graph
	if err := json.Unmarshal([]byte(files["topology.json"]), &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 2 || !slices.Equal(graph.TopologicalOrder, []string{to, from}) {
		t.Fatalf("unexpected projection: %+v", graph)
	}
	if !strings.Contains(files["topology.mmd"], "a_b_v1_reader -->|SYNC_RPC| a_b_v1_reader_2") ||
		!strings.Contains(files["topology.c4"], "unit_core_a.a_b_v1_reader -> unit_core_a_2.a_b_v1_reader_2") {
		t.Fatal("different nodes or units coalesced in a diagram")
	}
	slices.Reverse(manifest.Dependency)
	if other, err := build(); err != nil || !proto.Equal(response, other) {
		t.Fatalf("diagram depends on descriptor order: %v", err)
	}
	link.Dst.Cell = "missing.v1.Reader"
	if _, err := build(); err == nil || !strings.Contains(err.Error(), "UNKNOWN_CHANNEL_ENDPOINT") {
		t.Fatalf("expected a rejected dangling edge, got %v", err)
	}
}
