package backend

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

// ProjectOperations selects the same RPCs and providers for both server and SDK.
// A declared guard or view is an execution obligation, even for a foreign deployment.
func (p Plan) ProjectOperations(arch *archir.Architecture) ([]archir.Operation, error) {
	ops := arch.InputOperations()
	for _, c := range p.describeOperations(arch, ops) {
		if c.Support == Unsupported {
			return nil, fmt.Errorf("%s: %s unsupported: %s", c.Subject, c.Feature, c.Detail)
		}
	}
	return ops, nil
}

func (p Plan) ValidateOperations(arch *archir.Architecture) error {
	_, err := p.ProjectOperations(arch)
	return err
}

func (p Plan) operationCapabilities(arch *archir.Architecture) []Capability {
	return p.describeOperations(arch, arch.InputOperations())
}

func (p Plan) describeOperations(arch *archir.Architecture, ops []archir.Operation) []Capability {
	local := func(op archir.Operation) bool {
		c := arch.CellByFullName[op.Service]
		return !c.Internal && c.Deployment.Language == p.Language
	}
	// The architecture can resolve a view through a referenced import.
	// Only an owned query on this server supplies a reader in the SDK.
	views := map[string]bool{}
	for _, op := range ops {
		if op.View != "" && local(op) {
			views[op.View] = true
		}
	}
	var out []Capability
	for _, op := range ops {
		rpc := "/" + op.Service + "/" + op.Method
		if !local(op) {
			out = append(out, Capability{rpc, "operation", Unsupported, "requires a public RPC on the selected server"})
			continue
		}
		switch {
		case op.Compose == nil:
			out = append(out, Capability{rpc, op.Kind, ModelOnly, "application owns business semantics"})
		case !p.GoModule():
			out = append(out, Capability{rpc, "query-" + op.Compose.Shape, Unsupported, "requires a Go application binding"})
		case arch.CellByFullName[op.Service].CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM:
			out = append(out, Capability{rpc, "query-" + op.Compose.Shape, Unsupported, "cannot compose a fully custom implementation"})
		default:
			run := "inline"
			if op.Compose.Parallelism > 1 {
				run = "golang.org/x/sync/errgroup"
			}
			detail := fmt.Sprintf("%s, %d calls, at most %d per request in flight", run, len(op.Compose.Calls), op.Compose.Parallelism)
			out = append(out, Capability{rpc, "query-" + op.Compose.Shape, Generated, detail})
		}
		if p.ConnectGo() && op.Kind == "command" {
			out = append(out, Capability{rpc, "command-form", Generated, "host must mount the form, select editable fields, bind context and enforce authorization"})
		}
		if op.DeliveryGuard != "" {
			if p.GoModule() {
				out = append(out,
					Capability{rpc, "delivery_guard", Generated, "Kratos access middleware after successful unary handler, before delivery"},
					Capability{rpc, "delivery_predicate", ApplicationRequired, "bind middleware and implement " + op.DeliveryGuard})
			} else {
				out = append(out, Capability{rpc, "delivery_guard", Unsupported, "requires a Go server with application middleware"})
			}
		}
		view := func(feature, detail string) {
			if !p.ConnectGo() {
				out = append(out, Capability{rpc, feature, Unsupported, "requires the fullstack Connect-Query provider"})
				return
			}
			for _, id := range op.Invalidates {
				if !views[id] {
					out = append(out, Capability{rpc, feature, Unsupported, fmt.Sprintf("view %q outside the generated SDK", id)})
					return
				}
			}
			out = append(out, Capability{rpc, feature, Generated, detail})
		}
		if op.View != "" {
			view("view", op.View)
		}
		if len(op.Invalidates) > 0 {
			view("invalidates", strings.Join(op.Invalidates, ", "))
		}
	}
	return out
}
