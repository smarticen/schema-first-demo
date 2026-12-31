package archir

import (
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

func TestLocalSubscription(t *testing.T) {
	const event = "projects.v1.Change"
	for _, variant := range []string{"local", "port", "channel", "foreign", "synthetic", "replay", "partial", "multiple", "unbound", "ambiguous", "persistence", "wrong-source", "conflict", "supervisor"} {
		t.Run(variant, func(t *testing.T) {
			deploy := DeploymentSpec{Unit: "project", Language: v2.TargetLanguage_TARGET_LANGUAGE_GO}
			src := &Cell{FullName: "producer", Deployment: deploy, EmitsEvents: []string{event}}
			dst := &Cell{FullName: "log", Deployment: deploy, Internal: true, HasArchV2: true,
				ConsumesEvents: []string{event},
				Concurrency:    ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER},
				State:          StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_APPEND_ONLY_LOG},
				Behavior:       &v2.BehaviorSpec{Initial: "ready", States: []string{"ready"}, Transitions: []*v2.TransitionSpec{{Source: "ready", Event: event, Target: "ready"}}},
				Ports: []PortDecl{{Name: "events", Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: event,
					Interaction: v2.InteractionKind_INTERACTION_KIND_PUBSUB, Delivery: v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE}}}
			port := &dst.Ports[0]
			ch := &Channel{Src: Endpoint{Cell: src.FullName}, Dst: Endpoint{Cell: dst.FullName, Port: port.Name}, MessageType: event, Interaction: port.Interaction,
				Delivery: port.Delivery, Transport: v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT}
			a := &Architecture{CellByFullName: map[string]*Cell{"producer": src, "log": dst}, Channels: []*Channel{ch}}
			queue := BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, Capacity: 7}
			var want MailboxSpec
			switch variant {
			case "local":
				want.Capacity = 256
			case "port":
				dst.Behavior = nil
				port.Backpressure = queue
				want, _ = queue.Mailbox()
			case "channel":
				ch.Backpressure = queue
				want, _ = queue.Mailbox()
			case "foreign":
				src.Deployment.Unit = "another"
			case "synthetic":
				ch.Synthetic = true
			case "replay":
				ch.Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_LEAST_ONCE
			case "partial":
				dst.Behavior.States = append(dst.Behavior.States, "final")
			case "multiple":
				a.Channels = append(a.Channels, ch)
			case "unbound":
				a.Channels = nil
			case "ambiguous":
				dst.Behavior.Transitions = append(dst.Behavior.Transitions, dst.Behavior.Transitions[0])
			case "persistence":
				dst.State.WALEnabled = true
			case "supervisor":
				dst.Supervision.SupervisorCell = src.FullName
			case "wrong-source":
				src.EmitsEvents = nil
			case "conflict":
				port.Backpressure, ch.Backpressure = queue, queue
				ch.Backpressure.Capacity++
			}
			before := *port
			got := a.LocalSubscription(dst)
			if *port != before {
				t.Fatal("selection mutated declaration")
			}
			if got == nil {
				if want.Capacity != 0 {
					t.Fatal("missing subscription")
				}
				return
			}
			if mailbox, ok := got.Backpressure.Mailbox(); !ok || mailbox != want {
				t.Fatalf("queue %+v, want %+v", mailbox, want)
			}
		})
	}
}
