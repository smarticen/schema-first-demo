package biz

import (
	"context"
	"errors"
	"testing"
	"time"

	pb "google.golang.org/protobuf/types/known/wrapperspb"
)

func TestQuote(t *testing.T) {
	calls := 0
	denied := errors.New("denied")
	effects := CheckoutEffects{QuoteHandler: func(ctx context.Context, in *pb.StringValue) (*pb.Int64Value, error) {
		calls++
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 5*time.Second {
			t.Fatal("missing schema deadline")
		}
		switch in.Value {
		case "free":
			return pb.Int64(0), nil
		case "empty":
			return nil, nil
		default:
			return pb.Int64(42), denied
		}
	}}
	ctx := t.Context()
	if out, err := effects.Quote(ctx, pb.String("free")); err != nil || out == nil || out.Value != 0 {
		t.Fatal(out, err)
	}
	if out, err := effects.Quote(ctx, pb.String("private")); out != nil || !errors.Is(err, denied) {
		t.Fatal(out, err)
	}
	if _, err := effects.Quote(ctx, pb.String("empty")); err == nil {
		t.Fatal("missing response accepted")
	}
	if _, err := effects.Quote(ctx, nil); err == nil {
		t.Fatal("missing input accepted")
	}
	child, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := effects.Quote(child, pb.String("free")); !errors.Is(err, context.Canceled) || calls != 3 {
		t.Fatal(err, calls)
	}
}
