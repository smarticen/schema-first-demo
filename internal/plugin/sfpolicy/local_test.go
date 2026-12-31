package sfpolicy_test

import (
	"strings"
	"testing"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/plugin/sferrors"
	"schema-first-demo/internal/plugin/sfpolicy"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Both plugins run independently, including when invoked by directory.
func TestLocalPluginContracts(t *testing.T) {
	for _, tc := range []struct{ name, diagnostic string }{
		{"invalid status", "invalid error status 900"},
		{"unknown fault", "fault_class"},
		{"unknown interaction", "InteractionKind"},
		{"unknown repeated combinator", "CompositionCombinator"},
		{"conflicting cache", "cache and idempotency"},
		{"public permissions", "public RPC"},
		{"success as error", "errors.code 200"},
		{"invalid official", "errors.code 700"},
		{"invalid official default", "errors.default_code -1"},
		{"official overrides fallback", ""},
		{"partial graph", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mo, so := new(descriptorpb.MethodOptions), new(descriptorpb.ServiceOptions)
			fo := &descriptorpb.FileOptions{GoPackage: proto.String("example.org/demo")}
			eo, vo := new(descriptorpb.EnumOptions), new(descriptorpb.EnumValueOptions)
			fault := &v2.ErrorContractOptions{Message: "busy", StatusCode: 503}
			port := &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Permissions: []string{"book:read"}}}}
			switch tc.name {
			case "invalid status":
				fault.StatusCode = 900
			case "unknown fault":
				fault.FaultClass = 99
			case "unknown interaction":
				port.Interaction = -1
			case "unknown repeated combinator":
				proto.SetExtension(fo, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
					Topology: &v2.TopologySpec{Combinators: []v2.CompositionCombinator{1, 99}},
				}})
			case "conflicting cache":
				port.Policy.Cache = &v2.CachePolicySpec{TtlSeconds: 30}
				port.Policy.Idempotent = true
			case "public permissions":
				port.Policy.Auth.Public = true
			case "success as error":
				proto.SetExtension(vo, kerrors.E_Code, int32(200))
			case "invalid official":
				proto.SetExtension(vo, kerrors.E_Code, int32(700))
			case "invalid official default":
				proto.SetExtension(eo, kerrors.E_DefaultCode, int32(-1))
			case "official overrides fallback":
				fault.StatusCode = 900
				proto.SetExtension(eo, kerrors.E_DefaultCode, int32(422))
				proto.SetExtension(vo, kerrors.E_Code, int32(0))
			case "partial graph":
				proto.SetExtension(so, v2.E_Cell, &v2.CellOptions{DependsOn: []string{"other.v1.Support"}})
			}
			proto.SetExtension(mo, v2.E_Port, port)
			proto.SetExtension(vo, v2.E_ErrorContract, fault)
			f := &descriptorpb.FileDescriptorProto{
				Name: proto.String("demo.proto"), Package: proto.String("demo"), Syntax: proto.String("proto3"), Options: fo,
				MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Item")}},
				EnumType: []*descriptorpb.EnumDescriptorProto{{Name: proto.String("Reason"), Options: eo, Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("NONE"), Number: proto.Int32(0)}, {Name: proto.String("BUSY"), Number: proto.Int32(1), Options: vo},
				}}},
				Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Books"), Options: so, Method: []*descriptorpb.MethodDescriptorProto{{
					Name: proto.String("Read"), InputType: proto.String(".demo.Item"), OutputType: proto.String(".demo.Item"), Options: mo,
				}}}},
			}
			req := &pluginpb.CodeGeneratorRequest{FileToGenerate: []string{"demo.proto"}, ProtoFile: []*descriptorpb.FileDescriptorProto{f}}
			for name, generate := range map[string]func(*protogen.Plugin) error{"errors": sferrors.Generate, "policy": func(gen *protogen.Plugin) error { return sfpolicy.Generate(gen, "") }} {
				g, err := (protogen.Options{}).New(proto.CloneOf(req))
				if err != nil {
					t.Fatal(err)
				}
				if err := generate(g); err != nil {
					g.Error(err)
				}
				resp := g.Response()
				if tc.diagnostic == "" {
					if resp.GetError() != "" || len(resp.File) != 1 {
						t.Fatalf("%s rejected valid partial input: %v", name, resp.GetError())
					}
				} else if !strings.Contains(resp.GetError(), tc.diagnostic) || len(resp.File) != 0 {
					t.Fatalf("%s: expected %q and no output, got %q and %d file(s)", name, tc.diagnostic, resp.GetError(), len(resp.File))
				}
			}
		})
	}
}
