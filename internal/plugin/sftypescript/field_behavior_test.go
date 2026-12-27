package sftypescript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/conformance"
	"schema-first-demo/internal/semantics"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestFieldBehaviorBindings(t *testing.T) {
	for _, split := range []bool{false, true} {
		req := workerRequest(t, v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE, nil).Request
		file := req.ProtoFile[0]
		cell := proto.GetExtension(file.Service[0].Options, v2.E_Cell).(*v2.CellOptions)
		cell.Deployment = nil
		key := file.MessageType[1].NestedType[0].Field[0]
		key.Options = new(descriptorpb.FieldOptions)
		proto.SetExtension(key.Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
		behavior := protodesc.ToFileDescriptorProto(annotations.File_google_api_field_behavior_proto)
		arch := protodesc.ToFileDescriptorProto(v2.File_sf_arch_v2_arch_proto)
		req.ProtoFile = []*descriptorpb.FileDescriptorProto{protodesc.ToFileDescriptorProto(descriptorpb.File_google_protobuf_descriptor_proto), arch}
		imports := []string{`import { field_behavior, FieldBehavior } from "../../src/gen/google/api/field_behavior_pb.js";`}
		if split {
			enums := proto.CloneOf(behavior)
			enums.Name, enums.Extension = proto.String("shared/types.proto"), nil
			behavior.Name, behavior.EnumType = proto.String("shared/annotations.proto"), nil
			behavior.Dependency = append(behavior.Dependency, enums.GetName())
			req.ProtoFile = append(req.ProtoFile, enums)
			imports = []string{`import { field_behavior } from "../../src/gen/shared/annotations_pb.js";`, `import { FieldBehavior } from "../../src/gen/shared/types_pb.js";`}
		}
		file.Dependency = []string{arch.GetName(), behavior.GetName()}
		req.ProtoFile = append(req.ProtoFile, behavior, file)
		fds := &descriptorpb.FileDescriptorSet{File: req.ProtoFile}
		include := func(path string) bool { return path == file.GetName() }
		opts := codegen.Options{GoOnly: true, IncludeFile: include}
		project, err := codegen.ParseDescriptors(opts, fds)
		if err != nil {
			t.Fatal(err)
		}
		runtime, err := codegen.RenderTemplate("", "arch_runtime.go.tmpl", project)
		if err != nil || !strings.Contains(string(runtime), "fieldbehavior.ValidateRequiredFields(msg)") {
			t.Fatalf("%s: lost Go worker validator: %v", behavior.GetName(), err)
		}
		mapping := "M" + behavior.GetName() + "="
		opts.GoMappings = []string{mapping + "example.org/second/binding"}
		if _, err := codegen.ParseDescriptors(opts, fds); err == nil || !strings.Contains(err.Error(), mapping) {
			t.Fatalf("duplicate Go registration: %v", err)
		}
		opts.GoMappings = append(opts.GoMappings, mapping+"google.golang.org/genproto/googleapis/api/annotations")
		if _, err := codegen.ParseDescriptors(opts, fds); err != nil {
			t.Fatalf("explicit Go binding: %v", err)
		}

		gen, err := (protogen.Options{}).New(proto.CloneOf(req))
		if err != nil {
			t.Fatal(err)
		}
		if err := generate(gen, "", true); err != nil {
			t.Fatal(err)
		}
		web := t.TempDir()
		dst := filepath.Join(web, "server", "gen")
		if err := os.MkdirAll(dst, 0755); err != nil {
			t.Fatal(err)
		}
		for _, out := range gen.Response().File {
			name := filepath.Base(out.GetName())
			if name == "validation.ts" {
				for _, part := range imports {
					if !strings.Contains(out.GetContent(), part) {
						t.Errorf("missing %s", part)
					}
				}
			}
			if name == "validation.ts" || name == "cell_runtime.ts" {
				if err := os.WriteFile(filepath.Join(dst, name), []byte(out.GetContent()), 0644); err != nil {
					t.Fatal(err)
				}
			}
		}
		src, err := semantics.Read(fds, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, include)
		if err != nil {
			t.Fatal(err)
		}
		if err := conformance.NodeRuntime(web, src, true); err != nil {
			t.Fatal(err)
		}
	}
}
