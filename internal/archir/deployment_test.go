package archir

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func deploymentFDS(units ...*v2.DeploymentUnitSpec) *descriptorpb.FileDescriptorSet {
	options := new(descriptorpb.FileOptions)
	proto.SetExtension(options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Units: units},
	}})
	return &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name: proto.String("demo.proto"), Package: proto.String("demo"), Syntax: proto.String("proto3"),
		Options: options, Service: []*descriptorpb.ServiceDescriptorProto{
			{Name: proto.String("Reader"), Options: new(descriptorpb.ServiceOptions)},
			{Name: proto.String("Writer"), Options: new(descriptorpb.ServiceOptions)},
		},
	}}}
}

func TestCellIdentityAcrossPackages(t *testing.T) {
	fds := deploymentFDS()
	proto.SetExtension(fds.File[0].Service[1].Options, v2.E_Cell, &v2.CellOptions{CellId: "writer-id"})
	want := map[string]string{"demo.Reader": "demo.Reader", "demo.Writer": "writer-id"}
	check := func() {
		t.Helper()
		arch, err := Build(fds)
		if err != nil {
			t.Fatal(err)
		}
		for name, id := range want {
			if cell := arch.CellByFullName[name]; cell == nil || cell.ID != id {
				t.Fatalf("want %s with ID %q, got %+v", name, id, cell)
			}
		}
	}
	check()
	fds.File = append(fds.File, &descriptorpb.FileDescriptorProto{
		Name: proto.String("other.proto"), Package: proto.String("other"), Syntax: proto.String("proto3"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Reader")}},
	})
	want["other.Reader"] = "other.Reader"
	check()
}

func TestDeploymentNamedRefsAndMembership(t *testing.T) {
	unit := &v2.DeploymentUnitSpec{Id: "node", Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT,
		LocalityZone: "az1", RuntimeProfile: "connect", Cells: []string{"demo.Reader"}}
	fds := deploymentFDS(unit)
	writer := fds.File[0].Service[1].Options
	proto.SetExtension(writer, v2.E_Cell, &v2.CellOptions{Deployment: &v2.DeploymentSpec{Unit: "node"}})
	model, err := Build(fds)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range model.Cells {
		d := c.Deployment
		if d.Unit != unit.Id || d.Language != unit.Language || d.LocalityZone != unit.LocalityZone || d.RuntimeProfile != unit.RuntimeProfile {
			t.Fatalf("unit defaults not applied to %s: %+v", c.FullName, d)
		}
	}
}

func TestProjectLanguageFallback(t *testing.T) {
	const goLang = v2.TargetLanguage_TARGET_LANGUAGE_GO
	const tsLang = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	fds := deploymentFDS(&v2.DeploymentUnitSpec{Id: "worker", Language: goLang, Cells: []string{"demo.Reader"}})
	for _, fallback := range []v2.TargetLanguage{0, goLang, tsLang} {
		model, err := BuildWithLanguage(fds, fallback)
		if err != nil {
			t.Fatal(err)
		}
		want := fallback
		if want == 0 {
			want = goLang
		}
		if model.CellByFullName["demo.Reader"].Deployment.Language != goLang ||
			model.CellByFullName["demo.Writer"].Deployment.Language != want {
			t.Fatalf("wrong fallback for %s", fallback)
		}
	}
}

func TestDeploymentConflicts(t *testing.T) {
	single := &v2.DeploymentUnitSpec{Id: "app", Language: v2.TargetLanguage_TARGET_LANGUAGE_GO, LocalityZone: "az1", Cells: []string{"demo.Reader"}}
	for _, tc := range []struct {
		name  string
		units []*v2.DeploymentUnitSpec
		cell  *v2.DeploymentSpec
		want  string
	}{
		{"unit without id", []*v2.DeploymentUnitSpec{{}}, nil, "invalid deployment unit id"},
		{"duplicate unit", []*v2.DeploymentUnitSpec{single, {Id: "app"}}, nil, "duplicate deployment unit"},
		{"lowercase short name", []*v2.DeploymentUnitSpec{{Id: "app", Cells: []string{"reader"}}}, nil, "unknown cell"},
		{"unknown member", []*v2.DeploymentUnitSpec{{Id: "app", Cells: []string{"demo.Missing"}}}, nil, "unknown cell"},
		{"duplicate member", []*v2.DeploymentUnitSpec{single, {Id: "web", Cells: []string{"demo.Reader"}}}, nil, "duplicate deployment membership"},
		{"membership mismatch", []*v2.DeploymentUnitSpec{single}, &v2.DeploymentSpec{Unit: "api"}, "conflicting deployment units"},
		{"language mismatch", []*v2.DeploymentUnitSpec{single}, &v2.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT}, "conflicting deployment languages"},
		{"locality mismatch", []*v2.DeploymentUnitSpec{single}, &v2.DeploymentSpec{LocalityZone: "az2"}, "conflicting deployment zones"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fds := deploymentFDS(tc.units...)
			opts := fds.File[0].Service[0].Options
			if tc.cell != nil {
				proto.SetExtension(opts, v2.E_Cell, &v2.CellOptions{Deployment: tc.cell})
			}
			if _, err := Build(fds); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestSyntheticChannelIdentityAndProjection(t *testing.T) {
	fds := deploymentFDS()
	file := fds.File[0]
	file.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Notice")}}
	for _, svc := range file.Service {
		opts := new(descriptorpb.MethodOptions)
		proto.SetExtension(opts, v2.E_Port, &v2.PortOptions{EmitsEvents: []string{"demo.Notice"}})
		svc.Method = []*descriptorpb.MethodDescriptorProto{{
			Name: proto.String("Emit"), InputType: proto.String(".demo.Notice"),
			OutputType: proto.String(".demo.Notice"), Options: opts,
		}}
	}
	proto.SetExtension(file.Service[1].Options, v2.E_Cell, &v2.CellOptions{
		DependsOn: []string{"demo.Reader"}, ConsumesEvents: []string{"demo.Notice"},
	})
	proto.SetExtension(file.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Channels: []*v2.ChannelSpec{{
			Id: "evt_notice_writer", Src: &v2.EndpointRef{Cell: "demo.Writer", Port: "send"}, Dst: &v2.EndpointRef{Cell: "demo.Reader", Port: "receive"},
			Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
		}}},
	}})
	model, err := Build(fds)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Channels) != 4 {
		t.Fatalf("expected 1 explicit + 1 direct + 2 pub/sub edges, got %d", len(model.Channels))
	}
	seen := make(map[string]bool)
	for _, ch := range model.Channels {
		if seen[ch.ID] {
			t.Fatalf("duplicate synthetic channel id %q", ch.ID)
		}
		seen[ch.ID] = true
	}
}
