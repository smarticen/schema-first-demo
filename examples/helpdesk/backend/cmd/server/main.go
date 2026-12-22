package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	ticketbiz "example.com/helpdesk/backend/internal/biz/ticket"
	gendb "example.com/helpdesk/gen/go/db"
	sfgen "example.com/helpdesk/gen/go/sf"
	ticketv1sf "example.com/helpdesk/gen/go/sf/ticket/v1"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	addr := envOr("LISTEN_ADDR", ":8081")
	dsn := envOr("SQLITE_DSN", "backend/data/helpdesk.db")
	schemaPath := envOr("SCHEMA_SQL", "schema/db/schema.sql")
	openAPIPath := envOr("OPENAPI_YAML", "gen/openapi/openapi.yaml")

	sqlDB, err := sfgen.OpenSQLite(dsn, schemaPath)
	if err != nil {
		logger.Error("open db failed", "err", err)
		os.Exit(1)
	}
	defer func() { _ = sqlDB.Close() }()

	queries := gendb.New(sqlDB)
	cacheStore := sfgen.NewLRUCache(1024)
	limiter := sfgen.NewTokenBucketLimiter(4096)
	idemStore := sfgen.NewLRUIdempotencyStore(4096, 24*time.Hour)
	eventBus := sfgen.NewInProcessBus(logger)

	ticketUsecase := ticketbiz.New(queries, ticketv1sf.NewTicketServiceEventPublisher(eventBus), cacheStore)
	srv, err := sfgen.NewConnectServer()
	if err != nil {
		logger.Error("connect server init failed", "err", err)
		os.Exit(1)
	}
	ticketv1sf.RegisterTicketService(srv, ticketUsecase, ticketv1sf.TicketServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})

	handler, err := sfgen.BuildHTTPHandler(srv, openAPIPath, sfgen.NewDemoAuthenticator(), logger)
	if err != nil {
		logger.Error("build http handler failed", "err", err)
		os.Exit(1)
	}
	logger.Info("helpdesk server listening", "addr", addr, "db", dsn)
	if err := http.ListenAndServe(addr, handler); err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}
}

func envOr(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
