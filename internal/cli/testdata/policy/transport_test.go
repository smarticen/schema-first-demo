package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	gateway "example.com/fixture/api/gateway/v1"
	shared "example.com/fixture/api/shared/v1"
	"example.com/fixture/internal/conf"
	"example.com/fixture/internal/service"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const procedure = "/gateway.v1.GatewayService/"

func TestSharedPolicyTransports(t *testing.T) {
	var logs bytes.Buffer
	opts := &ServerOptions{
		Logger: slog.New(slog.NewJSONHandler(&logs, nil)),
		Auth: func(_ context.Context, h transport.Header) (AuthPrincipal, error) {
			if h.Get("Authorization") != "Bearer example" {
				return AuthPrincipal{}, errors.New("denied")
			}
			return AuthPrincipal{ID: "alice", Permissions: []string{"gateway:read", "gateway:write"}}, nil
		},
	}
	handler := service.NewGatewayService()
	reg := NewRegistrar(opts, handler)
	validator, err := NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	cfg := &conf.Server{Http: &conf.Server_HTTP{}, Grpc: &conf.Server_GRPC{Addr: "127.0.0.1:0"}}
	web := httptest.NewServer(NewHTTPServer(cfg, reg, validator))
	defer web.Close()
	rpc := NewGRPCServer(cfg, reg, validator)
	endpoint, err := rpc.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- rpc.Start(t.Context()) }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := rpc.Stop(ctx); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	conn, err := grpc.NewClient(endpoint.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := gateway.NewGatewayServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	call := func(path, payload string, auth bool, want int) http.Header {
		t.Helper()
		method := http.MethodPost
		if payload == "" {
			method = http.MethodGet
		}
		req, err := http.NewRequestWithContext(ctx, method, web.URL+path, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		if auth {
			req.Header.Set("Authorization", "Bearer example")
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("Idempotency-Key", "shared")
		res, err := web.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s: HTTP %d, %s, %v", path, res.StatusCode, raw, err)
		}
		return res.Header
	}
	input := &shared.Input{Id: "sample", Email: "身份@example.invalid", Secrets: []string{"sensitive"}, Nested: &shared.Input_Nested{Password: "unsafe"}}
	const body = `{"id":"sample","email":"身份@example.invalid","secrets":["sensitive"],"nested":{"password":"unsafe"}}`
	call("/v1/items", body, false, 401)
	call("/rpc"+procedure+"Save", body, false, 401)
	if _, err := client.Save(ctx, input); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("gRPC unauthenticated: %v", err)
	}
	if handler.Writes.Load() != 0 {
		t.Fatal("anonymous write reached handler")
	}
	call("/v1/items", body, true, 200)
	h := call("/rpc"+procedure+"Save", body, true, 200)
	if h.Get("X-Idempotency-Replay") != "true" {
		t.Fatalf("missing Connect replay: %v", h)
	}
	authorized := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer example", "idempotency-key", "shared")
	var md metadata.MD
	if _, err := client.Save(authorized, input, grpc.Header(&md)); err != nil {
		t.Fatal(err)
	}
	if len(md.Get("x-idempotency-replay")) != 1 || handler.Writes.Load() != 1 {
		t.Fatalf("gRPC replay: %v, writes %d", md, handler.Writes.Load())
	}
	call("/rpc"+procedure+"Save", `{"id":"different"}`, true, 409)
	if got := call("/rpc"+procedure+"Read", body, true, 200).Get("X-Cache"); got != "MISS" {
		t.Fatalf("first read %q", got)
	}
	// A replay doesn't mutate state. It must not evict the cached result.
	call("/v1/items", body, true, 200)
	call("/rpc"+procedure+"Read", body, false, 401)
	if _, err := client.Read(authorized, input, grpc.Header(&md)); err != nil {
		t.Fatal(err)
	}
	if got := md.Get("x-cache"); len(got) != 1 || got[0] != "HIT" {
		t.Fatalf("gRPC cache %v", md)
	}
	if got := call("/v1/items/sample", "", true, 200).Get("X-Cache"); got != "HIT" || handler.Reads.Load() != 1 {
		t.Fatalf("REST cache %q, calls %d", got, handler.Reads.Load())
	}
	call("/rpc"+procedure+"Preview", body, false, 200)
	raw := logs.String()
	if strings.Count(raw, procedure+"Read") != 4 || strings.Count(raw, procedure+"Save") != 8 || strings.Contains(raw, "Preview") {
		t.Fatalf("audit coverage: %s", raw)
	}
	if !strings.Contains(raw, "[REDACTED]") {
		t.Fatalf("redaction marker missing: %s", raw)
	}
	for _, rawValue := range []string{"example.invalid", "身份", "unsafe", "sensitive", "sample"} {
		if strings.Contains(raw, rawValue) {
			t.Fatalf("audit leaked %q: %s", rawValue, raw)
		}
	}
	redacted := shared.RedactInput(input)
	if redacted["nested"] != "[REDACTED]" || redacted["related"] != "[REDACTED]" || shared.RedactInput_Nested(input.Nested)["password"] != "[REDACTED]" {
		t.Fatalf("nested redaction: %v", redacted)
	}

	watch := connect.NewClient[shared.Input, shared.Result](web.Client(), web.URL+"/rpc"+procedure+"Watch")
	stream, err := watch.CallServerStream(ctx, connect.NewRequest(input))
	if err == nil {
		stream.Receive()
		err = stream.Err()
	}
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("anonymous Connect stream: %v", err)
	}
	gs, err := client.Watch(ctx, input)
	if err == nil {
		_, err = gs.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("anonymous gRPC stream: %v", err)
	}
	req := connect.NewRequest(input)
	req.Header().Set("Authorization", "Bearer example")
	stream, err = watch.CallServerStream(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if !stream.Receive() || stream.Msg().Value != "sample" || stream.Receive() || stream.Err() != nil {
		t.Fatalf("authorized Connect stream: %v", stream.Err())
	}
	gs, err = client.Watch(authorized, input)
	if err != nil {
		t.Fatal(err)
	}
	if msg, err := gs.Recv(); err != nil || msg.GetValue() != "sample" {
		t.Fatalf("authorized gRPC stream: %v, %v", msg, err)
	}
	if _, err := gs.Recv(); err != io.EOF {
		t.Fatalf("gRPC stream ended with %v", err)
	}
}

