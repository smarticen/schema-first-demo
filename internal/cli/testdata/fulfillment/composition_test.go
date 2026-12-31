package integration

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pb "example.org/shipping/api/fulfillment/v1"
	parts "example.org/shipping/internal/biz"
)

func ports() parts.ShippingEffects {
	return parts.ShippingEffects{
		ForecastHandler:            func(context.Context, *pb.Request) (*pb.ETA, error) { return &pb.ETA{Days: 3}, nil },
		TariffServiceGetHandler:    func(context.Context, *pb.Request) (*pb.Price, error) { return &pb.Price{Cents: 42}, nil },
		WarehouseServiceGetHandler: func(context.Context, *pb.Request) (*pb.Stock, error) { return &pb.Stock{Available: true}, nil },
		LocateHandler:              func(_ context.Context, r *pb.Request) (*pb.Zone, error) { return &pb.Zone{Code: r.Sku}, nil },
		EstimateHandler:            func(_ context.Context, z *pb.Zone) (*pb.ETA, error) { return &pb.ETA{Days: int32(len(z.Code))}, nil },
	}
}

func TestChainedReads(t *testing.T) {
	e, ctx := ports(), t.Context()
	req := &pb.Request{Sku: "north"}
	y, err := e.ComposeDelivery(ctx, req)
	if err != nil || y.Days != 5 {
		t.Fatal(y, err)
	}
	boom := errors.New("no route")
	e.LocateHandler = func(context.Context, *pb.Request) (*pb.Zone, error) { return nil, boom }
	e.EstimateHandler = func(context.Context, *pb.Zone) (*pb.ETA, error) { t.Fatal("called after failure"); return nil, nil }
	if y, err = e.ComposeDelivery(ctx, req); y != nil || !errors.Is(err, boom) {
		t.Fatal(y, err)
	}
	if got, err := parts.ShippingStep(parts.ShippingInitialState, parts.ShippingEventDispatch); err != nil || got != parts.ShippingStateDispatched {
		t.Fatal(got, err)
	}
	if _, err := parts.ShippingStep(parts.ShippingStateDispatched, parts.ShippingEventDispatch); err == nil {
		t.Fatal("accepted duplicate dispatch")
	}
}

func TestReadBoundaries(t *testing.T) {
	ctx, req := t.Context(), &pb.Request{Sku: "west"}
	e := ports()
	var calls atomic.Int32
	e.ForecastHandler = func(context.Context, *pb.Request) (*pb.ETA, error) { calls.Add(1); return &pb.ETA{}, nil }
	e.WarehouseServiceGetHandler = nil
	if out, err := e.ComposeOverview(ctx, req); out != nil || !errors.Is(err, parts.ErrEffectUnavailable) || calls.Load() != 0 {
		t.Fatal(out, err)
	}
	e.WarehouseServiceGetHandler = ports().WarehouseServiceGetHandler
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if out, err := e.ComposeOverview(canceled, req); out != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(out, err)
	}
	for _, bad := range []*pb.Request{nil, {}} {
		if out, err := e.ComposeOverview(ctx, bad); out != nil || err == nil || calls.Load() != 0 {
			t.Fatal(out, err)
		}
	}
	e.TariffServiceGetHandler = func(context.Context, *pb.Request) (*pb.Price, error) { return &pb.Price{}, nil }
	if out, err := e.ComposeOverview(ctx, req); out != nil || err == nil {
		t.Fatal("unchecked response", out, err)
	}
	e.TariffServiceGetHandler = func(context.Context, *pb.Request) (*pb.Price, error) { return nil, nil }
	if out, err := e.ComposeOverview(ctx, req); out != nil || err == nil {
		t.Fatal("nil branch", out, err)
	}
}

// The gate proves overlap without timing assertions. The third branch can
// start only after one of the first two releases its admission slot.
func TestFanout(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var started, active, peak atomic.Int32
	ready := make(chan struct{})
	gate := func(r *pb.Request) error {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); old < n; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		if r.Sku != "west" || r.Payload[0] != 1 {
			return errors.New("shared mutation")
		}
		r.Sku = "local"
		r.Payload[0] = 0
		if started.Add(1) == 2 {
			close(ready)
		}
		select {
		case <-ready:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	e := parts.ShippingEffects{
		ForecastHandler:            func(_ context.Context, r *pb.Request) (*pb.ETA, error) { return &pb.ETA{Days: 2}, gate(r) },
		TariffServiceGetHandler:    func(_ context.Context, r *pb.Request) (*pb.Price, error) { return &pb.Price{Cents: 1}, gate(r) },
		WarehouseServiceGetHandler: func(_ context.Context, r *pb.Request) (*pb.Stock, error) { return &pb.Stock{Available: true}, gate(r) },
	}
	req := &pb.Request{Sku: "west", Payload: []byte{1}}
	out, err := e.ComposeOverview(ctx, req)
	if err != nil || out.Arrival.Days != 2 || out.Price.Cents != 1 || !out.Stock.Available || started.Load() != 3 || peak.Load() != 2 || active.Load() != 0 || req.Sku != "west" || req.Payload[0] != 1 {
		t.Fatal(out, err, req, started.Load(), peak.Load(), active.Load())
	}
}

func TestCancelAndDrain(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	e := ports()
	ready := make(chan struct{})
	failed := errors.New("unavailable")
	var drained, extra atomic.Bool
	e.ForecastHandler = func(c context.Context, _ *pb.Request) (*pb.ETA, error) {
		close(ready)
		<-c.Done()
		drained.Store(true)
		return nil, c.Err()
	}
	e.TariffServiceGetHandler = func(c context.Context, _ *pb.Request) (*pb.Price, error) {
		select {
		case <-ready:
			return nil, failed
		case <-c.Done():
			return nil, c.Err()
		}
	}
	e.WarehouseServiceGetHandler = func(context.Context, *pb.Request) (*pb.Stock, error) { extra.Store(true); return &pb.Stock{}, nil }
	req := &pb.Request{Sku: "north"}
	if out, err := e.ComposeOverview(ctx, req); out != nil || !errors.Is(err, failed) || !drained.Load() || extra.Load() || ctx.Err() != nil {
		t.Fatal(out, err, drained.Load(), extra.Load())
	}
	e = ports()
	e.ForecastHandler = func(context.Context, *pb.Request) (*pb.ETA, error) { panic("private detail") }
	if out, err := e.ComposeOverview(ctx, req); out != nil || err == nil || strings.Contains(err.Error(), "private detail") {
		t.Fatal(out, err)
	}
}
