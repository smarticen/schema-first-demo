package modelproof

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestPairRejectsMissingWork(t *testing.T) {
	// A graph can be well-formed without generating any local work. Two
	// such graphs do not constitute evidence of equivalent implementations.
	file := &descriptorpb.FileDescriptorProto{
		Name: proto.String("empty.proto"), Package: proto.String("empty.v1"), Syntax: proto.String("proto3"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("EmptyService"), Options: new(descriptorpb.ServiceOptions)}},
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file}}
	for _, test := range []struct {
		name string
		lang v2.TargetLanguage
		want string
	}{
		{"no work", v2.TargetLanguage_TARGET_LANGUAGE_UNSPECIFIED, "at least one"},
		{"different deployment", goLang, "do not host the same"},
	} {
		t.Run(test.name, func(t *testing.T) {
			proto.SetExtension(file.Service[0].Options, v2.E_Cell, &v2.CellOptions{Deployment: &v2.DeploymentSpec{Language: test.lang}})
			g, err := Generate(fds, goLang)
			if err != nil {
				t.Fatal(err)
			}
			n, err := g.Retarget(v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT)
			if err != nil {
				t.Fatal(err)
			}
			if err = g.Bind(Evidence{Backend: fds.File}); err != nil {
				t.Fatal(err)
			}
			if err = n.Bind(Evidence{Web: true, Backend: fds.File}); err != nil {
				t.Fatal(err)
			}
			if _, err = Pair(g, n); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("wanted %q, got %v", test.want, err)
			}
		})
	}
}
