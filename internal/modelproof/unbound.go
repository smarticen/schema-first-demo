package modelproof

import "schema-first-demo/internal/semantics"

// Independent of the IR catalog. The kernel rederives this list twice,
// first from the source model and then from the actual observed endpoints.
func unbound(s *semantics.Source, actors []semantics.ActorDecl, operators []semantics.Operator) []string {
	bound := make(map[string]bool)
	for _, a := range actors {
		bound[a.Service] = true
	}
	for _, op := range operators {
		bound[op.Service] = true
	}
	for _, path := range s.Routes {
		for _, stage := range path.Stages {
			bound[stage.Service] = true
		}
	}
	var gaps []string
	for _, c := range s.Cells {
		if c.LocalFile && c.Language == s.Target && (c.Internal || len(c.Descriptor.Method) == 0) && !bound[c.Name] {
			gaps = append(gaps, c.Name)
		}
	}
	return gaps
}
