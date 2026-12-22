package order

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/commerce/backend/internal/biz/mapper"
	gendb "example.com/commerce/gen/go/db"
	commonv1 "example.com/commerce/gen/go/proto/common/v1"
	orderv1 "example.com/commerce/gen/go/proto/order/v1"
	userv1 "example.com/commerce/gen/go/proto/user/v1"
	sfgen "example.com/commerce/gen/go/sf"
	orderv1sf "example.com/commerce/gen/go/sf/order/v1"
	userv1sf "example.com/commerce/gen/go/sf/user/v1"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ orderv1sf.OrderUsecase = (*Biz)(nil)

type Biz struct {
	db      *sql.DB
	queries *gendb.Queries
	users   userv1sf.UserServiceInternalClient
	events  orderv1sf.OrderServiceEventPublisher
	cache   sfgen.CacheStore
	mapper  mapper.ConverterImpl
}

func New(db *sql.DB, queries *gendb.Queries, users userv1sf.UserServiceInternalClient, events orderv1sf.OrderServiceEventPublisher, cacheStore sfgen.CacheStore) *Biz {
	return &Biz{db: db, queries: queries, users: users, events: events, cache: cacheStore}
}

func (b *Biz) CreateOrder(ctx context.Context, req *orderv1.CreateOrderRequest) (*orderv1.CreateOrderResponse, error) {
	if _, err := b.users.GetUser(ctx, &userv1.GetUserRequest{UserId: req.GetUserId()}); err != nil {
		return nil, orderv1sf.ErrOrderErrorUserNotFound(req.GetUserId())
	}
	var totalCents int64
	for _, item := range req.GetItems() {
		totalCents += int64(item.GetQuantity()) * item.GetUnitPriceCents()
	}
	if totalCents <= 0 {
		return nil, orderv1sf.ErrOrderErrorInvalidAmount()
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	qtx := b.queries.WithTx(tx)

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)
	orderID := uuid.NewString()
	row, err := qtx.InsertOrder(ctx, gendb.InsertOrderParams{
		ID:            orderID,
		UserID:        req.GetUserId(),
		CustomerEmail: req.GetCustomerEmail(),
		Status:        "PENDING",
		TotalCents:    totalCents,
		Currency:      req.GetCurrency(),
		Note:          req.GetNote(),
		CreatedAt:     nowStr,
		UpdatedAt:     nowStr,
	})
	if err != nil {
		return nil, err
	}
	protoItems := make([]*orderv1.OrderItem, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		itemRow, err := qtx.InsertOrderItem(ctx, gendb.InsertOrderItemParams{
			ID:             uuid.NewString(),
			OrderID:        orderID,
			SkuID:          item.GetSkuId(),
			SkuName:        item.GetSkuName(),
			Quantity:       int64(item.GetQuantity()),
			UnitPriceCents: item.GetUnitPriceCents(),
		})
		if err != nil {
			return nil, err
		}
		protoItems = append(protoItems, b.mapper.ToProtoOrderItem(itemRow))
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	_ = b.events.PublishOrderCreatedEvent(ctx, &orderv1.OrderCreatedEvent{
		OrderId:    row.ID,
		UserId:     row.UserID,
		TotalCents: row.TotalCents,
		Currency:   row.Currency,
		OccurredAt: timestamppb.New(now),
	})
	out := b.mapper.ToProtoOrder(row)
	out.Items = protoItems
	return &orderv1.CreateOrderResponse{Order: out}, nil
}

func (b *Biz) GetOrder(ctx context.Context, req *orderv1.GetOrderRequest) (*orderv1.GetOrderResponse, error) {
	row, err := b.queries.GetOrderByID(ctx, req.GetOrderId())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, orderv1sf.ErrOrderErrorNotFound(req.GetOrderId())
		}
		return nil, err
	}
	items, err := b.queries.ListOrderItemsByOrderID(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	out := b.mapper.ToProtoOrder(row)
	out.Items = make([]*orderv1.OrderItem, 0, len(items))
	for _, it := range items {
		out.Items = append(out.Items, b.mapper.ToProtoOrderItem(it))
	}
	return &orderv1.GetOrderResponse{Order: out}, nil
}

