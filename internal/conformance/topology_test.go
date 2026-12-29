package conformance

import (
	"encoding/json"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/plugin/sftopology"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestBehaviorTopologyRoundTrip(t *testing.T) {
	s := &descriptorpb.ServiceDescriptorProto{Name: proto.String("JobService"), Options: new(descriptorpb.ServiceOptions)}
	behavior := &v2.BehaviorSpec{
		States: []string{"ready", "done"}, Initial: "ready", Terminal: []string{"done"},
		Transitions: []*v2.TransitionSpec{{Source: "ready", Event: "finish", Target: "done"}},
	}
	proto.SetExtension(s.Options, v2.E_Cell, &v2.CellOptions{Behavior: behavior, Internal: true})
	file := &descriptorpb.FileDescriptorProto{Name: proto.String("job.proto"), Package: proto.String("job.v1"), Syntax: proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/job")}, Service: []*descriptorpb.ServiceDescriptorProto{s}}
	files := []*descriptorpb.FileDescriptorProto{file}
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{FileToGenerate: []string{"job.proto"}, ProtoFile: files})
	if err != nil {
		t.Fatal(err)
	}
	if err := sftopology.Generate(gen); err != nil {
		t.Fatal(err)
	}
	src, err := semantics.Read(&descriptorpb.FileDescriptorSet{File: files}, v2.TargetLanguage_TARGET_LANGUAGE_GO, nil)
	if err != nil {
		t.Fatal(err)
	}
	var graph sftopology.Graph
	for _, out := range gen.Response().File {
		if out.GetName() == "topology.json" {
			if err := json.Unmarshal([]byte(out.GetContent()), &graph); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := checkGraph(&graph, src); err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 1 || !proto.Equal(graph.Nodes[0].Behavior, behavior) {
		t.Fatal("lost behavior")
	}
	graph.Nodes[0].Behavior.Transitions[0].Event = "cancel"
	if err := checkGraph(&graph, src); err == nil || !strings.Contains(err.Error(), "behavior contract") {
		t.Fatalf("changed event accepted: %v", err)
	}
}
