package sftypescript

import (
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfgo"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestViewProvidersFollowGenerationRoots(t *testing.T) {
	req := inventoryPlugin(t, nil, []string{"stock"}).Request
	reads := req.ProtoFile[0]
	svc := reads.Service[0]
	writes := &pb.FileDescriptorProto{
		Name: proto.String("writes.proto"), Syntax: reads.Syntax, Package: reads.Package,
		Dependency: []string{reads.GetName()}, Options: proto.CloneOf(reads.Options),
		Service: []*pb.ServiceDescriptorProto{{Name: proto.String("Writes"), Method: svc.Method[:1]}},
	}
	svc.Method = svc.Method[1:]
	// The manifest brings the imported query into the graph for validation,
	// even when only the command is an SDK input.
	proto.SetExtension(writes.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Units: []*v2.DeploymentUnitSpec{{Id: "reader", Cells: []string{"store.v1.Inventory"}}}},
	}})
	set := &pb.FileDescriptorSet{File: []*pb.FileDescriptorProto{reads, writes}}
	for _, includeReader := range []bool{false, true} {
		opts := codegen.Options{GoModule: "example.org/store", DB: "none", Connect: true,
			IncludeFile: func(name string) bool { return includeReader || name == writes.GetName() }}
		plan, err := sfgo.Prepare(opts, set)
		if err != nil {
			t.Fatal(err)
		}
		gen, err := opts.NewPlugin(set)
		if err != nil {
			t.Fatal(err)
		}
		caps := backend.Lookup(backend.FullStack).Capabilities(plan.Arch)
		want := backend.Unsupported
		if includeReader {
			want = backend.Generated
		}
		if !slices.ContainsFunc(caps, func(c backend.Capability) bool { return c.Feature == "invalidates" && c.Support == want }) {
			t.Fatalf("reader=%t capabilities: %v", includeReader, caps)
		}
		lint, server, sdk := plan.CheckBindings(t.TempDir()), plan.ValidateGeneration(), Generate(gen, "")
		if includeReader {
			if lint != nil || server != nil || sdk != nil || !slices.ContainsFunc(gen.Response().File, func(f *pluginpb.CodeGeneratorResponse_File) bool {
				return f.GetName() == "views.ts" && strings.Contains(f.GetContent(), "/store.v1.Writes/Update")
			}) {
				t.Fatalf("reader included: %v, %v, %v", lint, server, sdk)
			}
		} else if lint == nil || server == nil || sdk == nil || lint.Error() != server.Error() || lint.Error() != sdk.Error() ||
			!strings.Contains(lint.Error(), "outside the generated SDK") || len(gen.Response().File) != 0 {
			t.Fatalf("reader omitted: %v, %v, %v", lint, server, sdk)
		}
	}
}
