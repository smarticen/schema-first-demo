package main

import (
	"log/slog"
	"os"

	"example.com/wiki/internal/biz"
	bootstrap "example.com/wiki/internal/bootstrap"
	"example.com/wiki/internal/domain"
)

func main() {
	if err := runAsWriter(start); err != nil {
		slog.Error("Wiki database writer admission failed", "err", err)
		os.Exit(1)
	}
}

func start(admit writerAdmission) {
	bootstrap.Run(func(d domain.Dependencies) domain.Application {
		// Recovery, workers and endpoints all depend on exclusive writer admission.
		admit(acquireDatabaseWriter(d.Statements))
		return biz.Build(d)
	}, webAssets())
}
