package server

import (
	"context"
	"errors"
	"testing"

	"example.com/demo/internal/biz"
	"github.com/go-kratos/kratos/v3/transport"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type headers struct{ transport.Header }

func (headers) Get(string) string { return "" }

type route struct {
	transport.Transporter
	op string
}

func (r route) Operation() string             { return r.op }
func (route) RequestHeader() transport.Header { return headers{} }

type userKey struct{}
type catalog struct {
	biz.Catalog
	calls string
	deny  bool
	rpc   biz.RPCInfo
}

func (c *catalog) Access(ctx context.Context, _ protoreflect.Message, _, _ string) (context.Context, error) {
	c.calls += "A"
	c.rpc, _ = biz.LookupRPC(ctx, "article.v1.PingRequest")
	return context.WithValue(ctx, userKey{}, c), nil
}
func (c *catalog) Recheck(context.Context, protoreflect.Message) error { c.calls += "R"; return nil }

var denied = errors.New("revoked")

func (c *catalog) CheckRead(ctx context.Context, in, out protoreflect.Message) error {
	c.calls += "G"
	if ctx.Value(userKey{}) != c || in.Interface().(*wrapperspb.StringValue).Value != "request" || out.Interface().(*wrapperspb.StringValue).Value != "result" {
		panic("incorrect delivery context")
	}
	if c.deny {
		return denied
	}
	return nil
}

func TestAccess(t *testing.T) {
	for _, tc := range []struct {
		op, calls           string
		deny, fail, noReply bool
	}{
		{"Read", "AHRG", false, false, false},
		{"Preview", "AHRG", true, false, false},
		{"Read", "AH", false, true, false},
		{"Read", "AHR", false, false, true},
		{"Public", "AHR", true, false, false},
	} {
		app := &catalog{deny: tc.deny}
		ctx := transport.NewServerContext(context.Background(), route{op: "/article.v1.ArticleService/" + tc.op})
		result := wrapperspb.String("result")
		handler := access(app)(func(context.Context, any) (any, error) {
			app.calls += "H"
			if tc.fail {
				return result, denied
			}
			if tc.noReply {
				return (*wrapperspb.StringValue)(nil), nil
			}
			return result, nil
		})
		got, err := handler(ctx, wrapperspb.String("request"))
		if app.rpc.Method != tc.op || app.rpc.Public != (tc.op == "Public") {
			t.Fatalf("incorrect operation for shared input %s: %+v", tc.op, app.rpc)
		}
		if app.calls != tc.calls {
			t.Fatalf("%+v: calls %s", tc, app.calls)
		}
		if tc.fail || tc.noReply || tc.deny && tc.op != "Public" {
			if got != nil || err == nil || !tc.noReply && !errors.Is(err, denied) {
				t.Fatalf("failure leaked reply or lost error: %v %v", got, err)
			}
		} else if got != result || err != nil {
			t.Fatalf("unexpected result: %v %v", got, err)
		}
	}
}

func TestRPCBindingRejectsAmbiguousAndMismatchedInput(t *testing.T) {
	for _, ctx := range []context.Context{
		t.Context(),
		biz.WithRPCOperation(t.Context(), ""),
		biz.WithRPCOperation(t.Context(), "/other.ArticleService/Public"),
	} {
		if op, ok := biz.LookupRPC(ctx, "article.v1.PingRequest"); ok || op.Public {
			t.Fatalf("unbound request matched %+v", op)
		}
	}
	ctx := biz.WithRPCOperation(t.Context(), "/article.v1.ArticleService/Public")
	if op, ok := biz.LookupRPC(ctx, "other.PingRequest"); ok || op.Public {
		t.Fatalf("wrong input matched public path %+v", op)
	}
}
