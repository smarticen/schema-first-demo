package checkout

import (
	"context"
	"errors"
	ledger "example.com/shop/backend/internal/modules/ledger/v1"
	stock "example.com/shop/backend/internal/modules/stock/v1"
	pb "example.com/shop/gen/go/proto/checkout/v1"
)

func (b *Biz) RunCheckout(ctx context.Context, req *pb.RunCheckoutRequest) (*pb.RunCheckoutResponse, error) {
	if _, err := b.LedgerService.RunLedgerWithTx(ctx, b.Scope, &ledger.RunLedgerRequest{Value: req.Value}); err != nil {
		return nil, err
	}
	if _, err := b.StockService.RunStockWithTx(ctx, b.Scope, &stock.RunStockRequest{Value: req.Value}); err != nil {
		return nil, err
	}
	switch req.Value {
	case "fail":
		return nil, errors.New("forced after both writes")
	case "panic":
		panic("after both writes")
	}
	return &pb.RunCheckoutResponse{Value: req.Value}, nil
}