func TestSharedPolicyPanicAndDeadline(t *testing.T) {
	mw := gateway.NewGatewayServiceMiddleware(gateway.GatewayServicePolicyConfig{
		Auth: func(ctx context.Context, _ transport.Header) (gateway.GatewayServicePrincipal, error) {
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 3*time.Second {
				t.Error("authentication did not inherit the method timeout")
			}
			return gateway.GatewayServicePrincipal{ID: "alice", Permissions: []string{"gateway:write"}}, nil
		},
	})
	calls := 0
	handle := mw(func(context.Context, any) (any, error) {
		calls++
		if calls == 1 {
			panic("owner")
		}
		return &shared.Result{}, nil
	})
	ctx := policyRequest(t.Context(), "Save", http.Header{})
	input := &shared.Input{Id: "sample"}
	func() {
		defer func() {
			if recover() != "owner" {
				t.Error("handler panic did not reach outer recovery")
			}
		}()
		_, _ = handle(ctx, input)
	}()
	if _, err := handle(ctx, input); err != nil || calls != 2 {
		t.Fatalf("immediate retry: %v with %d calls", err, calls)
	}
}

func gatewayPolicy() middleware.Middleware {
	return gateway.NewGatewayServiceMiddleware(gateway.GatewayServicePolicyConfig{
		MaxPendingWrites: 1,
		Auth: func(context.Context, transport.Header) (gateway.GatewayServicePrincipal, error) {
			return gateway.GatewayServicePrincipal{ID: "alice", Permissions: []string{"gateway:read", "gateway:write"}}, nil
		},
	})
}

// Exercise cancellation and replay directly at the middleware boundary.
type policyHeader struct{ http.Header }

func (h policyHeader) Keys() []string { return slices.Collect(maps.Keys(h.Header)) }

type policyTransport struct {
	op, key string
	reply   http.Header
}

func (p policyTransport) Kind() transport.Kind { return transport.KindHTTP }
func (p policyTransport) Endpoint() string     { return "" }
func (p policyTransport) Operation() string    { return procedure + p.op }
func (p policyTransport) RequestHeader() transport.Header {
	return policyHeader{http.Header{"Idempotency-Key": {p.key}}}
}
func (p policyTransport) ReplyHeader() transport.Header { return policyHeader{p.reply} }

func policyRequest(ctx context.Context, op string, reply http.Header) context.Context {
	return transport.NewServerContext(ctx, policyTransport{op, "shared", reply})
}

