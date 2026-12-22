package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	orderbiz "example.com/commerce/backend/internal/biz/order"
	userbiz "example.com/commerce/backend/internal/biz/user"
	gendb "example.com/commerce/gen/go/db"
	sfgen "example.com/commerce/gen/go/sf"
	orderv1sf "example.com/commerce/gen/go/sf/order/v1"
	userv1sf "example.com/commerce/gen/go/sf/user/v1"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	addr := envOr("LISTEN_ADDR", ":8080")
	dsn := envOr("SQLITE_DSN", "backend/data/commerce.db")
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

	userUsecase := userbiz.New(queries, userv1sf.NewUserServiceEventPublisher(eventBus), cacheStore)
	userClient := userv1sf.NewInProcessUserServiceInternalClient(userUsecase)
	orderUsecase := orderbiz.New(sqlDB, queries, userClient, orderv1sf.NewOrderServiceEventPublisher(eventBus), cacheStore)

	srv, err := sfgen.NewConnectServer()
	if err != nil {
		logger.Error("connect server init failed", "err", err)
		os.Exit(1)
	}
	userv1sf.RegisterUserService(srv, userUsecase, userv1sf.UserServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})
	orderv1sf.RegisterOrderService(srv, orderUsecase, orderv1sf.OrderServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})

	handler, err := sfgen.BuildHTTPHandler(srv, openAPIPath, sfgen.NewDemoAuthenticator(), logger)
	if err != nil {
		logger.Error("build http handler failed", "err", err)
		os.Exit(1)
	}
	logger.Info("commerce server listening", "addr", addr, "db", dsn)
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
