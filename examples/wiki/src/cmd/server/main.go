package main

import (
	"context"
	"log/slog"
	"os"

	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/web"
	"example.com/wiki/cmd/server"
	gen "example.com/wiki/internal/biz"
)

func main() {
	if err := runAsWriter(start); err != nil {
		slog.Error("Wiki SQLite writer admission failed", "err", err)
		os.Exit(1)
	}
}

func start(admit func(string, error)) {
	bootstrap.Run(func(d gen.Dependencies) gen.Application {
		// SQLite has resolved the DSN. No recovery, worker or endpoint may
		// run until this process owns the database used by the application.
		var path string
		err := d.Statements.One(context.Background(), gen.QueryDatabaseFile).Scan(&path)
		admit(path, err)
		return biz.Build(d)
	}, web.Files())
}
