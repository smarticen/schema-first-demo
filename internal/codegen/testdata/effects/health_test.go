package biz

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	pb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// An existing client can predate the addition of List or Watch. Its package
// only needs message bindings and the one generated unary method signature.
type checkOnly struct{}

func (checkOnly) Check(context.Context, *pb.HealthCheckRequest, ...grpc.CallOption) (*pb.HealthCheckResponse, error) {
	return &pb.HealthCheckResponse{Status: pb.HealthCheckResponse_NOT_SERVING}, nil
}

func TestImportedService(t *testing.T) {
	// The normal test runs entirely in memory. The same generated code can
	// optionally exercise an independent Python implementation on loopback.
	addr := os.Getenv("SF_TEST_GRPC_HEALTH_ADDR")
	opts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	if addr == "" {
		addr = "in-memory"
		lis := bufconn.Listen(1 << 20)
		server := grpc.NewServer()
		defer server.Stop()
		provider := health.NewServer()
		provider.SetServingStatus("catalog", pb.HealthCheckResponse_SERVING)
		pb.RegisterHealthServer(server, provider)
		go server.Serve(lis)
		opts = append(opts, grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}))
	} else if host, _, err := net.SplitHostPort(addr); err != nil || host != "127.0.0.1" {
		t.Fatal("use an isolated loopback service")
	}
	conn, err := grpc.NewClient("passthrough:///"+addr, opts...)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var monitor MonitorEffects
	monitor.BindCheckGRPC(pb.NewHealthClient(conn))
	req := &pb.HealthCheckRequest{Service: "catalog"}
	resp, err := monitor.Check(ctx, req)
	if err != nil || resp.GetStatus() != pb.HealthCheckResponse_SERVING {
		t.Fatal(resp, err)
	}
	req.Service = "unregistered"
	if resp, err = monitor.Check(ctx, req); resp != nil || status.Code(err) != codes.NotFound {
		t.Fatal(resp, err)
	}
	monitor.BindCheckGRPC(checkOnly{})
	if resp, err = monitor.Check(ctx, req); err != nil || resp.GetStatus() != pb.HealthCheckResponse_NOT_SERVING {
		t.Fatal(resp, err)
	}
	monitor.BindCheckGRPC(nil)
	if _, err := monitor.Check(ctx, req); !errors.Is(err, ErrEffectUnavailable) {
		t.Fatal(err)
	}
}
