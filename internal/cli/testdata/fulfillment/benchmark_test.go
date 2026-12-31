package integration

import (
	"context"
	"testing"
	"time"

	pb "example.org/shipping/api/fulfillment/v1"
	"example.org/shipping/components"
	inline "example.org/shipping/inline"

	"buf.build/go/protovalidate"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
)

type overview func(context.Context, *pb.Request) (*pb.Summary, error)

// Direct calls are a lower bound for trusted, read-only handlers. Checked
// baselines also clone each input, call the same validated ports, and validate
// the product. They assume all handlers are bound and do not recover panics.
func handwritten(e components.ShippingEffects, parallel, checked bool) overview {
	forecast, price, stock := e.ForecastHandler, e.TariffServiceGetHandler, e.WarehouseServiceGetHandler
	if checked {
		forecast, price, stock = e.Forecast, e.TariffServiceGet, e.WarehouseServiceGet
	}
	return func(ctx context.Context, req *pb.Request) (*pb.Summary, error) {
		a, b, c := req, req, req
		if checked {
			a, b, c = proto.CloneOf(req), proto.CloneOf(req), proto.CloneOf(req)
		}
		out := new(pb.Summary)
		if parallel {
			g, child := errgroup.WithContext(ctx)
			g.SetLimit(2)
			g.Go(func() (err error) { out.Arrival, err = forecast(child, a); return err })
			g.Go(func() (err error) { out.Price, err = price(child, b); return err })
			g.Go(func() (err error) { out.Stock, err = stock(child, c); return err })
			if err := g.Wait(); err != nil {
				return nil, err
			}
		} else {
			var err error
			if out.Arrival, err = forecast(ctx, a); err != nil {
				return nil, err
			}
			if out.Price, err = price(ctx, b); err != nil {
				return nil, err
			}
			if out.Stock, err = stock(ctx, c); err != nil {
				return nil, err
			}
		}
		if checked {
			if err := protovalidate.Validate(out); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
}

type plan struct {
	name string
	call overview
}

func plans(e components.ShippingEffects) []plan {
	return []plan{
		{"Direct", handwritten(e, false, false)},
		{"Errgroup2", handwritten(e, true, false)},
		{"CheckedDirect", handwritten(e, false, true)},
		{"CheckedErrgroup2", handwritten(e, true, true)},
		{"GeneratedInline", inline.ShippingEffects(e).ComposeOverview},
		{"GeneratedParallel2", e.ComposeOverview},
	}
}

func checkOverview(t testing.TB, call overview) {
	t.Helper()
	out, err := call(t.Context(), &pb.Request{Sku: "west"})
	if err != nil || out.GetArrival().GetDays() != 3 || out.GetPrice().GetCents() != 42 || !out.GetStock().GetAvailable() {
		t.Fatal(out, err)
	}
}

func TestEquivalentPlans(t *testing.T) {
	for _, p := range plans(ports()) {
		t.Run(p.name, func(t *testing.T) { checkOverview(t, p.call) })
	}
}

func delayed[T any](fn func(context.Context, *pb.Request) (*T, error)) func(context.Context, *pb.Request) (*T, error) {
	return func(ctx context.Context, req *pb.Request) (*T, error) {
		time.Sleep(time.Millisecond)
		return fn(ctx, req)
	}
}

// Measure one complete three-read request at a time, excluding setup and
// validation cache warmup. The sleep models waiting, not network throughput.
func BenchmarkComposition(b *testing.B) {
	for _, workload := range []string{"Trivial", "Wait1ms"} {
		e := ports()
		if workload == "Wait1ms" {
			e.ForecastHandler = delayed(e.ForecastHandler)
			e.TariffServiceGetHandler = delayed(e.TariffServiceGetHandler)
			e.WarehouseServiceGetHandler = delayed(e.WarehouseServiceGetHandler)
		}
		for _, p := range plans(e) {
			b.Run(workload+"/"+p.name, func(b *testing.B) {
				checkOverview(b, p.call)
				ctx, req := b.Context(), &pb.Request{Sku: "west"}
				b.ReportAllocs()
				for b.Loop() {
					if _, err := p.call(ctx, req); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
