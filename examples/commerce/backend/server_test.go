package backend_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	orderbiz "example.com/commerce/backend/internal/biz/order"
	userbiz "example.com/commerce/backend/internal/biz/user"
	gendb "example.com/commerce/gen/go/db"
	sfgen "example.com/commerce/gen/go/sf"
	orderv1sf "example.com/commerce/gen/go/sf/order/v1"
	userv1sf "example.com/commerce/gen/go/sf/user/v1"
)

func setupTestServer(t *testing.T) (*httptest.Server, *sfgen.InProcessBus, *bytes.Buffer, *userbiz.Biz, *orderbiz.Biz) {
	t.Helper()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	sqlDB, err := sfgen.OpenSQLite(":memory:", "../schema/db/schema.sql")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	queries := gendb.New(sqlDB)
	cacheStore := sfgen.NewLRUCache(128)
	limiter := sfgen.NewTokenBucketLimiter(128)
	idemStore := sfgen.NewLRUIdempotencyStore(128, time.Hour)
	bus := sfgen.NewInProcessBus(logger)

	uBiz := userbiz.New(queries, userv1sf.NewUserServiceEventPublisher(bus), cacheStore)
	uClient := userv1sf.NewInProcessUserServiceInternalClient(uBiz)
	oBiz := orderbiz.New(sqlDB, queries, uClient, orderv1sf.NewOrderServiceEventPublisher(bus), cacheStore)

	srv, err := sfgen.NewConnectServer()
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	userv1sf.RegisterUserService(srv, uBiz, userv1sf.UserServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})
	orderv1sf.RegisterOrderService(srv, oBiz, orderv1sf.OrderServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})

	handler, err := sfgen.BuildHTTPHandler(srv, "../gen/openapi/openapi.yaml", sfgen.NewDemoAuthenticator(), logger)
	if err != nil {
		t.Fatalf("build handler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts, bus, &logBuf, uBiz, oBiz
}

func TestGeneratedContractPolicies(t *testing.T) {
	_, _, _, uBiz, oBiz := setupTestServer(t)
	userv1sf.VerifyUserServiceRBACPolicy(t, uBiz)
	orderv1sf.VerifyOrderServiceRBACPolicy(t, oBiz)
}

func TestCommerce_EndToEnd(t *testing.T) {
	ts, bus, logBuf, _, _ := setupTestServer(t)
	client := ts.Client()

	// Protovalidate rejects bad email
	resp, err := doJSON(client, http.MethodPost, ts.URL+"/v1/users",
		`{"displayName":"A","email":"not-an-email","role":"admin"}`, map[string]string{"X-Demo-Role": "admin"})
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 from protovalidate, got %v %d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// RBAC rejects viewer on CreateUser
	validUser := `{"displayName":"Alice Chen","email":"alice.secret@example.com","phone":"13800138000","role":"operator"}`
	resp, err = doJSON(client, http.MethodPost, ts.URL+"/v1/users", validUser, map[string]string{"X-Demo-Role": "viewer"})
	if err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer, got %v %d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Create user with Idempotency-Key
	resp, err = doJSON(client, http.MethodPost, ts.URL+"/v1/users", validUser, map[string]string{
		"X-Demo-Role": "admin", "Idempotency-Key": "user-idem-1",
	})
	rawUser, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("create user failed: %v %d %s", err, resp.StatusCode, string(rawUser))
	}
	var userResp struct{ User struct{ ID string `json:"id"` } `json:"user"` }
	_ = json.Unmarshal(rawUser, &userResp)

	// Replay returns X-Idempotency-Replay: true
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/users", validUser, map[string]string{
		"X-Demo-Role": "admin", "Idempotency-Key": "user-idem-1",
	})
	_ = resp.Body.Close()
	if resp.Header.Get("X-Idempotency-Replay") != "true" {
		t.Fatalf("expected X-Idempotency-Replay=true, got %q", resp.Header.Get("X-Idempotency-Replay"))
	}

	// PII redaction
	if strings.Contains(logBuf.String(), "alice.secret@example.com") || !strings.Contains(logBuf.String(), "a***@example.com") {
		t.Fatalf("PII masking failed: %s", logBuf.String())
	}

	// Create order over ConnectRPC JSON
	orderBody, _ := json.Marshal(map[string]any{
		"userId": userResp.User.ID, "customerEmail": "buyer@example.com", "currency": "USD", "note": "first order",
		"items": []map[string]any{{"skuId": "SKU-1", "skuName": "Pro Plan", "quantity": 2, "unitPriceCents": "2900"}},
	})
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/order.v1.OrderService/CreateOrder", string(orderBody), map[string]string{
		"X-Demo-Role": "operator", "Connect-Protocol-Version": "1",
	})
	rawOrder, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create order failed: %d %s", resp.StatusCode, string(rawOrder))
	}
	var orderResp struct {
		Order struct {
			ID         string `json:"id"`
			TotalCents string `json:"totalCents"`
		} `json:"order"`
	}
	_ = json.Unmarshal(rawOrder, &orderResp)
	if orderResp.Order.TotalCents != "5800" {
		t.Fatalf("expected totalCents=5800, got %q", orderResp.Order.TotalCents)
	}

	// Cache MISS -> HIT
	resp, _ = doJSON(client, http.MethodGet, ts.URL+"/v1/orders/"+orderResp.Order.ID, "", map[string]string{"X-Demo-Role": "viewer"})
	_ = resp.Body.Close()
	if resp.Header.Get("X-Cache") != "MISS" {
		t.Fatalf("expected MISS, got %q", resp.Header.Get("X-Cache"))
	}
	resp, _ = doJSON(client, http.MethodGet, ts.URL+"/v1/orders/"+orderResp.Order.ID, "", map[string]string{"X-Demo-Role": "viewer"})
	_ = resp.Body.Close()
	if resp.Header.Get("X-Cache") != "HIT" {
		t.Fatalf("expected HIT, got %q", resp.Header.Get("X-Cache"))
	}

	// Domain events
	topics := map[string]bool{}
	for _, r := range bus.History() {
		topics[r.Topic] = true
	}
	if !topics["user.v1.UserCreatedEvent"] || !topics["order.v1.OrderCreatedEvent"] {
		t.Fatalf("missing events: %+v", topics)
	}
}

func doJSON(c *http.Client, method, url, body string, headers map[string]string) (*http.Response, error) {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		return nil, err
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return c.Do(req)
}
