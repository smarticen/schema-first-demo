package codegen

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/lint"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func inputDescriptors() (*descriptorpb.FileDescriptorProto, *descriptorpb.FileDescriptorProto) {
	file := func(pkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{
			Name: proto.String(pkg + ".proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
			Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.org/" + pkg)},
			Service: []*descriptorpb.ServiceDescriptorProto{{
				Name: proto.String("Reader"), Options: new(descriptorpb.ServiceOptions),
				Method: []*descriptorpb.MethodDescriptorProto{{
					Name: proto.String("Get"), InputType: proto.String(".shared.Row"), OutputType: proto.String(".shared.Row"),
					Options: new(descriptorpb.MethodOptions),
				}},
			}},
		}
	}
	app, shared := file("app"), file("shared")
	app.Dependency = []string{shared.GetName()}
	shared.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Row")}}
	return app, shared
}

func TestImportedManifestCannotChangeDeployment(t *testing.T) {
	app, shared := inputDescriptors()
	include := func(path string) bool { return path == app.GetName() }
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{shared, app}}
	for _, lang := range []v2.TargetLanguage{v2.TargetLanguage_TARGET_LANGUAGE_GO, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT} {
		other := v2.TargetLanguage_TARGET_LANGUAGE_GO
		if lang == other {
			other = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
		}
		proto.SetExtension(shared.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
			ArchId: "foreign", Topology: &v2.TopologySpec{Units: []*v2.DeploymentUnitSpec{{
				Id: "monolith", Language: other, Cells: []string{"shared.Reader"},
			}}},
		}})
		arch, err := archir.BuildForInputs(fds, lang, include)
		if err != nil {
			t.Fatal(err)
		}
		if arch.ID != "" || len(arch.Cells) != 1 || arch.Cells[0].ID != "app.Reader" || arch.Cells[0].Deployment.Language != lang || !arch.AllMessages["shared.Row"] {
			t.Fatalf("import changed local identity or deployment: %+v", arch)
		}
		opts := Options{IncludeFile: include, DefaultLanguage: lang, GoOnly: lang == v2.TargetLanguage_TARGET_LANGUAGE_GO}
		model, err := ParseDescriptors(opts, fds)
		if err != nil || len(model.Services) != 1 || model.Services[0].FullName != "app.Reader" {
			t.Fatalf("application service dropped for %s: %+v, %v", lang, model, err)
		}
	}

	// An unused service in a message-only import cannot alter local policy checks.
	proto.SetExtension(shared.Service[0].Method[0].Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Retry: &v2.RetryBackoffSpec{}}})
	issues, err := lint.CheckExplicitAuthInFiles(fds, 0, include)
	if err != nil || len(issues) != 1 || issues[0].Service != "app.Reader.Get" {
		t.Fatalf("strict auth checked an unrelated service: %v, %v", issues, err)
	}
}

func TestImportOnlyProvider(t *testing.T) {
	app, shared := inputDescriptors()
	opts := Options{IncludeFile: func(path string) bool { return path == app.GetName() }, GoOnly: true}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{shared, app}}
	cell := &v2.CellOptions{DependsOn: []string{"shared.Reader"}}
	proto.SetExtension(app.Service[0].Options, v2.E_Cell, cell)
	if _, err := ParseDescriptors(opts, fds); err == nil || !strings.Contains(err.Error(), "import-only service shared.Reader") {
		t.Fatalf("dropped local provider: %v", err)
	}
	ch := &v2.ChannelSpec{
		Id: "read", Src: &v2.EndpointRef{Cell: "app.Reader", Port: "request"}, Dst: &v2.EndpointRef{Cell: "shared.Reader", Port: "Get"},
		Interaction: v2.InteractionKind_INTERACTION_KIND_SYNC_RPC, Transport: v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT,
	}
	proto.SetExtension(app.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Channels: []*v2.ChannelSpec{ch}},
	}})
	if _, err := ParseDescriptors(opts, fds); err == nil || !strings.Contains(err.Error(), "shared.proto") {
		t.Fatalf("direct import-only RPC: %v", err)
	}
	ch.Transport = v2.WireTransport_WIRE_TRANSPORT_GRPC
	proto.SetExtension(shared.Service[0].Options, v2.E_Cell, &v2.CellOptions{Deployment: &v2.DeploymentSpec{
		Unit: "remote", Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT,
	}})
	model, err := ParseDescriptors(opts, fds)
	if err != nil {
		t.Fatal(err)
	}
	if issues := lint.CheckArchitecture(model.Arch, nil); len(issues) != 0 {
		t.Fatal(issues)
	}
	svc := model.Services[0]
	if len(model.Arch.Cells) != 2 || len(model.RemoteRPCs) != 1 || len(svc.ServiceDeps) != 0 || len(svc.ExternalDeps) != 1 || svc.ExternalDeps[0] != "shared.Reader" {
		t.Fatal("lost the explicit remote dependency")
	}
	cell.Supervision = &v2.SupervisionSpec{SupervisorCell: "shared.Reader"}
	if _, err := ParseDescriptors(opts, fds); err == nil || !strings.Contains(err.Error(), "supervisor shared.Reader is import-only") {
		t.Fatalf("missing local supervisor accepted: %v", err)
	}
}
