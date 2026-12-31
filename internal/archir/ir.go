// Package archir defines the unified, language-agnostic architecture intermediate
// representation (IR) mirroring formal/lean/SfCore/Syntax.lean and proto/sf/arch/v2/arch.proto.
// The IR captures the topology and execution model. Policies and DTO details
// remain available on the original descriptors.
package archir

import (
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
)

// Architecture is the parsed whole-system graph of cells, channels, and message contracts.
type Architecture struct {
	messages       map[string]protoreflect.MessageDescriptor
	RoleSet        RoleSet
	ID             string
	Version        string
	Summary        string
	Cells          []*Cell
	Operations     []Operation
	CellByFullName map[string]*Cell
	Channels       []*Channel
	Messages       map[string]*TypeContract
	AllMessages    map[string]bool
	Combinators    []sfarchv2.CompositionCombinator
}

// Message resolves worker inputs from the complete descriptor set, including
// nested and imported types referenced only by name in annotations.
func (arch *Architecture) Message(name string) protoreflect.MessageDescriptor {
	return arch.messages[strings.TrimPrefix(name, ".")]
}

// IsSyncEdge selects the service dependencies used by cycle detection.
// Local, remote and projected calls all participate. External endpoints and
// asynchronous notifications do not induce synchronous service dependencies.
func (arch *Architecture) IsSyncEdge(ch *Channel) bool {
	return ch.Interaction == sfarchv2.InteractionKind_INTERACTION_KIND_SYNC_RPC &&
		ch.Src.Cell != "external" && ch.Dst.Cell != "external" &&
		arch.CellByFullName[ch.Src.Cell] != nil && arch.CellByFullName[ch.Dst.Cell] != nil
}

// Cell represents a single stateful or stateless computational component.
type Cell struct {
	service          protoreflect.ServiceDescriptor
	importedFrom     string   // Empty for services in the application input set.
	effectOnly       []string // Providers inferred solely from needs.rpc.
	ID               string
	FullName         string
	ShortName        string
	Domain           string
	Owner            string
	Summary          string
	Internal         bool
	HasHTTP          bool
	HasArchV2        bool
	ResourceName     string // SQL resource derived from the state message and Create RPC
	State            StateSpec
	Behavior         *sfarchv2.BehaviorSpec
	PipelineDispatch *sfarchv2.PipelineDispatchSpec `json:",omitempty"`
	Needs            *sfarchv2.EffectRequirements   `json:",omitempty"`
	Effects          map[string]RPCBinding          `json:",omitempty"`
	Queries          map[string]*QueryPlan          `json:"-"` // Shared with the corresponding Operation.
	Concurrency      ConcurrencySpec
	Supervision      SupervisionSpec
	CodegenBoundary  sfarchv2.CodegenBoundary
	KernelContract   string
	Deployment       DeploymentSpec
	Ports            []PortDecl
	RPCInputs        map[string]string // Original RPC names, including methods without port annotations.
	DependsOn        []string
	EmitsEvents      []string
	ConsumesEvents   []string
	Meta             map[string]string
}

// Descriptor returns the source service for projections that need RPC shapes
// or field annotations. The descriptor is excluded from serialized topology.
func (c *Cell) Descriptor() protoreflect.ServiceDescriptor { return c.service }

// IsInput reports whether this service is owned by a FileToGenerate entry.
func (c *Cell) IsInput() bool { return c.importedFrom == "" }

// StateSpec captures a cell's state ownership and durability metadata.
type StateSpec struct {
	StateMessage         string
	AccessMode           sfarchv2.StateAccessMode
	WALEnabled           bool
	SnapshotEveryNEvents uint32
	StorageRef           string
	ScopeField           string
	VersionField         string
}

// ConcurrencySpec captures a cell's execution discipline.
type ConcurrencySpec struct {
	Model            sfarchv2.ConcurrencyModel
	PartitionKeyExpr string
	ShardCount       uint32
	BatchSize        uint32
	WatermarkMS      uint32
	PinCPUCore       bool
	Parallelism      uint32
}

// SupervisionSpec captures one-for-one and group supervision metadata.
type SupervisionSpec struct {
	Strategy         sfarchv2.SupervisionStrategy
	MaxRestarts      uint32
	WindowSeconds    uint32
	SupervisorCell   string
	FailureThreshold uint32
	ResetTimeoutMS   uint32
}

// DeploymentSpec captures deployment unit, target language, and data locality zone.
type DeploymentSpec struct {
	Unit           string
	Language       sfarchv2.TargetLanguage
	LocalityZone   string
	DataAffinity   string
	RuntimeProfile string
	MinReplicas    uint32
	MaxReplicas    uint32
}

// PortDecl describes one explicit input/output/bidi port on a cell.
type PortDecl struct {
	Name            string
	RPC             string // Non-empty for a port declared on an RPC rather than on the cell.
	Direction       sfarchv2.PortDirection
	MessageType     string
	Interaction     sfarchv2.InteractionKind
	Delivery        sfarchv2.DeliveryGuarantee
	Backpressure    BackpressureSpec
	Locality        sfarchv2.LocalityMode
	TimerIntervalMS uint32
}

// BackpressureSpec describes buffer capacity and overflow discipline.
type BackpressureSpec struct {
	Defaulted bool `json:",omitempty"` // Retain an omitted policy through reference.json.
	Kind      sfarchv2.BackpressureKind
	Capacity  uint32
}

// Endpoint identifies either the system boundary ("external") or a cell port.
type Endpoint struct {
	Cell string
	Port string
}

// Channel describes a typed directed communication channel between two endpoints.
type Channel struct {
	ID               string
	Src              Endpoint
	Dst              Endpoint
	MessageType      string
	Interaction      sfarchv2.InteractionKind
	Delivery         sfarchv2.DeliveryGuarantee
	Backpressure     BackpressureSpec
	Locality         sfarchv2.LocalityMode
	Transport        sfarchv2.WireTransport
	Combinator       sfarchv2.CompositionCombinator
	PartitionKeyExpr string
	Synthetic        bool // True when projected from cell dependencies or events
}

// TypeContract captures message-level algebraic, CRDT, and layout annotations.
type TypeContract struct {
	FullName    string
	AlgebraKind sfarchv2.TypeAlgebraKind
	CRDTJoin    sfarchv2.CrdtJoinSemantics
	Layout      sfarchv2.MemoryLayoutHint
	Invariants  []string
}

// Implicit reports whether the port's queue was omitted from the descriptor.
// Its effective graph kind may still be UNBOUNDED until a link supplies a bound.
func (b BackpressureSpec) Implicit() bool { return b.Defaulted }

// IsRingBuffer reports whether the backpressure mode requires a bounded lock-free ring buffer.
func (b BackpressureSpec) IsRingBuffer() bool {
	return b.Kind == sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_SPSC ||
		b.Kind == sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_MPSC
}

// IsBounded reports whether the backpressure mode requires a strictly positive capacity.
func (b BackpressureSpec) IsBounded() bool {
	switch b.Kind {
	case sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_SPSC,
		sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_MPSC,
		sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK,
		sfarchv2.BackpressureKind_BACKPRESSURE_KIND_DROP_OLDEST,
		sfarchv2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST:
		return true
	default:
		return false
	}
}
