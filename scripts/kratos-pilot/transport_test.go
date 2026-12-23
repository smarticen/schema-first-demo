package pilot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"buf.build/go/protovalidate"
	item "example.org/pilot/gen/go/proto/item/v1"
	"github.com/go-kratos/kratos/v3"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware/metadata"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport"
	kg "github.com/go-kratos/kratos/v3/transport/grpc"
	kh "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Test fixture only. No database or production identity provider.
type fixture struct {
	item.UnimplementedItemServiceServer
}

func (fixture) GetHealthInfo(context.Context, *item.GetHealthInfoRequest) (*item.GetHealthInfoResponse, error) {
	return &item.GetHealthInfoResponse{Service: "pilot", ItemCount: 42}, nil
}
func (fixture) CreateItem(ctx context.Context, req *item.CreateItemRequest) (*item.CreateItemResponse, error) {
	tr, ok := transport.FromServerContext(ctx)
	if !ok || tr.RequestHeader().Get("Authorization") != "Bearer demo:operator" {
		return nil, kerrors.Unauthorized("AUTH_REQUIRED", "authentication required")
	}
	return &item.CreateItemResponse{Item: &item.Item{Title: req.Title, OwnerEmail: req.OwnerEmail}}, nil
}
func TestTransports(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	valid := validate.Validator(func(v any) error {
		if protovalidate.Validate(v.(proto.Message)) != nil {
			return errors.New("invalid request")
		}
		return nil
	})
	const bind = "127.0.0.1:0"
	h := kh.NewServer(kh.Address(bind), kh.Timeout(3*time.Second),
		kh.Middleware(recovery.Recovery(), metadata.Server(), valid),
		kh.NotFoundHandler(http.NotFoundHandler()),
		kh.RequestDecoder(func(r *http.Request, v any) error {
			b, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
			if err != nil || protojson.Unmarshal(b, v.(proto.Message)) != nil {
				return kerrors.BadRequest("BAD_JSON", "invalid JSON")
			}
			return nil
		}), kh.ResponseEncoder(func(w http.ResponseWriter, _ *http.Request, v any) error {
			b, err := protojson.Marshal(v.(proto.Message))
			if err != nil {
				return err
			}
			w.Header().Set("Content-Type", "application/json")
			_, err = w.Write(b)
			return err
		}))
	g := kg.NewServer(kg.Address(bind), kg.Timeout(3*time.Second), kg.Middleware(recovery.Recovery(), metadata.Server(), valid))
	svc := fixture{}
	item.RegisterItemServiceHTTPServer(h, svc)
	item.RegisterItemServiceServer(g, svc)
	hu, err := h.Endpoint()
	check(err)
	gu, err := g.Endpoint()
	check(err)
	app := kratos.New(kratos.Name("pilot"), kratos.Server(h, g), kratos.StopTimeout(5*time.Second))
	done := make(chan error, 1)
	go func() { done <- app.Run() }()
	defer func() {
		check(app.Stop())
		select {
		case err := <-done:
			check(err)
		case <-time.After(6 * time.Second):
			t.Fatal("shutdown timeout")
		}
	}()
	client := &http.Client{Timeout: 5 * time.Second}
	const good = `{"title":"test","ownerEmail":"pilot@example.org"}`
	for _, tc := range []struct {
		path, body string
		auth       bool
		want       int
		contains   string
	}{
		{"/v1/info", "", false, 200, `"itemCount":42`},
		{"/internal/private", "", false, 404, ""},
		{"/v1/items", good, false, 401, "AUTH_REQUIRED"},
		{"/v1/items", `{"title":"a","ownerEmail":"sensitive"}`, true, 400, "invalid request"},
		{"/v1/items", good, true, 200, `"ownerEmail"`},
	} {
		method := "GET"
		if tc.body != "" {
			method = "POST"
		}
		req, err := http.NewRequest(method, hu.String()+tc.path, strings.NewReader(tc.body))
		check(err)
		req.Header.Set("Content-Type", "application/json")
		if tc.auth {
			req.Header.Set("Authorization", "Bearer demo:operator")
		}
		res, err := client.Do(req)
		check(err)
		b, err := io.ReadAll(res.Body)
		res.Body.Close()
		check(err)
		t.Log(method, tc.path, res.StatusCode)
		if res.StatusCode != tc.want || !strings.Contains(string(b), tc.contains) || strings.Contains(string(b), "sensitive") {
			t.Fatalf("unexpected response %s", b)
		}
	}
	conn, err := grpc.NewClient(gu.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	check(err)
	defer conn.Close()
	rpc := item.NewItemServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := rpc.GetHealthInfo(ctx, &item.GetHealthInfoRequest{})
	check(err)
	if info.ItemCount != 42 {
		t.Fatal(info)
	}
	_, err = rpc.CreateItem(ctx, &item.CreateItemRequest{Title: "test", OwnerEmail: "pilot@example.org"})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
	_, err = rpc.CreateItem(ctx, &item.CreateItemRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	t.Log("gRPC count=42, Unauthenticated, InvalidArgument")
}
