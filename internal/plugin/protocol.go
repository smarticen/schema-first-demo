// Package plugin shares protoc integration across the built-in generators.
package plugin

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// RunPortable uses the standard protogen descriptor and response machinery.
// Unlike Options.Run, it can supply import mappings *before* Options.New, so
// schemas targeting other languages don't need dummy Go package annotations.
func RunPortable(options protogen.Options, generate func(*protogen.Plugin) error) error {
	return runPlugin(options, generate, true)
}

// RunGo preserves protogen's requirement for real Go package mappings while
// sharing the same diagnostics for foreign option declarations as RunPortable.
func RunGo(options protogen.Options, generate func(*protogen.Plugin) error) error {
	return runPlugin(options, generate, false)
}

func runPlugin(options protogen.Options, generate func(*protogen.Plugin) error, portable bool) error {
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	req := new(pluginpb.CodeGeneratorRequest)
	if err := proto.Unmarshal(in, req); err != nil {
		// A foreign extension can reuse a registered number with a different
		// wire format. Recover only the envelope to report the declaration
		// conflict through protoc. Never generate from undecoded options.
		decodeErr := fmt.Errorf("decode CodeGeneratorRequest: %w", err)
		bare := proto.UnmarshalOptions{Resolver: new(protoregistry.Types)}
		if bare.Unmarshal(in, req) != nil || len(req.FileToGenerate) == 0 {
			return decodeErr
		}
		generate = func(gen *protogen.Plugin) error {
			if err := ValidateSchemas(gen); err != nil {
				return err
			}
			return decodeErr
		}
	}
	if portable {
		supplyImports(req)
	}
	out, err := proto.Marshal(pluginResponse(req, options, generate))
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(out)
	return err
}

func supplyImports(req *pluginpb.CodeGeneratorRequest) {
	var module string
	params := strings.Split(req.GetParameter(), ",")
	for _, opt := range params {
		if value, ok := strings.CutPrefix(opt, "go_module="); ok {
			module = value
		}
	}
	missing := codegen.MissingGoPackages(module, req.ProtoFile, params)
	// The request is private to this invocation. Populate only missing file
	// options, without interpolating potentially arbitrary paths into flags.
	for _, file := range req.ProtoFile {
		if path, ok := missing[file.GetName()]; ok {
			if file.Options == nil {
				file.Options = &descriptorpb.FileOptions{}
			}
			file.Options.GoPackage = proto.String(path)
		}
	}
}

func pluginResponse(req *pluginpb.CodeGeneratorRequest, options protogen.Options, generate func(*protogen.Plugin) error) *pluginpb.CodeGeneratorResponse {
	// Keep dependency order intact. Only independent roots may be reordered.
	slices.Sort(req.FileToGenerate)
	if set := options.ParamFunc; set != nil {
		options.ParamFunc = func(name, value string) error {
			if err := set(name, value); err != nil {
				return fmt.Errorf("plugin option %q: %w", name, err)
			}
			return nil
		}
	}
	gen, err := options.New(req)
	if err != nil {
		return &pluginpb.CodeGeneratorResponse{
			Error:             proto.String(err.Error()),
			SupportedFeatures: proto.Uint64(uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)),
		}
	}
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
	if len(req.FileToGenerate) != 0 {
		if err := generate(gen); err != nil {
			gen.Error(err)
		}
	}
	return gen.Response()
}
