package data

import (
	"example.com/todo/internal/domain"
	"github.com/google/wire"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(
	NewData,
	wire.Bind(new(domain.Transaction), new(*Data)),
	NewTodoRepo,
)
