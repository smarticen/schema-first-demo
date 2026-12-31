package bootstrap

import (
	"io/fs"
	"log/slog"

	"example.com/todo/internal/apphost"

	"example.com/todo/internal/conf"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/server"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/go-kratos/kratos/v3/transport/http"

	_ "go.uber.org/automaxprocs"
)

// go build -ldflags "-X example.com/todo/internal/bootstrap.Version=x.y.z"
var (
	// Name is the name of the compiled software.
	Name = "todo"
	// Version is the version of the compiled software.
	Version string
)

func newApp(logger *slog.Logger, gs *grpc.Server, hs *http.Server, opts *server.ServerOptions) *kratos.App {
	servers := []transport.Server{gs, hs}
	if opts != nil && len(opts.ExtraServers) > 0 {
		servers = append(servers, opts.ExtraServers...)
	}
	return apphost.New(Name, Version, logger, servers...)
}

// Run starts the service with its own configuration, factory and embedded assets.
func Run(build domain.Factory, assets fs.FS) {
	var bc conf.Bootstrap
	apphost.Run(Name, Version, &bc, func(logger *slog.Logger) (*kratos.App, func(), error) {
		return wireApp(bc.Server, bc.Data, logger, build, assets)
	})
}
