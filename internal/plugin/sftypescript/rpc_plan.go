package sftypescript

import (
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"
)

// NodeRPCs excludes SDK-only services. Use the handler template's own filter
// to distinguish generated starter methods from editable RPCs.
func (p ServicePlan) NodeRPCs(app plugin.Application) ([]codegen.RPCPlan, error) {
	starters := make(map[string]*resourceModel)
	symbols := make(exports)
	for _, r := range app.Resources {
		svc := app.Arch.CellByFullName[r.FullName].Descriptor()
		item, err := resourceBinding(svc, r, symbols, true)
		if err != nil {
			return nil, err
		}
		starters[r.FullName] = item
	}
	out := []codegen.RPCPlan{}
	for _, c := range app.Arch.Cells {
		if !p.hosted[c.FullName] {
			continue
		}
		methods := c.Descriptor().Methods()
		for i := range methods.Len() {
			md := methods.Get(i)
			rpc := codegen.PlanRPC(md)
			if starter := starters[c.FullName]; starter != nil {
				m := method{Name: codegen.ESMethod(string(md.Name()))}
				if len(starter.customMethods([]method{m})) == 0 {
					rpc.Handler = "starter"
				}
			}
			out = append(out, rpc)
		}
	}
	return out, nil
}
