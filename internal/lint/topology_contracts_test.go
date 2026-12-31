package lint

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

type channelModel struct {
	sender, receiver *v2.CellOptions
	channel          *v2.ChannelSpec
	extra            []*v2.ChannelSpec
}

func typedModel() channelModel {
	return channelModel{
		sender: &v2.CellOptions{CellId: "producer", Ports: []*v2.PortDeclaration{{
			PortName: "out", Direction: v2.PortDirection_PORT_DIRECTION_OUT, MessageType: "demo.Msg",
		}}},
		receiver: &v2.CellOptions{CellId: "consumer", Ports: []*v2.PortDeclaration{{
			PortName: "in", Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: "demo.Msg",
		}}},
		channel: &v2.ChannelSpec{
			Id: "consume", Src: &v2.EndpointRef{Cell: "demo.Sender", Port: "out"}, Dst: &v2.EndpointRef{Cell: "demo.Receiver", Port: "in"},
			Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE, MessageType: "demo.Msg",
		},
	}
}

func (m channelModel) descriptors() *descriptorpb.FileDescriptorSet {
	options := new(descriptorpb.FileOptions)
	proto.SetExtension(options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{
		Topology: &v2.TopologySpec{Channels: append([]*v2.ChannelSpec{m.channel}, m.extra...)},
	}})
	svc := func(name string, cell *v2.CellOptions) *descriptorpb.ServiceDescriptorProto {
		opts := new(descriptorpb.ServiceOptions)
		proto.SetExtension(opts, v2.E_Cell, cell)
		return &descriptorpb.ServiceDescriptorProto{Name: proto.String(name), Options: opts,
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name: proto.String("Run"), InputType: proto.String(".demo.Msg"), OutputType: proto.String(".demo.Other"),
			}},
		}
	}
	return &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name: proto.String("demo.proto"), Package: proto.String("demo"), Syntax: proto.String("proto3"),
		Options: options, Service: []*descriptorpb.ServiceDescriptorProto{svc("Sender", m.sender), svc("Receiver", m.receiver)},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Msg")}, {Name: proto.String("Other")}},
	}}}
}

