package archir

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func standaloneCell() *Cell {
	return &Cell{FullName: "compute.v1.ScoreService", Internal: true, HasArchV2: true,
		Concurrency: ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE},
		State:       StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS},
		Ports:       []PortDecl{{Name: "in", Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: "compute.v1.Command"}}}
}

func TestLocalWorkerSelection(t *testing.T) {
	c := standaloneCell()
	if queue, err := c.LocalWorker(); err != nil || queue != (MailboxSpec{Capacity: 256}) {
		t.Fatalf("omitted queue: %+v %v", queue, err)
	}
	c.Ports[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY
	if _, err := c.LocalWorker(); err != nil {
		t.Fatalf("serial FIFO: %v", err)
	}
	for name, change := range map[string]func(*Cell){
		"rpc without port option": func(c *Cell) { c.RPCInputs = map[string]string{"Read": "compute.v1.Command"} },
		"imported":                func(c *Cell) { c.importedFrom = "other.proto" },
		"partitioned":             func(c *Cell) { c.Concurrency.PartitionKeyExpr = "msg.key" },
		"durable":                 func(c *Cell) { c.State.SnapshotEveryNEvents = 100 },
		"explicit unbounded":      func(c *Cell) { c.Ports[0].Backpressure.Kind = v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED },
		"drop oldest": func(c *Cell) {
			c.Ports[0].Backpressure = BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_OLDEST, Capacity: 1}
		},
		"parallel FIFO": func(c *Cell) {
			c.Ports[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY
			c.Concurrency.Parallelism = 2
		},
		"dropping FIFO": func(c *Cell) {
			c.Ports[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY
			c.Ports[0].Backpressure = BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, Capacity: 1}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := standaloneCell()
			change(c)
			if _, err := c.LocalWorker(); err == nil {
				t.Fatalf("unsupported worker accepted: %+v", c)
			}
		})
	}
}

func TestDirectPartitionReference(t *testing.T) {
	c := standaloneCell()
	m := (&v2.PortDeclaration{}).ProtoReflect().Descriptor()
	input := string(m.FullName())
	c.Ports[0].MessageType = input
	msgs := map[string]protoreflect.MessageDescriptor{input: m}
	for _, expr := range []string{"msg.port_name", "hash(msg.port_name)", "msg.backpressure.kind"} {
		c.Concurrency.PartitionKeyExpr = expr
		if err := checkPartition(c, msgs); err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
	}
	c.Concurrency.PartitionKeyExpr = "msg.potr_name"
	if err := checkPartition(c, msgs); err == nil || !strings.Contains(err.Error(), input+".potr_name") {
		t.Fatalf("misspelled key: %v", err)
	}
	c.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM
	if err := checkPartition(c, msgs); err != nil {
		t.Fatal(err)
	}
}
