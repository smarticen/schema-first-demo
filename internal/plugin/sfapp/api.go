package sfapp

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfcrud"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Model paths are explicit: a google.api.resource annotation on an existing
// RPC response must never cause a second service to be generated.
func splitInputs(roots, paths []string) (models, api []string, err error) {
	matched := make([]bool, len(paths))
	for _, name := range roots {
		if !validName(name) {
			return nil, nil, fmt.Errorf("invalid input path %q", name)
		}
		model := false
		for i, dir := range paths {
			if dir == "." || name == dir || strings.HasPrefix(name, dir+"/") {
				matched[i], model = true, true
			}
		}
		if model {
			models = append(models, name)
		} else {
			api = append(api, name)
		}
	}
	for i, ok := range matched {
		if !ok {
			return nil, nil, fmt.Errorf("model=%s did not match a FileToGenerate input", paths[i])
		}
	}
	return models, api, nil
}

type contracts struct {
	set     *descriptorpb.FileDescriptorSet
	inputs  []string
	sources map[string]string
}

func prepareAPI(gen *protogen.Plugin, cfg Config) (*contracts, error) {
	models, inputs, err := splitInputs(gen.Request.FileToGenerate, cfg.Models)
	if err != nil {
		return nil, err
	}
	sources := map[string]string{}
	if len(models) != 0 {
		// The authoring and generated modules can use the same import
		// path. An explicit API must not depend on a declaration we replace.
		for _, file := range gen.Request.ProtoFile {
			if slices.Contains(models, file.GetName()) {
				continue
			}
			for _, dep := range file.Dependency {
				if slices.Contains(models, dep) {
					return nil, fmt.Errorf("%s imports authoring model %q, move shared declarations to a separate API file", file.GetName(), dep)
				}
			}
		}
		// Keep the request's import mappings, including M options for
		// application-defined extensions that are dependencies only.
		req := proto.CloneOf(gen.Request)
		req.FileToGenerate = models
		model, err := (protogen.Options{}).New(req)
		if err != nil {
			return nil, err
		}
		if err := sfcrud.Generate(model, cfg.TemplateDir); err != nil {
			return nil, err
		}
		resp := model.Response()
		if resp.GetError() != "" {
			return nil, fmt.Errorf("CRUD: %s", resp.GetError())
		}
		for _, f := range resp.File {
			name := f.GetName()
			if (gen.FilesByPath[name] != nil && !slices.Contains(models, name)) || sources[name] != "" {
				return nil, fmt.Errorf("generated CRUD path %s conflicts with an input or import", name)
			}
			sources[name] = f.GetContent()
			inputs = append(inputs, name)
		}
	}
	slices.Sort(inputs)
	if len(inputs) == 0 {
		return nil, fmt.Errorf("no application contracts")
	}
	var api *descriptorpb.FileDescriptorSet
	if len(models) == 0 {
		api = &descriptorpb.FileDescriptorSet{File: proto.CloneOf(gen.Request).ProtoFile}
	} else {
		api, err = linkAPI(sources, inputs, gen.Request.ProtoFile)
		if err != nil {
			return nil, err
		}
	}
	// Bind locally owned declarations to the new project while preserving
	// upstream import paths (annotations, Protovalidate, Kratos and WKTs).
	missing := codegen.MissingGoPackages(cfg.GoModule, api.File, nil)
	for _, f := range api.File {
		name := f.GetName()
		if !validName(name) {
			return nil, fmt.Errorf("invalid descriptor path %q", name)
		}
		if f.Options == nil {
			f.Options = new(descriptorpb.FileOptions)
		}
		pkg := f.Options.GetGoPackage()
		if pkg == "" {
			pkg = missing[name]
		}
		switch name {
		case "errors/errors.proto":
			pkg = "github.com/go-kratos/kratos/v3/errors;errors"
		case "sf/v1/options.proto":
			pkg = cfg.GoModule + "/api/sf/v1;sfv1"
		case "sf/arch/v2/arch.proto":
			pkg = cfg.GoModule + "/api/sf/arch/v2;sfarchv2"
		default:
			imp, alias, _ := strings.Cut(pkg, ";")
			if slices.Contains(inputs, name) || imp == "generated.local/api" || strings.HasPrefix(imp, "generated.local/api/") {
				pkg = path.Join(cfg.GoModule, "api", path.Dir(name))
				if alias != "" {
					pkg += ";" + alias
				}
			}
		}
		f.Options.GoPackage = proto.String(pkg)
	}
	return &contracts{set: api, inputs: inputs, sources: sources}, nil
}
