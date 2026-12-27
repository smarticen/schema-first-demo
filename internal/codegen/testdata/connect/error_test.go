package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Registrar struct{ book books }
type books struct{}

func (books) Get(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	return nil, kerrors.New(409, "BOOK_CONFLICT", "busy").WithMetadata(map[string]string{
		"i18n_key": "book busy", "retryable": "true", "fault_class": "2", "secret": "private",
	})
}

func TestConnectError(t *testing.T) {
	server := http.NewServer()
	new(Registrar).registerConnect(server)
	req := httptest.NewRequest("POST", "/rpc/book.v1.BookService/Get", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)
	for key, want := range map[string]string{
		"X-Error-Reason": "BOOK_CONFLICT", "X-I18n-Key": "book busy", "X-Retryable": "true", "X-Fault-Class": "2",
	} {
		if got := w.Header().Get(key); got != want {
			t.Fatalf("%s = %q, want %q, response %s", key, got, want, w.Body)
		}
	}
	if w.Code != 409 || !strings.Contains(w.Body.String(), "aborted") || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body)
	}
	if code := connect.CodeOf(connectError(kerrors.New(409, "IDEMPOTENCY_CONFLICT", "busy"))); code != connect.CodeAlreadyExists {
		t.Fatal(code)
	}
	collision := connectError(kerrors.New(500, "IDEMPOTENCY_CONFLICT", "private")).(*connect.Error)
	if collision.Code() != connect.CodeInternal || collision.Message() != "internal server error" {
		t.Fatal("a conflicting reason must not override a server error")
	}
	unknown := connectError(kerrors.New(422, "INVALID", "secret").WithMetadata(map[string]string{
		"i18n_key": "不可见", "retryable": "1", "fault_class": "0",
	})).(*connect.Error)
	if unknown.Code() != connect.CodeUnknown || unknown.Message() != "internal server error" ||
		len(unknown.Meta()) != 1 || unknown.Meta().Get("X-Error-Reason") != "INVALID" {
		t.Fatalf("unknown status: %v %v", unknown, unknown.Meta())
	}
	for _, v := range []string{"", " x", "x ", " ", "\t", "\x00", "键", "bad\r\nX-Evil: 1", "\x7f"} {
		err := kerrors.New(500, v, "secret").WithMetadata(map[string]string{
			"i18n_key": v, "retryable": "false", "fault_class": "2\r\nX-Evil: 1",
		})
		e := connectError(err).(*connect.Error)
		if e.Message() != "internal server error" || len(e.Meta()) != 0 || e.Code() != connect.CodeInternal {
			t.Fatalf("unsafe error %q: %v %v", v, e, e.Meta())
		}
	}
}
