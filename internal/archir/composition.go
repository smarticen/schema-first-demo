package archir

import (
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// QueryPlan is compiled once from a public read and the provider descriptors.
// Chain order is significant. A join is a product, ordered by field name
// only to make rendering and diagnostics deterministic.
type QueryPlan struct {
	Shape       string
	Parallelism uint32
	Calls       []QueryCall
}

type QueryCall struct {
	RPC, Input, Output string
	Field              string `json:",omitempty"`
}

// Include references before following imports and constructing channel edges.
// Like an explicit needs.rpc, a composition never grants a whole service.
func (c *Cell) collectQueries() error {
	var refs []string
	methods := c.Descriptor().Methods()
	for i := range methods.Len() {
		md := methods.Get(i)
		port, _ := sfopts.GetPortOptions(md)
		spec := port.GetOperation().GetCompose()
		if spec == nil {
			continue
		}
		plan, err := planQuery(md, port, spec)
		if err != nil {
			return fmt.Errorf("%s: compose: %w", md.FullName(), err)
		}
		if c.Queries == nil {
			c.Queries = make(map[string]*QueryPlan)
		}
		c.Queries[string(md.Name())] = plan
		for _, call := range plan.Calls {
			refs = append(refs, call.RPC)
		}
	}
	if len(refs) != 0 {
		if c.Needs == nil {
			c.Needs = &v2.EffectRequirements{}
		}
		c.Needs.Rpc = appendUnique(c.Needs.Rpc, refs...)
	}
	return nil
}

func planQuery(md protoreflect.MethodDescriptor, port *v2.PortOptions, spec *v2.QueryComposition) (*QueryPlan, error) {
	policy := port.GetPolicy()
	if port.Operation.Kind != v2.OperationSpec_KIND_QUERY || policy.GetTransaction() != "" ||
		len(port.GetEmitsEvents()) != 0 || policy.GetCompensationMethod() != "" || policy.GetRetry() != nil {
		return nil, fmt.Errorf("requires a query without transactions, events, retries or compensation")
	}
	if !directRPC(port) {
		return nil, fmt.Errorf("requires synchronous at-most-once calls without queue or shared memory")
	}
	if (len(spec.Chain) == 0) == (len(spec.Join) == 0) {
		return nil, fmt.Errorf("select exactly one of chain or join")
	}
	if len(spec.Chain) > 0 {
		if spec.Parallelism != 0 {
			return nil, fmt.Errorf("parallelism applies only to join")
		}
		plan := &QueryPlan{Shape: "chain", Parallelism: 1}
		for _, rpc := range spec.Chain {
			plan.Calls = append(plan.Calls, QueryCall{RPC: rpc})
		}
		return plan, nil
	}
	return planJoin(md.Output(), spec)
}

func planJoin(output protoreflect.MessageDescriptor, spec *v2.QueryComposition) (*QueryPlan, error) {
	if uint64(spec.Parallelism) > uint64(len(spec.Join)) {
		return nil, fmt.Errorf("parallelism exceeds the number of branches")
	}
	plan := &QueryPlan{Shape: "join", Parallelism: max(1, spec.Parallelism)}
	fields, providers := map[string]bool{}, map[string]bool{}
	for _, branch := range spec.Join {
		key, rpc := branch.GetField(), branch.GetRpc()
		f := output.Fields().ByName(protoreflect.Name(key))
		if f == nil || f.Kind() != protoreflect.MessageKind || f.IsList() || f.IsMap() || f.ContainingOneof() != nil {
			return nil, fmt.Errorf("%s.%s must be a singular message outside oneof", output.FullName(), key)
		}
		if fields[key] || providers[rpc] {
			return nil, fmt.Errorf("duplicate join field %q or provider %q", key, rpc)
		}
		fields[key], providers[rpc] = true, true
		plan.Calls = append(plan.Calls, QueryCall{Field: key, RPC: rpc, Output: string(f.Message().FullName())})
	}
	if len(fields) != output.Fields().Len() {
		return nil, fmt.Errorf("join must bind every field of %s", output.FullName())
	}
	slices.SortFunc(plan.Calls, func(a, b QueryCall) int { return strings.Compare(a.Field, b.Field) })
	return plan, nil
}

// Provider ownership, transport, timeouts and ingress policy have already
// been checked by validateEffects. Never infer read safety from a method name.
func (arch *Architecture) validateQueries() error {
	for _, op := range arch.Operations {
		if op.Compose == nil {
			continue
		}
		owner := arch.CellByFullName[op.Service]
		input := op.Input
		for i := range op.Compose.Calls {
			step := &op.Compose.Calls[i]
			binding := owner.Effects[step.RPC]
			md := binding.Method
			if md == nil {
				return fmt.Errorf("%s.%s: missing effect binding for %s", op.Service, op.Method, step.RPC)
			}
			port, _ := sfopts.GetPortOptions(md)
			policy := port.GetPolicy()
			if port.GetOperation().GetKind() == v2.OperationSpec_KIND_COMMAND || policy.GetTransaction() != "" || len(port.GetEmitsEvents()) != 0 {
				return fmt.Errorf("%s.%s: compose cannot call command, event producer or transaction %s", op.Service, op.Method, step.RPC)
			}
			options, _ := md.Options().(*descriptorpb.MethodOptions)
			if binding.Writer || options.GetIdempotencyLevel() != descriptorpb.MethodOptions_NO_SIDE_EFFECTS {
				return fmt.Errorf("%s.%s: compose requires NO_SIDE_EFFECTS on %s", op.Service, op.Method, step.RPC)
			}
			if string(md.Input().FullName()) != input {
				return fmt.Errorf("%s.%s: %s expects %s, got %s", op.Service, op.Method, step.RPC, md.Input().FullName(), input)
			}
			step.Input = input
			if step.Field != "" && step.Output != string(md.Output().FullName()) {
				return fmt.Errorf("%s.%s: field %s expects %s, got %s from %s", op.Service, op.Method, step.Field, step.Output, md.Output().FullName(), step.RPC)
			}
			step.Output = string(md.Output().FullName())
			if op.Compose.Shape == "chain" {
				input = step.Output
			}
		}
		if op.Compose.Shape == "chain" && input != op.Output {
			return fmt.Errorf("%s.%s: chain returns %s, expected %s", op.Service, op.Method, input, op.Output)
		}
	}
	return nil
}
