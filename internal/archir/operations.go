package archir

import (
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Operation describes an explicit RPC contract. Service, Input and Output
// are fully qualified protobuf names. Method retains its original spelling.
type Operation struct {
	Service, Method, Input, Output        string
	Kind, ScopeField, DeliveryGuard, View string
	Invalidates, Projection               []string
	Compose                               *QueryPlan `json:",omitempty"`
}

// InputOperations excludes imported services that participate in validation
// but do not belong to the current generation request.
func (arch *Architecture) InputOperations() []Operation {
	var ops []Operation
	for _, op := range arch.Operations {
		if arch.CellByFullName[op.Service].IsInput() {
			ops = append(ops, op)
		}
	}
	return ops
}

func (arch *Architecture) resolveOperations() error {
	views := make(map[string]protoreflect.FullName)
	for _, cell := range arch.Cells {
		methods := cell.Descriptor().Methods()
		for i := range methods.Len() {
			md := methods.Get(i)
			port, _ := sfopts.GetPortOptions(md)
			if port.GetOperation() == nil {
				continue
			}
			if cell.Internal || md.IsStreamingClient() || md.IsStreamingServer() {
				return fmt.Errorf("%s: operation requires a public unary RPC", md.FullName())
			}
			op, err := parseOperation(md, port)
			if err != nil {
				return fmt.Errorf("%s: operation: %w", md.FullName(), err)
			}
			if op.View != "" {
				if owner, exists := views[op.View]; exists {
					return fmt.Errorf("%s: duplicate view %q declared by %s", md.FullName(), op.View, owner)
				}
				views[op.View] = md.FullName()
			}
			op.Compose = cell.Queries[op.Method]
			arch.Operations = append(arch.Operations, op)
		}
	}
	slices.SortFunc(arch.Operations, func(a, b Operation) int {
		if a.Service != b.Service {
			return strings.Compare(a.Service, b.Service)
		}
		return strings.Compare(a.Method, b.Method)
	})
	// A command can invalidate views declared in another service or later file.
	for _, op := range arch.Operations {
		for _, view := range op.Invalidates {
			if _, exists := views[view]; !exists {
				return fmt.Errorf("%s.%s: invalidates unknown view %q", op.Service, op.Method, view)
			}
		}
	}
	return nil
}

func parseOperation(md protoreflect.MethodDescriptor, port *v2.PortOptions) (Operation, error) {
	// collectInputs already validates the effective scope path against the request.
	spec := port.Operation
	op := Operation{
		Service: string(md.Parent().FullName()), Method: string(md.Name()),
		Input: string(md.Input().FullName()), Output: string(md.Output().FullName()),
		ScopeField: port.GetPolicy().GetAuth().GetScopeField(), DeliveryGuard: spec.DeliveryGuard,
		View: spec.View, Projection: slices.Clone(spec.Projection), Invalidates: slices.Clone(spec.Invalidates),
	}
	if op.DeliveryGuard != "" && !protoreflect.Name(op.DeliveryGuard).IsValid() {
		return Operation{}, fmt.Errorf("invalid delivery_guard %q", op.DeliveryGuard)
	}
	switch spec.Kind {
	case v2.OperationSpec_KIND_QUERY:
		op.Kind = "query"
		if len(op.Invalidates) != 0 {
			return Operation{}, fmt.Errorf("only commands can declare invalidates")
		}
		if op.View != "" && !protoreflect.Name(op.View).IsValid() {
			return Operation{}, fmt.Errorf("invalid view %q", op.View)
		}
		if len(op.Projection) != 0 && op.View == "" {
			return Operation{}, fmt.Errorf("projection requires a view")
		}
		slices.Sort(op.Projection)
		for i, field := range op.Projection {
			if md.Output().Fields().ByName(protoreflect.Name(field)) == nil {
				return Operation{}, fmt.Errorf("unknown projection field %q on %s", field, op.Output)
			}
			if i > 0 && op.Projection[i-1] == field {
				return Operation{}, fmt.Errorf("duplicate projection field %q", field)
			}
		}
	case v2.OperationSpec_KIND_COMMAND:
		op.Kind = "command"
		if op.View != "" || len(op.Projection) != 0 {
			return Operation{}, fmt.Errorf("only queries can declare view or projection")
		}
		slices.Sort(op.Invalidates)
		for i, view := range op.Invalidates {
			if !protoreflect.Name(view).IsValid() {
				return Operation{}, fmt.Errorf("invalid view in invalidates %q", view)
			}
			if i > 0 && op.Invalidates[i-1] == view {
				return Operation{}, fmt.Errorf("duplicate view in invalidates %q", view)
			}
		}
	default:
		return Operation{}, fmt.Errorf("kind must be query or command, got %v", spec.Kind)
	}
	return op, nil
}
