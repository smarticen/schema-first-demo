package domain

import (
	"github.com/google/wire"
)

// ProviderSet wires the domain and worker dependencies.
var ProviderSet = wire.NewSet(
	NewEventBus,
	NewApplicationRuntimes,
	NewTodoUsecase,
	wire.Bind(new(TodoActions), new(*TodoUsecase)),
)

// Dependencies contains the services and persistence ports available to the
// application. Wire builds them before entering the application constructor.
type Dependencies struct {
	Events *EventBus

	Todo     TodoActions
	TodoRepo TodoRepo
}

type Factory func(Dependencies) Application

func ProvideApplication(build Factory, deps Dependencies) Application {
	return build(deps)
}
