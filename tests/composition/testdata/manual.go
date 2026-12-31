package components

import (
	"context"
	"errors"

	pb "example.org/shipping/api/fulfillment/v1"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
)

func (e ShippingEffects) ComposeDelivery(ctx context.Context, in *pb.Request) (*pb.ETA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if e.LocateHandler == nil || e.EstimateHandler == nil {
		return nil, ErrEffectUnavailable
	}
	zone, err := e.Locate(ctx, in)
	if err != nil {
		return nil, err
	}
	return e.Estimate(ctx, zone)
}

func fetch[T any](ctx context.Context, g *errgroup.Group, in *pb.Request, read func(context.Context, *pb.Request) (*T, error), dst **T) {
	req := proto.CloneOf(in)
	g.Go(func() (err error) {
		defer func() {
			if recover() != nil {
				err = errors.New("provider panic")
			}
		}()
		*dst, err = read(ctx, req)
		return err
	})
}

func (e ShippingEffects) ComposeOverview(ctx context.Context, in *pb.Request) (*pb.Summary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if e.ForecastHandler == nil || e.TariffServiceGetHandler == nil || e.WarehouseServiceGetHandler == nil {
		return nil, ErrEffectUnavailable
	}
	g, child := errgroup.WithContext(ctx)
	g.SetLimit(2)
	out := new(pb.Summary)
	fetch(child, g, in, e.Forecast, &out.Arrival)
	fetch(child, g, in, e.TariffServiceGet, &out.Price)
	fetch(child, g, in, e.WarehouseServiceGet, &out.Stock)
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkEffectMessage(out); err != nil {
		return nil, err
	}
	return out, nil
}
