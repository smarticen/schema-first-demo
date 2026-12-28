package sfapp

import (
	"context"
	"fmt"
	"strings"

	// Resource contracts can introduce standard imports that are absent from
	// the authoring request. Use the linked, versioned upstream descriptors.
	_ "buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"github.com/bufbuild/protocompile"
	"github.com/bufbuild/protocompile/protoutil"
	_ "google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

func compileProtos(sources map[string]string, roots []string) (*descriptorpb.FileDescriptorSet, error) {
	return linkAPI(sources, roots, nil)
}

// No source tree is assumed. Resolve generated contracts against the exact
// inputs transmitted by Buf, falling back to bundled imports for new options.
func linkAPI(sources map[string]string, roots []string, files []*descriptorpb.FileDescriptorProto) (*descriptorpb.FileDescriptorSet, error) {
	existing := make(map[string]*descriptorpb.FileDescriptorProto, len(files))
	for _, file := range files {
		existing[file.GetName()] = file
	}
	resolver := protocompile.ResolverFunc(func(name string) (protocompile.SearchResult, error) {
		if text, ok := sources[name]; ok {
			return protocompile.SearchResult{Source: strings.NewReader(text)}, nil
		}
		if f := existing[name]; f != nil {
			return protocompile.SearchResult{Proto: proto.CloneOf(f)}, nil
		}
		fd, err := protoregistry.GlobalFiles.FindFileByPath(name)
		if err != nil {
			return protocompile.SearchResult{}, err
		}
		// Link imports once. A pre-linked descriptor would carry a second
		// copy of descriptor.proto when the request also supplies one.
		return protocompile.SearchResult{Proto: protoutil.ProtoFromFileDescriptor(fd)}, nil
	})
	compiler := protocompile.Compiler{
		Resolver:       protocompile.WithStandardImports(resolver),
		SourceInfoMode: protocompile.SourceInfoStandard,
	}
	linked, err := compiler.Compile(context.Background(), roots...)
	if err != nil {
		return nil, fmt.Errorf("link generated API: %w", err)
	}
	// protoc sends dependencies first. Limit the request to the transitive
	// closure of the new API so authoring messages never become duplicate DTOs.
	out := new(descriptorpb.FileDescriptorSet)
	seen := map[string]bool{}
	var add func(protoreflect.FileDescriptor)
	add = func(fd protoreflect.FileDescriptor) {
		if seen[fd.Path()] {
			return
		}
		seen[fd.Path()] = true
		for i := range fd.Imports().Len() {
			add(fd.Imports().Get(i).FileDescriptor)
		}
		out.File = append(out.File, protoutil.ProtoFromFileDescriptor(fd))
	}
	for _, file := range linked {
		add(file)
	}
	// Rehydrate dynamic extensions through the same wire boundary as protoc.
	// Compiler-owned descriptor protos must also stay immutable.
	wire, err := proto.MarshalOptions{Deterministic: true}.Marshal(out)
	if err != nil {
		return nil, err
	}
	fds := new(descriptorpb.FileDescriptorSet)
	if err := proto.Unmarshal(wire, fds); err != nil {
		return nil, err
	}
	return fds, nil
}
