// Package apphost starts the Kratos servers and their local workers.
package apphost

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"

	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
	"github.com/go-kratos/kratos/v3/log"
	"github.com/go-kratos/kratos/v3/transport"
)

var id, _ = os.Hostname()

// New prepares worker transports before opening the network listeners.
func New(name, version string, logger *slog.Logger, servers ...transport.Server) *kratos.App {
	return kratos.New(
		kratos.ID(id),
		kratos.Name(name),
		kratos.Version(version),
		kratos.Metadata(map[string]string{}),
		kratos.Logger(logger),
		// Kratos starts transports concurrently. Prepare local workers before
		// HTTP or gRPC can accept requests with short admission deadlines.
		kratos.BeforeStart(func(ctx context.Context) error {
			var prepared []transport.Server
			for _, srv := range servers {
				rt, ok := srv.(interface{ PrepareWorkers(context.Context) error })
				if !ok {
					continue
				}
				if err := rt.PrepareWorkers(ctx); err != nil {
					// Kratos does not call Stop when a before-start hook fails.
					for i := len(prepared) - 1; i >= 0; i-- {
						err = errors.Join(err, prepared[i].Stop(context.WithoutCancel(ctx)))
					}
					return err
				}
				prepared = append(prepared, srv)
			}
			return nil
		}),
		kratos.Server(servers...),
	)
}

// Run loads the service configuration and releases resources after shutdown.
func Run(name, version string, cfg any, build func(*slog.Logger) (*kratos.App, func(), error)) {
	flagconf := flag.String("conf", "./configs", "configuration directory")
	flag.Parse()
	logger := log.NewLogger(
		slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelInfo,
		}),
		log.WithExtractor(tracing.TraceAttrs),
	).With(
		slog.String("service.id", id),
		slog.String("service.name", name),
		slog.String("service.version", version),
	)
	log.SetDefault(logger)
	c := config.New(
		config.WithSource(
			file.NewSource(*flagconf),
			env.NewSource("KRATOS"),
		),
	)
	defer func() { _ = c.Close() }()

	if err := c.Load(); err != nil {
		panic(err)
	}

	if err := c.Scan(cfg); err != nil {
		panic(err)
	}

	app, cleanup, err := build(logger)
	if err != nil {
		panic(err)
	}
	defer cleanup()

	if err := app.Run(); err != nil {
		panic(err)
	}
}