func TestTypedChannelValidation(t *testing.T) {
	for _, tc := range []struct {
		code, name string
		change     func(*channelModel)
	}{
		{"", "matching declared types", func(*channelModel) {}},
		{"", "logical source without declared outputs", func(m *channelModel) { m.sender.Ports = nil; m.channel.Src.Port = "audit_call" }},
		{"", "RPC emits event", func(m *channelModel) {
			m.channel.Src.Port = "Run"
			m.channel.Interaction = v2.InteractionKind_INTERACTION_KIND_PUBSUB
		}},
		{"DUPLICATE_CELL_ID", "cell id", func(m *channelModel) { m.sender.CellId = m.receiver.CellId }},
		{"DUPLICATE_CELL_ID", "explicit ID shadows default", func(m *channelModel) {
			m.sender.CellId = "demo.Receiver"
			m.receiver.CellId = ""
		}},
		{"INVALID_CHANNEL_ID", "missing channel id", func(m *channelModel) { m.channel.Id = "" }},
		{"DUPLICATE_CHANNEL_ID", "channel id", func(m *channelModel) { m.extra = []*v2.ChannelSpec{m.channel} }},
		{"DUPLICATE_PORT", "port name", func(m *channelModel) { m.sender.Ports = append(m.sender.Ports, m.sender.Ports[0]) }},
		{"DUPLICATE_PORT", "RPC shadows port", func(m *channelModel) { m.sender.Ports[0].PortName = "Run" }},
		{"MISSING_CHANNEL_ENDPOINT", "missing source", func(m *channelModel) { m.channel.Src = nil }},
		{"MISSING_CHANNEL_ENDPOINT", "missing destination port", func(m *channelModel) { m.channel.Dst.Port = "" }},
		{"UNKNOWN_CHANNEL_ENDPOINT", "unknown target cell", func(m *channelModel) { m.channel.Dst.Cell = "demo.Missing" }},
		{"UNKNOWN_CHANNEL_PORT", "typo in declared output", func(m *channelModel) { m.channel.Src.Port = "uot" }},
		{"UNKNOWN_PORT_MESSAGE", "unknown message", func(m *channelModel) { m.sender.Ports[0].MessageType = "demo.Missing" }},
		{"PORT_MESSAGE_MISMATCH", "wrong outgoing type", func(m *channelModel) { m.sender.Ports[0].MessageType = "demo.Other" }},
		{"PORT_MESSAGE_MISMATCH", "wrong inferred target type", func(m *channelModel) { m.channel.MessageType = ""; m.receiver.Ports[0].MessageType = "demo.Other" }},
		{"PORT_MESSAGE_MISMATCH", "wrong RPC input type", func(m *channelModel) {
			m.channel.Interaction = v2.InteractionKind_INTERACTION_KIND_SYNC_RPC
			m.channel.Src.Port = "Run"
			m.channel.Dst.Port = "Run"
			m.channel.MessageType = "demo.Other"
		}},
		{"INVALID_PORT_DIRECTION", "input used as output", func(m *channelModel) { m.sender.Ports[0].Direction = v2.PortDirection_PORT_DIRECTION_IN }},
		{"INVALID_PORT", "timer without interval", func(m *channelModel) { m.sender.Ports[0].Interaction = v2.InteractionKind_INTERACTION_KIND_TIMER_TICK }},
		{"INVALID_CHANNEL_TRANSPORT", "missing ring backpressure", func(m *channelModel) { m.channel.Transport = v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_RING_BUFFER }},
		{"INTERNAL_CHANNEL_INGRESS", "remote ingress to internal module", func(m *channelModel) {
			m.receiver.Internal = true
			m.channel.Src.Cell = "external"
			m.channel.Transport = v2.WireTransport_WIRE_TRANSPORT_GRPC
		}},
		{"INTERNAL_DEP_ON_PUBLIC", "sync channel bypassing depends_on", func(m *channelModel) {
			m.sender.Internal = true
			m.channel.Interaction = v2.InteractionKind_INTERACTION_KIND_SYNC_RPC
		}},
		{"SUPERVISION_CYCLE", "recursive supervisors", func(m *channelModel) {
			m.sender.Supervision = &v2.SupervisionSpec{SupervisorCell: "demo.Receiver"}
			m.receiver.Supervision = &v2.SupervisionSpec{SupervisorCell: "demo.Sender"}
		}},
		{"UNKNOWN_STATE_MESSAGE", "unknown state type", func(m *channelModel) {
			m.receiver.State = &v2.StateSpec{StateMessage: "demo.Unknown"}
		}},
		{"INVALID_CELL_CONTRACT", "missing partition key with default shard count", func(m *channelModel) {
			m.sender.Concurrency = &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED}
		}},
		{"INVALID_CELL_CONTRACT", "parallelism on actor", func(m *channelModel) {
			m.sender.Concurrency = &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER, Parallelism: 4}
		}},
		{"INVALID_CELL_CONTRACT", "pinned parallel pipeline", func(m *channelModel) {
			m.sender.Concurrency = &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE, Parallelism: 4, PinCpuCore: true}
		}},
		{"INVALID_CELL_CONTRACT", "inverted scaling limits", func(m *channelModel) {
			m.sender.Deployment = &v2.DeploymentSpec{Scaling: &v2.ScalingBounds{MinReplicas: 8, MaxReplicas: 4}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := typedModel()
			tc.change(&m)
			vs, err := CheckTopology(m.descriptors(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.code == "" && len(vs) > 0 || tc.code != "" && !hasCode(vs, tc.code) {
				t.Fatalf("expected %q, got %v", tc.code, vs)
			}
		})
	}
}

func TestCrossDeploymentDependencies(t *testing.T) {
	for _, tc := range []struct {
		name      string
		unit      string
		lang      v2.TargetLanguage
		transport v2.WireTransport
		code      string
	}{
		{"implicit direct", "edge", v2.TargetLanguage_TARGET_LANGUAGE_GO, 0, "CROSS_DEPLOYMENT_DEPENDENCY"},
		{"explicit direct", "edge", v2.TargetLanguage_TARGET_LANGUAGE_GO, v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT, "CROSS_DEPLOYMENT_DEPENDENCY"},
		{"language mismatch", "app", v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT, "CONFLICTING_DEPLOYMENT"},
		{"remote client", "edge", v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, v2.WireTransport_WIRE_TRANSPORT_GRPC, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := typedModel()
			m.receiver.Internal = true
			m.sender.DependsOn = []string{"demo.Receiver"}
			m.sender.Deployment = &v2.DeploymentSpec{Unit: "app", Language: v2.TargetLanguage_TARGET_LANGUAGE_GO}
			m.receiver.Deployment = &v2.DeploymentSpec{Unit: tc.unit, Language: tc.lang}
			if tc.transport != 0 {
				m.channel.Interaction = v2.InteractionKind_INTERACTION_KIND_SYNC_RPC
				m.channel.Transport = tc.transport
			}
			vs, err := CheckTopology(m.descriptors(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.code == "" && len(vs) > 0 || tc.code != "" && !hasCode(vs, tc.code) {
				t.Fatalf("expected %q, got %v", tc.code, vs)
			}
		})
	}
}

func TestBundledArchitectureModels(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("buf unavailable")
	}
	path := filepath.Join(t.TempDir(), "models.binpb")
	const config = "tests/buf.architecture.yaml"
	cmd := exec.CommandContext(t.Context(), "buf", "lint", "--config", config)
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("buf lint: %v\n%s", err, out)
	}
	cmd = exec.CommandContext(t.Context(), "buf", "build", "--config", config, "--as-file-descriptor-set", "-o", path)
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &fds); err != nil {
		t.Fatal(err)
	}
	manifests := 0
	for _, file := range fds.File {
		if proto.HasExtension(file.GetOptions(), v2.E_FileArch) {
			manifests++
		}
	}
	if manifests < 5 {
		t.Fatalf("expected all five architecture models, found %d", manifests)
	}
	if vs, err := CheckTopology(&fds, nil); err != nil || len(vs) != 0 {
		t.Fatalf("architecture models: %v %v", err, vs)
	}
}