func (b *Biz) ListOrders(ctx context.Context, req *orderv1.ListOrdersRequest) (*orderv1.ListOrdersResponse, error) {
	pageSize := int64(20)
	if req.GetPage() != nil && req.GetPage().GetPageSize() > 0 {
		pageSize = int64(req.GetPage().GetPageSize())
	}
	var (
		rows  []gendb.Order
		total int64
		err   error
	)
	if req.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_UNSPECIFIED {
		statusStr := statusToDB(req.GetStatus())
		rows, err = b.queries.ListOrdersByStatus(ctx, gendb.ListOrdersByStatusParams{Status: statusStr, Limit: pageSize, Offset: 0})
		if err == nil {
			total, err = b.queries.CountOrdersByStatus(ctx, statusStr)
		}
	} else {
		rows, err = b.queries.ListOrders(ctx, gendb.ListOrdersParams{Limit: pageSize, Offset: 0})
		if err == nil {
			total, err = b.queries.CountOrders(ctx)
		}
	}
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	itemMap := map[string][]*orderv1.OrderItem{}
	if len(ids) > 0 {
		allItems, err := b.queries.ListOrderItemsByOrderIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, it := range allItems {
			itemMap[it.OrderID] = append(itemMap[it.OrderID], b.mapper.ToProtoOrderItem(it))
		}
	}
	orders := make([]*orderv1.Order, 0, len(rows))
	for _, r := range rows {
		po := b.mapper.ToProtoOrder(r)
		po.Items = itemMap[r.ID]
		orders = append(orders, po)
	}
	return &orderv1.ListOrdersResponse{
		Orders:   orders,
		PageInfo: &commonv1.PageInfo{TotalCount: int32(total)},
	}, nil
}

func (b *Biz) CancelOrder(ctx context.Context, req *orderv1.CancelOrderRequest) (*orderv1.CancelOrderResponse, error) {
	existing, err := b.queries.GetOrderByID(ctx, req.GetOrderId())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, orderv1sf.ErrOrderErrorNotFound(req.GetOrderId())
		}
		return nil, err
	}
	if existing.Status != "PENDING" {
		return nil, orderv1sf.ErrOrderErrorInvalidState("order is " + existing.Status)
	}
	now := time.Now().UTC()
	updated, err := b.queries.UpdateOrderStatus(ctx, gendb.UpdateOrderStatusParams{
		Status: "CANCELLED", UpdatedAt: now.Format(time.RFC3339Nano), ID: req.GetOrderId(),
	})
	if err != nil {
		return nil, err
	}
	if b.cache != nil {
		b.cache.InvalidatePrefix("/order.v1.OrderService/GetOrder")
	}
	_ = b.events.PublishOrderCancelledEvent(ctx, &orderv1.OrderCancelledEvent{
		OrderId: updated.ID, Reason: req.GetReason(), OccurredAt: timestamppb.New(now),
	})
	items, err := b.queries.ListOrderItemsByOrderID(ctx, updated.ID)
	if err != nil {
		return nil, err
	}
	out := b.mapper.ToProtoOrder(updated)
	out.Items = make([]*orderv1.OrderItem, 0, len(items))
	for _, it := range items {
		out.Items = append(out.Items, b.mapper.ToProtoOrderItem(it))
	}
	return &orderv1.CancelOrderResponse{Order: out}, nil
}

func statusToDB(s orderv1.OrderStatus) string {
	switch s {
	case orderv1.OrderStatus_ORDER_STATUS_PENDING:
		return "PENDING"
	case orderv1.OrderStatus_ORDER_STATUS_PAID:
		return "PAID"
	case orderv1.OrderStatus_ORDER_STATUS_CANCELLED:
		return "CANCELLED"
	default:
		return ""
	}
}
