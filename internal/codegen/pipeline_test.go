package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoLocalPipelineProjection(t *testing.T) {
	protoc, err := exec.LookPath("protoc")
	if err != nil {
		t.Skip("protoc not installed")
	}
	root := t.TempDir()
	out := filepath.Join(root, "pipeline.binpb")
	cmd := exec.CommandContext(t.Context(), protoc, "-I", "../../proto", "--include_imports", "--descriptor_set_out="+out, "sf/arch/v2/examples/pipeline.proto")
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("protoc failed: %v\n%s", err, log)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &fds); err != nil {
		t.Fatal(err)
	}
	// Use different input, intermediate and result types, including a nested
	// message and two distinct Go packages that both default to "v1".
	fds.File = append(fds.File, &descriptorpb.FileDescriptorProto{
		Name: proto.String("extra/v1/types.proto"), Package: proto.String("extra.v1"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{{Name: proto.String("Request")}}},
			{Name: proto.String("Report")},
		},
	})
	for _, fd := range fds.File {
		if fd.GetPackage() != "pipeline.v1" {
			continue
		}
		fd.Name = proto.String("pipeline/v1/pipeline.proto")
		for _, svc := range fd.Service {
			cell := proto.GetExtension(svc.Options, sfarchv2.E_Cell).(*sfarchv2.CellOptions)
			switch svc.GetName() {
			case "InspectService":
				cell.Ports[0].MessageType = "extra.v1.Outer.Request"
			case "PublishService":
				cell.Ports[1].MessageType = "extra.v1.Report"
			}
		}
	}
	opts := Options{GoOnly: true, GoModule: "example.org/pipe"}
	p, err := ParseDescriptors(opts, &fds)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(root, "internal/biz/arch_runtime_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`pipelinepb0 "example.org/pipe/api/extra/v1"`,
		`pipelinepb1 "example.org/pipe/api/pipeline/v1"`,
		"func NewInspectPipeline[", "func NewInspectLocalPipeline(",
		"step0 func(context.Context, *pipelinepb0.Outer_Request) (*pipelinepb1.BatchRef, error)",
		"step2 func(context.Context, *pipelinepb1.BatchRef) (*pipelinepb0.Report, error)",
		"newLocalPipeline(64, func(link0 pipelineLink[*pipelinepb0.Outer_Request, *pipelinepb0.Report]",
		"p.validate = validateWorkerMessage[*pipelinepb0.Outer_Request]",
		"pipelineNext(link0, 2, 32, checkedPipelineStep(\"pipeline.v1.InspectService\", step0))", "pipelineNext(link1, 4, 16, checkedPipelineStep(\"pipeline.v1.ComputeService\", step1))", "link2.finish(1, checkedPipelineStep(\"pipeline.v1.PublishService\", step2), done)",
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("missing %q", want)
		}
	}
	opts.DefaultLanguage = sfarchv2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	ts, err := ParseDescriptors(opts, &fds)
	if err != nil {
		t.Fatal(err)
	}
	if ts.NeedsStreams() || len(ts.PipelineImports) != 0 || len(ts.LocalPipelines) != 0 {
		t.Fatal("TypeScript-only architecture generated Go stages")
	}
}
