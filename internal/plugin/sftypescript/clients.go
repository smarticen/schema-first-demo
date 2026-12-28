package sftypescript

import (
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// ClientRequest applies the Buf plan's include_imports and exclude_types
// settings for a direct invocation of Protobuf-ES or Connect-Query. Retain
// message types in files that also declare private workers.
func (p *Plan) ClientRequest(includeImports bool) *pluginpb.CodeGeneratorRequest {
	req := &pluginpb.CodeGeneratorRequest{Parameter: proto.String("target=ts,import_extension=js")}
	for _, f := range p.gen.Files {
		file := f.Proto
		if f.Generate || (includeImports && !strings.HasPrefix(modulePath(f.Desc), "@bufbuild/protobuf/wkt")) {
			req.FileToGenerate = append(req.FileToGenerate, file.GetName())
		}
		req.ProtoFile = append(req.ProtoFile, p.Services.clientFile(file))
	}
	return req
}

func (p ServicePlan) clientFile(file *descriptorpb.FileDescriptorProto) *descriptorpb.FileDescriptorProto {
	if len(p.Excluded) == 0 || len(file.Service) == 0 {
		return file
	}
	pkg := protoreflect.FullName(file.GetPackage())
	out := proto.CloneOf(file)
	out.Service = out.Service[:0]
	indices := make(map[int32]int32)
	for i, svc := range file.Service {
		name := pkg.Append(protoreflect.Name(svc.GetName()))
		if _, excluded := slices.BinarySearch(p.Excluded, string(name)); excluded {
			continue
		}
		indices[int32(i)] = int32(len(out.Service))
		out.Service = append(out.Service, svc)
	}
	if info := out.SourceCodeInfo; info != nil {
		// SourceCodeInfo paths start with field 6 for a service, then its
		// ordinal. Re-associate comments with the surviving declarations.
		info.Location = slices.DeleteFunc(info.Location, func(loc *descriptorpb.SourceCodeInfo_Location) bool {
			if len(loc.Path) < 2 || loc.Path[0] != 6 {
				return false
			}
			next, keep := indices[loc.Path[1]]
			loc.Path[1] = next
			return !keep
		})
	}
	return out
}