func TestPendingIdempotencyConflict(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	failed := errors.New("first call failed")
	handle := gatewayPolicy()(func(_ context.Context, req any) (any, error) {
		if req.(*shared.Input).Id == "first" {
			close(started)
			<-finish
			return nil, failed
		}
		return &shared.Result{Value: "retry"}, nil
	})
	call := func(key string, header http.Header) error {
		ctx := transport.NewServerContext(t.Context(), policyTransport{"Save", key, header})
		_, err := handle(ctx, &shared.Input{Id: "saved"})
		return err
	}
	if err := call("saved", http.Header{}); err != nil {
		t.Fatal(err)
	}
	leader := make(chan error, 1)
	go func() {
		_, err := handle(policyRequest(t.Context(), "Save", http.Header{}), &shared.Input{Id: "first"})
		leader <- err
	}()
	select {
	case <-started:
	case err := <-leader:
		t.Fatalf("missing owner: %v", err)
	}
	// A different payload must conflict while the first is still running.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	req := &shared.Input{Id: "second"}
	_, err := handle(policyRequest(ctx, "Save", http.Header{}), req)
	busy := call("new", http.Header{})
	replay := http.Header{}
	replayErr := call("saved", replay)
	close(finish)
	if leaderErr := <-leader; !errors.Is(leaderErr, failed) {
		t.Fatal(leaderErr)
	}
	if kerrors.Code(err) != 409 || kerrors.Reason(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("pending conflict: %v", err)
	}
	if kerrors.Code(busy) != 429 || kerrors.Reason(busy) != "SERVER_BUSY" || kerrors.FromError(busy).Message != "server busy" {
		t.Fatalf("expected a busy response for a new key: %v", busy)
	}
	if replayErr != nil || replay.Get("X-Idempotency-Replay") != "true" {
		t.Fatalf("busy service must still serve completed keys: %v, %v", replayErr, replay)
	}
	reply := http.Header{}
	out, err := handle(policyRequest(t.Context(), "Save", reply), req)
	if err != nil || out.(*shared.Result).Value != "retry" || reply.Get("X-Idempotency-Replay") != "" {
		t.Fatalf("failed owner did not release key: %v, %v, %v", out, err, reply)
	}
}

func TestLateWriteIsReplayableAndInvalidatesCache(t *testing.T) {
	mw := gatewayPolicy()
	value, writes := "before", 0
	read := mw(func(context.Context, any) (any, error) { return &shared.Result{Value: value}, nil })
	save := mw(func(ctx context.Context, _ any) (any, error) {
		writes++
		if writes == 1 {
			<-ctx.Done() // A non-cooperative dependency committed despite cancellation.
			value = "after"
		}
		return &shared.Result{Value: value}, nil
	})
	req := &shared.Input{Id: "sample"}
	checkRead := func(want, cache string) {
		t.Helper()
		header := http.Header{}
		got, err := read(policyRequest(t.Context(), "Read", header), req)
		if err != nil || got.(*shared.Result).Value != want || header.Get("X-Cache") != cache {
			t.Fatalf("read: %v, %v, %v", got, err, header)
		}
	}
	checkRead("before", "MISS")
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	res, err := save(policyRequest(ctx, "Save", http.Header{}), req)
	if res != nil || !errors.Is(err, context.DeadlineExceeded) || kerrors.Code(err) != 504 || status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("expired caller got %v, %v", res, err)
	}
	checkRead("after", "MISS")
	replay := http.Header{}
	got, err := save(policyRequest(t.Context(), "Save", replay), req)
	if err != nil || got.(*shared.Result).Value != "after" || replay.Get("X-Idempotency-Replay") != "true" || writes != 1 {
		t.Fatalf("late write replay: %v, %v, %v, writes=%d", got, err, replay, writes)
	}
	checkRead("after", "HIT")
}

func TestCanceledDuringValidation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	mw := gateway.NewGatewayServiceMiddleware(gateway.GatewayServicePolicyConfig{
		Validate: func(context.Context, any) error { cancel(); return nil },
	})
	handle := mw(func(context.Context, any) (any, error) {
		t.Error("canceled request reached handler")
		return nil, nil
	})
	_, err := handle(policyRequest(ctx, "Preview", http.Header{}), &shared.Input{})
	if !errors.Is(err, context.Canceled) || kerrors.Code(err) != 499 || status.Code(err) != codes.Canceled {
		t.Fatalf("validation cancellation: %v", err)
	}
}

func TestSharedPolicyCancellation(t *testing.T) {
	for _, op := range []string{"Read", "Save"} {
		t.Run(op, func(t *testing.T) {
			mw := gatewayPolicy()
			request := func(ctx context.Context) context.Context {
				return policyRequest(ctx, op, http.Header{})
			}
			entered, release := make(chan struct{}), make(chan struct{})
			original := &shared.Result{Value: "original"}
			handle := mw(func(context.Context, any) (any, error) { close(entered); <-release; return original, nil })
			input := &shared.Input{Id: "sample"}
			leader := make(chan error, 1)
			go func() { _, err := handle(request(t.Context()), input); leader <- err }()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("missing leader")
			}
			waiter := make(chan error, 1)
			waitCtx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
			defer cancel()
			go func() { _, err := handle(request(waitCtx), input); waiter <- err }()
			select {
			case err := <-waiter:
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("waiter: %v", err)
				}
			case <-time.After(time.Second):
				t.Error("waiter ignored cancellation")
			}
			close(release)
			if err := <-leader; err != nil {
				t.Fatal(err)
			}
			original.Value = "mutated"
			res, err := handle(request(t.Context()), input)
			if err != nil || res.(*shared.Result).Value != "original" {
				t.Fatalf("mutable cached response: %v, %v", res, err)
			}
		})
	}
}
