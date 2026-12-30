package main

import (
	"log/slog"
	"os"

	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/web"
	bootstrap "example.com/wiki/cmd/server"
	gen "example.com/wiki/internal/biz"
)

func main() {
	if err := runAsWriter(start); err != nil {
		slog.Error("Wiki database writer admission failed", "err", err)
		os.Exit(1)
	}
}

func start(admit writerAdmission) {
	bootstrap.Run(func(d gen.Dependencies) gen.Application {
		// Recovery, workers and endpoints all depend on exclusive writer admission.
		admit(acquireDatabaseWriter(d.Statements))
		return biz.Build(d)
	}, web.Files())
}
