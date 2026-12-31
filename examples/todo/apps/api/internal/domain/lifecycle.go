package domain

import "example.com/todo/internal/workers"

// NewApplicationRuntimes is the Wire provider for NewRegistrar's variadic argument.
// The slice also permits projects to keep constructing registrars directly in tests.
func NewApplicationRuntimes(app Application) []*workers.Runtime {
	return []*workers.Runtime{workers.NewRuntime(app)}
}
