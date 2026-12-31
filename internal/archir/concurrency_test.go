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

func TestLocalCommand(t *testing.T) {
	command := func() *Cell {
		c := standaloneCell()
		port := &c.Ports[0]
		port.RPC = "Append"
		port.Interaction = v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE
		port.Backpressure = BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 11}
		return c
	}
	c := command()
	// Other synchronous RPCs and outputs do not select a queue.
	c.Ports = append(c.Ports,
		PortDecl{RPC: "Read", Direction: v2.PortDirection_PORT_DIRECTION_IN},
		PortDecl{Direction: v2.PortDirection_PORT_DIRECTION_OUT})
	if got := c.LocalCommand(); got == nil || got.RPC != "Append" || got.Backpressure.Capacity != 11 {
		t.Fatalf("local command: %+v", got)
	}
	for name, change := range map[string]func(*Cell){
		"public":         func(c *Cell) { c.Internal = false },
		"import":         func(c *Cell) { c.importedFrom = "foreign.proto" },
		"unannotated":    func(c *Cell) { c.HasArchV2 = false },
		"custom":         func(c *Cell) { c.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM },
		"output":         func(c *Cell) { c.Ports[0].Direction = v2.PortDirection_PORT_DIRECTION_OUT },
		"ambiguous":      func(c *Cell) { c.Ports = append(c.Ports, c.Ports[0]) },
		"implicit input": func(c *Cell) { c.Ports = append(c.Ports, PortDecl{Direction: v2.PortDirection_PORT_DIRECTION_IN}) },
		"rpc":            func(c *Cell) { c.Ports[0].RPC = "" },
		"unspecified":    func(c *Cell) { c.Ports[0].Interaction = 0 },
		"durable":        func(c *Cell) { c.Ports[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_LEAST_ONCE },
		"shared":         func(c *Cell) { c.Ports[0].Locality = v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM },
		"missing queue":  func(c *Cell) { c.Ports[0].Backpressure = BackpressureSpec{} },
		"dropping":       func(c *Cell) { c.Ports[0].Backpressure.Kind = v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST },
	} {
		t.Run(name, func(t *testing.T) {
			c := command()
			change(c)
			if got := c.LocalCommand(); got != nil {
				t.Errorf("unexpected command %+v", got)
			}
		})
	}
}

func TestLocalPollInterval(t *testing.T) {
	timer := func() *Cell {
		c := standaloneCell()
		c.Ports[0].Interaction = v2.InteractionKind_INTERACTION_KIND_TIMER_TICK
		c.Ports[0].TimerIntervalMS = 1250
		c.Concurrency.Parallelism = 5
		return c
	}
	if got := timer().LocalPollInterval(); got != 1250 {
		t.Fatalf("poll interval = %d", got)
	}
	for name, change := range map[string]func(*Cell){
		"no interval": func(c *Cell) { c.Ports[0].TimerIntervalMS = 0 },
		"command":     func(c *Cell) { c.Ports[0].Interaction = v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE },
		"combined":    func(c *Cell) { c.Ports = append(c.Ports, c.Ports[0]) },
		"supervised":  func(c *Cell) { c.Supervision.MaxRestarts = 2 },
		"durable":     func(c *Cell) { c.State.StorageRef = "db:reports" },
		"ordered":     func(c *Cell) { c.Ports[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY },
		"queued":      func(c *Cell) { c.Ports[0].Backpressure.Capacity = 2 },
		"custom":      func(c *Cell) { c.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM },
		"actor":       func(c *Cell) { c.Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER },
		"rpc":         func(c *Cell) { c.RPCInputs = map[string]string{"Read": "compute.v1.Command"} },
	} {
		t.Run(name, func(t *testing.T) {
			c := timer()
			change(c)
			if got := c.LocalPollInterval(); got != 0 {
				t.Errorf("unexpected poll interval %d", got)
			}
		})
	}
}
