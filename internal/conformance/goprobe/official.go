package goprobe

import (
	"bytes"
	"context"
	"fmt"
	gobuild "go/build"
	"go/build/constraint"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// CheckOfficial compares the executable Go bindings to the official plugins'
// in-memory responses. Reflection alone cannot detect edits to tags, getters,
// generated clients or the mapping between Go structs and raw descriptors.
func CheckOfficial(ctx context.Context, root string, fds *descriptorpb.FileDescriptorSet, opts codegen.Options) error {
	inputs, mappings := opts.DescriptorInputs(fds)
	req := &pluginpb.CodeGeneratorRequest{
		ProtoFile: fds.GetFile(), FileToGenerate: inputs,
		Parameter: proto.String(strings.Join(append([]string{"paths=source_relative"}, mappings...), ",")),
	}
	gen, err := (protogen.Options{}).New(proto.CloneOf(req))
	if err != nil {
		return fmt.Errorf("resolve Go bindings: %w", err)
	}
	data, err := proto.MarshalOptions{Deterministic: true}.Marshal(req)
	if err != nil {
		return err
	}
	project, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = project.Close() }()
	plugins := []string{"protoc-gen-go", "protoc-gen-go-grpc"}
	if slices.ContainsFunc(gen.Files, needsHTTPBinding) {
		plugins = append(plugins, "protoc-gen-go-http")
	}
	for _, plugin := range plugins {
		files, err := officialFiles(ctx, plugin, data)
		if err != nil {
			return err
		}
		if err := checkCoverage(plugin, gen, files); err != nil {
			return err
		}
		for _, file := range files {
			rel, err := filepath.Localize(file.GetName())
			if err != nil || !strings.HasSuffix(rel, ".pb.go") || file.GetInsertionPoint() != "" {
				return fmt.Errorf("unexpected %s output path %q", plugin, file.GetName())
			}
			name := filepath.Join("api", rel)
			actual, err := project.ReadFile(name)
			if err != nil {
				return fmt.Errorf("%s binding: %w", plugin, err)
			}
			if line := bindingDifference([]byte(file.GetContent()), actual); line != 0 {
				return fmt.Errorf("%s:%d: generated Go binding differs from %s (check the plugin version and source-relative options)", name, line, plugin)
			}
		}
	}
	return checkAdapters(project, gen, opts)
}

// The Kratos plugin defaults to omitempty. Only files containing a
// google.api.http binding have an HTTP client and request decoder to check.
func needsHTTPBinding(f *protogen.File) bool {
	if f.Generate {
		for _, s := range f.Services {
			for _, m := range s.Methods {
				if proto.HasExtension(m.Desc.Options(), annotations.E_Http) {
					return true
				}
			}
		}
	}
	return false
}

// An empty response is valid Protobuf. Use protogen's own path projection
// to require every requested binding, even if the executable silently failed.
func checkCoverage(plugin string, gen *protogen.Plugin, files []*pluginpb.CodeGeneratorResponse_File) error {
	produced := make(map[string]bool, len(files))
	for _, file := range files {
		name := file.GetName()
		if produced[name] || strings.TrimSpace(file.GetContent()) == "" {
			return fmt.Errorf("empty or duplicate %s output %q", plugin, name)
		}
		produced[name] = true
	}
	for _, f := range gen.Files {
		if !f.Generate {
			continue
		}
		base := f.GeneratedFilenamePrefix
		switch plugin {
		case "protoc-gen-go-grpc":
			if len(f.Services) == 0 {
				continue
			}
			base += "_grpc"
		case "protoc-gen-go-http":
			if !needsHTTPBinding(f) {
				continue
			}
			base += "_http"
		}
		if !produced[base+".pb.go"] {
			return fmt.Errorf("%s did not produce required binding %s.pb.go", plugin, base)
		}
	}
	return nil
}

// Mirror the sf tool lookup without loading any executable named by the
// project or writing a command-line request into its working directory.
func officialFiles(ctx context.Context, name string, request []byte) ([]*pluginpb.CodeGeneratorResponse_File, error) {
	exe, _ := os.Executable()
	bin := os.Getenv("GOBIN")
	if bin == "" {
		bin = filepath.Join(gobuild.Default.GOPATH, "bin")
	}
	command := name
	for _, dir := range []string{filepath.Dir(exe), bin} {
		if path, err := exec.LookPath(filepath.Join(dir, name)); filepath.IsAbs(dir) && err == nil {
			command = path
			break
		}
	}
	cmd := exec.CommandContext(ctx, command)
	cmd.Dir = os.TempDir()
	cmd.Stdin = bytes.NewReader(request)
	raw, err := output(cmd, name)
	if err != nil {
		return nil, fmt.Errorf("run official %s: %w", name, err)
	}
	var response pluginpb.CodeGeneratorResponse
	if err = proto.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	if response.GetError() != "" {
		return nil, fmt.Errorf("%s: %s", name, response.GetError())
	}
	return response.File, nil
}

// Compare lexical tokens rather than whitespace, version headers or ordinary
// documentation. The scanner preserves inserted semicolons and quoted values.
// Keep build constraints and compiler directives because they change the build.
func bindingDifference(want, got []byte) int {
	scan := func(src []byte) func() (int, token.Token, string) {
		file := token.NewFileSet().AddFile("binding.go", -1, len(src))
		var s scanner.Scanner
		s.Init(file, src, func(token.Position, string) {}, scanner.ScanComments)
		return func() (int, token.Token, string) {
			for {
				pos, tok, lit := s.Scan()
				if s.ErrorCount != 0 {
					return file.Line(pos), token.ILLEGAL, lit
				}
				if tok == token.COMMENT && !strings.HasPrefix(lit, "//go:") && !constraint.IsPlusBuild(lit) && !strings.HasPrefix(lit, "//line ") && !strings.HasPrefix(lit, "/*line ") {
					continue
				}
				return file.PositionFor(pos, false).Line, tok, lit
			}
		}
	}
	expected, actual := scan(want), scan(got)
	for {
		_, a, x := expected()
		line, b, y := actual()
		if a != b || x != y || a == token.ILLEGAL {
			return line
		}
		if a == token.EOF {
			return 0
		}
	}
}
