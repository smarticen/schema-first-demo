package cli

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// Compile the editable hook against the generated service allow-list.
func TestGoResourceAuthentication(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Atlas and Go module dependencies")
	}
	root := t.TempDir()
	data := projectTemplateData{Name: "inventory", Target: targetGo, DB: "sqlite", GoModule: "example.com/inventory"}
	if err := newResourceApp(root, data, "order_item", "label:string"); err != nil {
		t.Fatal(err)
	}
	sf := filepath.Join(t.TempDir(), exeName("sf"))
	build := exec.CommandContext(t.Context(), "go", "build", "-o", sf, "../../cmd/sf")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build sf: %v\n%s", err, out)
	}
	gen := exec.CommandContext(t.Context(), sf, "generate", "-d", root)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("generate auth registry: %v\n%s", err, out)
	}
	putFixture(t, root, "internal/server/hooks_test.go", `package server
import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)
type request struct { khttp.Transporter; op string; req *http.Request }
func (r request) Operation() string { return r.op }
func (r request) Request() *http.Request { return r.req }
type headers struct { http.Header }
func (headers) Keys() []string { return nil }

func TestAuth(t *testing.T) {
	t.Setenv("SF_API_TOKEN", "example")
	t.Setenv("SF_DEV_LOCAL", "1")
	auth := NewServerOptions(nil).Auth
	r := httptest.NewRequest("GET", "http://localhost:8000/", nil)
	const op = "/order_item.v1.OrderItemService/GetOrderItem"
	check := func(operation, want string) {
		t.Helper()
		ctx := transport.NewServerContext(t.Context(), request{op: operation, req: r})
		p, err := auth(ctx, headers{r.Header})
		if want == "" {
			if err == nil || p.ID != "" { t.Fatalf("authorized %s: %+v", operation, p) }
		} else if err != nil || p.ID != want || !slices.Equal(p.Permissions, []string{"order_item:read", "order_item:write"}) {
			t.Fatalf("unexpected identity: %+v, %v", p, err)
		}
	}
	r.Header.Set("Authorization", "Bearer example")
	check(op, "order_item-token")
	check("/order_item.v1.OrderItemServiceExtra/GetOrderItem", "")
	check("/other.v1.OtherService/GetOther", "")
	r.Header.Del("Authorization")
	r.Header.Set("X-SF-Local", "1")
	check(op, "")
	r.RemoteAddr = "127.0.0.1:54321"
	check(op, "order_item-local")
	check("/other.v1.OtherService/GetOther", "")
	r.Header.Set("Forwarded", "for=127.0.0.1")
	check(op, "")
	r.Header.Del("Forwarded")
	r.Header.Set("Authorization", "Bearer wrong")
	check(op, "")
	r.Header.Del("Authorization")
	t.Setenv("SF_DEV_LOCAL", "0")
	auth = NewServerOptions(nil).Auth
	check(op, "")
}
`)
	cmd := exec.CommandContext(t.Context(), "go", "test", "-run", "^TestAuth$", "./internal/server")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("starter auth: %v\n%s", err, out)
	}
}
