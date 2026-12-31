//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package bootstrap

import (
	"io/fs"
	"log/slog"

	"example.com/todo/internal/conf"
	"example.com/todo/internal/data"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/server"
	"example.com/todo/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// Group the layers so worker-only applications can leave the public service set empty.
func wireApp(*conf.Server, *conf.Data, *slog.Logger, domain.Factory, fs.FS) (*kratos.App, func(), error) {
	panic(wire.Build(domain.ProvideApplication, wire.Struct(new(domain.Dependencies), "*"), wire.NewSet(server.NewWebOptions, server.NewRegistrar, server.NewProtoValidator, server.NewGRPCServer, server.NewHTTPServer, data.ProviderSet, domain.ProviderSet, service.ProviderSet), newApp))
}
