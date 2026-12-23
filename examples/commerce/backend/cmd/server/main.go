package main

import (
	"example.com/commerce/backend/internal/server"
	"github.com/go-kratos/kratos/v3"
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

	srv, rpc := server.New(addr, envOr("GRPC_LISTEN_ADDR", "127.0.0.1:9090"), 30*time.Second, sfgen.AuthMiddleware(sfgen.NewDemoAuthenticator()))
	userv1sf.RegisterUserService(srv, rpc, userUsecase, userv1sf.UserServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})
	orderv1sf.RegisterOrderService(srv, rpc, orderUsecase, orderv1sf.OrderServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})

	srv.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	srv.HandleFunc("/openapi.yaml", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, openAPIPath) })
	logger.Warn("development demo auth accepts unverified headers")
	if err := kratos.New(kratos.Name("commerce"), kratos.Server(srv, rpc), kratos.StopTimeout(10*time.Second)).Run(); err != nil {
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
