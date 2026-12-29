package tsprobe

import (
	"context"
	"fmt"
	"slices"
	"strings"

	scripts "schema-first-demo/tools/tsprobe"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Re-run the installed Protobuf-ES generator on the descriptors observed in
// the JS modules. They have already been compared to the source, including
// the exact public service projection. Well-known types are supplied by the
// runtime and have no generated module, so include them only as dependencies.
func checkDeclarations(ctx context.Context, web string, fds *descriptorpb.FileDescriptorSet, observed []*descriptorpb.FileDescriptorProto, builtins []string, mode string) error {
	files := make(map[string]*descriptorpb.FileDescriptorProto)
	for _, f := range fds.GetFile() {
		files[f.GetName()] = f
	}
	req := &pluginpb.CodeGeneratorRequest{Parameter: proto.String("target=ts,import_extension=js")}
	expected := make(map[string]bool)
	for _, f := range observed {
		files[f.GetName()] = f
		if slices.Contains(builtins, f.GetName()) {
			continue
		}
		req.FileToGenerate = append(req.FileToGenerate, f.GetName())
		expected[strings.TrimSuffix(f.GetName(), ".proto")+"_pb.ts"] = true
	}

	// CodeGeneratorRequest requires dependency-first order.
	var add func(string)
	add = func(name string) {
		if file := files[name]; file != nil {
			delete(files, name)
			for _, dep := range file.Dependency {
				add(dep)
			}
			req.ProtoFile = append(req.ProtoFile, file)
		}
	}
	for _, name := range req.FileToGenerate {
		add(name)
	}
	input, err := proto.Marshal(req)
	if err != nil {
		return err
	}
	plugin := []string{"node_modules/@bufbuild/protoc-gen-es/bin/protoc-gen-es"}
	if mode == "sdk" {
		// Resolve from the application like the other TypeScript dependencies.
		plugin = []string{"--input-type=module", "-e", `import "@bufbuild/protoc-gen-es/bin/protoc-gen-es"`}
	}
	out, err := runNode(ctx, web, input, plugin...)
	if err != nil {
		return fmt.Errorf("run protoc-gen-es: %w", err)
	}
	var resp pluginpb.CodeGeneratorResponse
	if err := proto.Unmarshal(out, &resp); err != nil {
		return fmt.Errorf("decode protoc-gen-es response: %w", err)
	}
	if resp.GetError() != "" {
		return fmt.Errorf("protoc-gen-es: %s", resp.GetError())
	}
	for _, file := range resp.File {
		if !expected[file.GetName()] {
			return fmt.Errorf("unexpected protoc-gen-es output %q", file.GetName())
		}
		delete(expected, file.GetName())
	}
	for path := range expected {
		return fmt.Errorf("missing protoc-gen-es output %q", path)
	}
	_, err = runNode(ctx, web, out, "--input-type=module", "-e", scripts.Declarations, mode)
	return err
}
