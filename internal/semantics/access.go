package semantics

import "slices"

// ForeignGrant names a permission or role that this policy never declares.
// An authenticated caller with unrelated grants must still be denied.
func (p Policy) ForeignGrant() string {
	name := "sf_probe_other"
	for slices.Contains(p.Permissions, name) || slices.Contains(p.Roles, name) {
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
