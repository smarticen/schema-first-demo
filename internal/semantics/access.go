package semantics

import "slices"

// ForeignGrant is absent both from the RPC and the application role table.
// An authenticated caller with unrelated grants must still be denied.
func (p Policy) ForeignGrant(grants []Grant) string {
	name := "sf_probe_other"
	for slices.Contains(p.Permissions, name) || slices.Contains(p.Roles, name) ||
		slices.ContainsFunc(grants, func(g Grant) bool { return g.Name == name }) {
		name += "_"
	}
	return name
}

// AccessTrial records the identity supplied to one policy challenge and
// the observed outcome on an invalid input. Code is a gRPC/Connect code,
// irrespective of the transport used by the probe.
type AccessTrial struct {
	Service, Method    string
	Authenticated      bool
	Permissions, Roles []string
	Validations, Code  int
	Reason             string
}
