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

	ticketbiz "example.com/helpdesk/backend/internal/biz/ticket"
	gendb "example.com/helpdesk/gen/go/db"
	sfgen "example.com/helpdesk/gen/go/sf"
	ticketv1sf "example.com/helpdesk/gen/go/sf/ticket/v1"
)

func setupTestServer(t *testing.T) (*httptest.Server, *sfgen.InProcessBus, *bytes.Buffer, *ticketbiz.Biz) {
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

	tBiz := ticketbiz.New(queries, ticketv1sf.NewTicketServiceEventPublisher(bus), cacheStore)
	srv, err := sfgen.NewConnectServer()
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	ticketv1sf.RegisterTicketService(srv, tBiz, ticketv1sf.TicketServiceDeps{
		Cache: cacheStore, RateLimiter: limiter, Idempotency: idemStore, Logger: logger,
	})
	handler, err := sfgen.BuildHTTPHandler(srv, "../gen/openapi/openapi.yaml", sfgen.NewDemoAuthenticator(), logger)
	if err != nil {
		t.Fatalf("build handler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts, bus, &logBuf, tBiz
}

func TestGeneratedContractPolicies(t *testing.T) {
	_, _, _, tBiz := setupTestServer(t)
	ticketv1sf.VerifyTicketServiceRBACPolicy(t, tBiz)
}

func TestHelpdesk_EndToEnd(t *testing.T) {
	ts, bus, logBuf, _ := setupTestServer(t)
	client := ts.Client()

	// 1. Public endpoint allows anonymous caller (no role header)
	resp, err := doJSON(client, http.MethodGet, ts.URL+"/v1/status", "", nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on public /v1/status, got %v %d", err, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 2. Non-public endpoint rejects anonymous caller (401)
	validTicket := `{"title":"Login timeout","description":"SSO hangs on redirect","reporterEmail":"vip.user@example.com","priority":"HIGH"}`
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/tickets", validTicket, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for anonymous CreateTicket, got %d", resp.StatusCode)
	}

	// 3. Viewer lacks ticket:write (403)
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/tickets", validTicket, map[string]string{"X-Demo-Role": "viewer"})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer CreateTicket, got %d", resp.StatusCode)
	}

	// 4. CEL priority rule rejects invalid priority
	badPriority := `{"title":"Bad prio","description":"Testing CEL rule","reporterEmail":"a@b.com","priority":"CRITICAL"}`
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/tickets", badPriority, map[string]string{"X-Demo-Role": "operator"})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 from CEL priority check, got %d", resp.StatusCode)
	}

	// 5. Create ticket over REST POST /v1/tickets
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/tickets", validTicket, map[string]string{
		"X-Demo-Role": "operator", "Idempotency-Key": "tk-1",
	})
	rawTicket, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create ticket failed: %d %s", resp.StatusCode, string(rawTicket))
	}
	var tr struct{ Ticket struct{ ID string `json:"id"` } `json:"ticket"` }
	_ = json.Unmarshal(rawTicket, &tr)

	// 6. Verify PII masking in audit logs
	if strings.Contains(logBuf.String(), "vip.user@example.com") || !strings.Contains(logBuf.String(), "v***@example.com") {
		t.Fatalf("PII masking failed: %s", logBuf.String())
	}

	// 7. Add comment
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/tickets/"+tr.Ticket.ID+"/comments",
		`{"author":"Support Bot","body":"Investigating SSO callback"}`, map[string]string{"X-Demo-Role": "operator"})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add comment failed: %d", resp.StatusCode)
	}

	// 8. Cache MISS -> HIT on GetTicket
	resp, _ = doJSON(client, http.MethodGet, ts.URL+"/v1/tickets/"+tr.Ticket.ID, "", map[string]string{"X-Demo-Role": "viewer"})
	_ = resp.Body.Close()
	if resp.Header.Get("X-Cache") != "MISS" {
		t.Fatalf("expected MISS, got %q", resp.Header.Get("X-Cache"))
	}
	resp, _ = doJSON(client, http.MethodGet, ts.URL+"/v1/tickets/"+tr.Ticket.ID, "", map[string]string{"X-Demo-Role": "viewer"})
	_ = resp.Body.Close()
	if resp.Header.Get("X-Cache") != "HIT" {
		t.Fatalf("expected HIT, got %q", resp.Header.Get("X-Cache"))
	}

	// 9. Illegal transition OPEN -> CLOSED returns failed_precondition (HTTP 400 per gRPC-HTTP mapping) with X-Error-Code header
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/tickets/"+tr.Ticket.ID+"/transition",
		`{"targetStatus":"TICKET_STATUS_CLOSED"}`, map[string]string{"X-Demo-Role": "operator"})
	errBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.Header.Get("X-Error-Code") != "TICKET_ERROR_CODE_INVALID_TRANSITION" {
		t.Fatalf("expected X-Error-Code=TICKET_ERROR_CODE_INVALID_TRANSITION, got status=%d code=%q body=%s",
			resp.StatusCode, resp.Header.Get("X-Error-Code"), string(errBody))
	}

	// 10. Legal transition OPEN -> RESOLVED emits TicketResolvedEvent
	resp, _ = doJSON(client, http.MethodPost, ts.URL+"/v1/tickets/"+tr.Ticket.ID+"/transition",
		`{"targetStatus":"TICKET_STATUS_RESOLVED"}`, map[string]string{"X-Demo-Role": "operator"})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("transition to RESOLVED failed: %d", resp.StatusCode)
	}

	topics := map[string]bool{}
	for _, r := range bus.History() {
		topics[r.Topic] = true
	}
	if !topics["ticket.v1.TicketOpenedEvent"] || !topics["ticket.v1.TicketResolvedEvent"] {
		t.Fatalf("missing domain events: %+v", topics)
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
