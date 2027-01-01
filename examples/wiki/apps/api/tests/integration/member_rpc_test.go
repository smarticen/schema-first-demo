package integration

import (
	"context"
	"net/http"
	"testing"
	"time"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/server"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/durationpb"
)

// Construct one per call. Kratos writes response headers back to the carrier.
func memberSession(session string) khttp.CallOption {
	headers := http.Header{"Cookie": {"wiki_session=" + session}}
	return khttp.Header(&headers)
}

func expectStatus(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil || kerrors.Code(err) != code {
		t.Fatalf("got %v, expected status %d", err, code)
	}
}

// The HTTP, Connect and gRPC clients exercise the same application, sessions,
// validator and isolated database. Start the gRPC listener only when requested.
func (l liveTest) grpcWiki() pb.WikiServiceClient {
	l.Helper()
	validator, err := server.NewProtoValidator()
	checkCall(l.T, err)
	cfg := &conf.Server{Grpc: &conf.Server_GRPC{Addr: "127.0.0.1:0", Timeout: durationpb.New(20 * time.Second)}}
	srv := server.NewGRPCServer(cfg, l.registrar, l.work, validator)
	addr, err := srv.Endpoint()
	checkCall(l.T, err)
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Start(l.ctx) }()
	l.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Stop(ctx); err != nil {
			l.Error(err)
		}
		select {
		case err := <-stopped:
			if err != nil {
				l.Error(err)
			}
		case <-ctx.Done():
			l.Error(ctx.Err())
		}
	})
	conn, err := grpc.NewClient(addr.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	checkCall(l.T, err)
	l.Cleanup(func() { _ = conn.Close() })
	return pb.NewWikiServiceClient(conn)
}
