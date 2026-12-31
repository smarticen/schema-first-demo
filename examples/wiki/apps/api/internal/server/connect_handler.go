package server

import (
	"context"
	"errors"
	"strconv"

	"connectrpc.com/connect"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// The browser transport uses standard Connect framing. SetOperation and
// Middleware keep the exact Kratos operation, validators and authorization.
type connectContextKey struct{}

func connectRoute(routes *http.Router, operation string, h *connect.Handler) {
	routes.POST(operation, func(c http.Context) error {
		http.SetOperation(c, operation)
		req := c.Request()
		ctx := context.WithValue(req.Context(), connectContextKey{}, c)
		h.ServeHTTP(c.Response(), req.WithContext(ctx))
		return nil
	})
}

// Keep arbitrary contract metadata out of HTTP headers. Accept printable
// ASCII without surrounding whitespace so intermediaries preserve the value.
func safeConnectHeader(value string) bool {
	if value == "" || value[0] == ' ' || value[len(value)-1] == ' ' {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < 0x20 || value[i] > 0x7e {
			return false
		}
	}
	return true
}

func connectError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, context.DeadlineExceeded)
	}
	var existing *connect.Error
	if errors.As(err, &existing) {
		return existing
	}
	e := kerrors.FromError(err)
	code := connect.Code(e.GRPCStatus().Code())
	if e.Code == 409 && e.Reason == "IDEMPOTENCY_CONFLICT" {
		code = connect.CodeAlreadyExists
	}
	message := e.Message
	if code == connect.CodeInternal || code == connect.CodeUnknown {
		message = "internal server error"
	}
	out := connect.NewError(code, errors.New(message))
	if safeConnectHeader(e.Reason) {
		out.Meta().Set("X-Error-Reason", e.Reason)
	}
	if key := e.Metadata["i18n_key"]; safeConnectHeader(key) {
		out.Meta().Set("X-I18n-Key", key)
	}
	if e.Metadata["retryable"] == "true" {
		out.Meta().Set("X-Retryable", "true")
	}
	if class, err := strconv.ParseUint(e.Metadata["fault_class"], 10, 31); err == nil && class != 0 {
		out.Meta().Set("X-Fault-Class", strconv.FormatUint(class, 10))
	}
	return out
}

func connectUnary[I, O any](routes *http.Router, op string, fn func(context.Context, *I) (*O, error)) {
	handler := connect.NewUnaryHandlerSimple(op, func(ctx context.Context, req *I) (*O, error) {
		c := ctx.Value(connectContextKey{}).(http.Context)
		res, err := c.Middleware(func(ctx context.Context, in any) (any, error) {
			return fn(ctx, in.(*I))
		})(ctx, req)
		if err != nil {
			return nil, connectError(err)
		}
		reply, ok := res.(*O)
		if !ok || reply == nil {
			return nil, connect.NewError(connect.CodeInternal, errors.New("missing response"))
		}
		return reply, nil
	}, connect.WithReadMaxBytes(4<<20), connect.WithRequireConnectProtocolHeader())
	connectRoute(routes, op, handler)
}
