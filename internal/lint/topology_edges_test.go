package lint

import (
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Exercise the descriptor projection too. The lint checks and generators must
// agree about whether a link is local, a direct call, or an event notification.
func TestChannelSemantics(t *testing.T) {
	const (
		syncRPC = v2.InteractionKind_INTERACTION_KIND_SYNC_RPC
		near    = v2.LocalityMode_LOCALITY_MODE_MOVE_COMPUTE_TO_DATA
		zero    = v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM
		grpc    = v2.WireTransport_WIRE_TRANSPORT_GRPC
	)
	for _, tc := range []struct {
		name, code string
		apply      func(*channelModel)
	}{
		{"unknown callee RPC", "UNKNOWN_CHANNEL_PORT", func(m *channelModel) {
			m.receiver.Ports = nil
			m.channel.Interaction, m.channel.Dst.Port = syncRPC, "Rnu"
		}},
		{"logical caller with real callee", "", func(m *channelModel) {
			m.sender.Ports, m.receiver.Ports = nil, nil
			m.channel.Interaction, m.channel.Src.Port, m.channel.Dst.Port = syncRPC, "audit_call", "Run"
		}},
		{"RPC as mailbox", "PORT_MESSAGE_MISMATCH", func(m *channelModel) {
			m.sender.Ports[0].MessageType = "demo.Other"
			m.channel.MessageType, m.channel.Dst.Port = "demo.Other", "Run"
		}},
		{"RPC as event adapter", "", func(m *channelModel) {
			m.sender.Ports[0].MessageType = "demo.Other"
			m.receiver.ConsumesEvents = []string{"demo.Other"}
			m.channel.MessageType, m.channel.Dst.Port = "demo.Other", "Run"
			m.channel.Interaction = v2.InteractionKind_INTERACTION_KIND_STREAM
		}},
		{"incompatible input", "PORT_INTERACTION_MISMATCH", func(m *channelModel) {
			m.receiver.Ports[0].Interaction = syncRPC
		}},
		{"incompatible output", "PORT_INTERACTION_MISMATCH", func(m *channelModel) {
			m.sender.Ports[0].Interaction = syncRPC
		}},
		{"missing interaction", "INVALID_CHANNEL_INTERACTION", func(m *channelModel) { m.channel.Interaction = 0 }},
		{"unknown interaction", "INVALID_CHANNEL_INTERACTION", func(m *channelModel) { m.channel.Interaction = 99 }},
		{"unknown transport", "UNKNOWN_ENUM_VALUE", func(m *channelModel) { m.channel.Transport = 99 }},
		{"unknown port mode", "UNKNOWN_ENUM_VALUE", func(m *channelModel) { m.receiver.Ports[0].Delivery = -1 }},
		{"unknown locality", "UNKNOWN_ENUM_VALUE", func(m *channelModel) { m.channel.Locality = 42 }},
		{"unknown state access", "UNKNOWN_ENUM_VALUE", func(m *channelModel) {
			m.sender.State = &v2.StateSpec{AccessMode: -1}
		}},
		{"unbounded queue with a capacity", "INVALID_BACKPRESSURE", func(m *channelModel) {
			m.channel.Backpressure = &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED, Capacity: 64}
		}},
		{"input requires co-location", "LOCALITY_ZONE_MISMATCH", func(m *channelModel) {
			m.sender.Deployment = &v2.DeploymentSpec{LocalityZone: "a"}
			m.receiver.Deployment = &v2.DeploymentSpec{LocalityZone: "b"}
			m.receiver.Ports[0].Locality = near
		}},
		{"zero-copy over serialized transport", "INVALID_CHANNEL_TRANSPORT", func(m *channelModel) {
			m.channel.Locality, m.channel.Transport = zero, grpc
		}},
		{"zero-copy over shared mapping", "", func(m *channelModel) {
			m.channel.Locality, m.channel.Transport = zero, v2.WireTransport_WIRE_TRANSPORT_SHM_MMAP_ARROW
		}},
		{"conflicting service binding", "CONFLICTING_RPC_BINDING", func(m *channelModel) {
			m.channel.Interaction = syncRPC
			ch := proto.CloneOf(m.channel)
			ch.Id, ch.Transport = "also-remote", grpc
			m.extra = []*v2.ChannelSpec{ch}
		}},
		{"multiple remote operations", "", func(m *channelModel) {
			m.channel.Interaction, m.channel.Transport = syncRPC, grpc
			ch := proto.CloneOf(m.channel)
			ch.Id, ch.Dst.Port = "other-operation", "Run"
			m.extra = []*v2.ChannelSpec{ch}
		}},
		{"remote self-call", "DEPENDENCY_CYCLE", func(m *channelModel) {
			m.channel.Interaction, m.channel.Transport = syncRPC, grpc
			m.channel.Dst.Cell, m.channel.Dst.Port = "demo.Sender", "Run"
		}},
		{"synthetic and explicit sync cycle", "DEPENDENCY_CYCLE", func(m *channelModel) {
			m.channel.Interaction = syncRPC
			m.receiver.DependsOn = []string{"demo.Sender"}
		}},
		{"async return edge", "", func(m *channelModel) {
			m.receiver.DependsOn = []string{"demo.Sender"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := typedModel()
			tc.apply(&m)
			got, err := CheckTopology(m.descriptors(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.code == "" && len(got) != 0 || tc.code != "" && !hasCode(got, tc.code) {
				t.Fatalf("want %q, got %v", tc.code, got)
			}
		})
	}
}

func TestMapEntryIsNotAChannelType(t *testing.T) {
	m := typedModel()
	m.channel.MessageType = "demo.Msg.LabelsEntry"
	m.sender.Ports[0].MessageType = m.channel.MessageType
	m.receiver.Ports[0].MessageType = m.channel.MessageType
	fds := m.descriptors()
	msg := fds.File[0].MessageType[0]
	msg.NestedType = []*descriptorpb.DescriptorProto{{
		Name: proto.String("LabelsEntry"), Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("key"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
			{Name: proto.String("value"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
	}}
	msg.Field = []*descriptorpb.FieldDescriptorProto{{
		Name: proto.String("labels"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
		Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".demo.Msg.LabelsEntry"),
	}}
	got, err := CheckTopology(fds, nil)
	if err != nil || !hasCode(got, "UNKNOWN_CHANNEL_MESSAGE") || !hasCode(got, "UNKNOWN_PORT_MESSAGE") {
		t.Fatalf("map-entry reference: %v, %v", got, err)
	}
}
