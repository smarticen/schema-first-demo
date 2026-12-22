---
title: "AI Spec: order.spec"
description: "Generated concise context for Vibe Coding"
---

# AI Context Pack: order.v1.OrderService

> Auto-generated concise contract for Vibe Coding. Read this file before editing business logic.

## Ownership & Allowed Edit Paths
- **ALLOWED (Backend)**: `backend/internal/biz/order/*.go`
- **ALLOWED (Frontend)**: `apps/web/src/features/order/*.tsx`
- **READ-ONLY (Never Edit)**: `gen/**`
- **Verify Command**: `sf verify`

## Go Interface to Implement
Implement `OrderUsecase` from package `gen/go/sf/order/v1`:
```go
CreateOrder(ctx context.Context, req *CreateOrderRequest) (*CreateOrderResponse, error)
GetOrder(ctx context.Context, req *GetOrderRequest) (*GetOrderResponse, error)
ListOrders(ctx context.Context, req *ListOrdersRequest) (*ListOrdersResponse, error)
CancelOrder(ctx context.Context, req *CancelOrderRequest) (*CancelOrderResponse, error)
```

## Already Handled by Generated Layer (DO NOT RE-IMPLEMENT)
- Request validation (`buf.validate` / CEL)
- Authentication & RBAC permission checks
- Token-bucket rate limiting (`golang.org/x/time/rate`), idempotency replay, LRU+singleflight caching
- PII log masking & structured audit logging
- Typed error -> ConnectRPC v2 / HTTP status mapping

## Method Implementation Hints
### `CreateOrder`
- **Hint**: Verify user exists via injected UserServiceInternalClient, compute total_cents strictly server-side inside a DB transaction, and publish OrderCreatedEvent after commit.
- **Must emit**: `order.v1.OrderCreatedEvent`
- **Allowed dependencies**: `user.v1.UserService`, `db:orders`, `db:order_items`

### `GetOrder`
- **Hint**: Return ORDER_ERROR_CODE_NOT_FOUND if the order does not exist; hydrate line items from order_items table.
- **Allowed dependencies**: `user.v1.UserService`, `db:orders`, `db:order_items`

### `ListOrders`
- **Hint**: Filter by status when provided; default page_size to 20.
- **Allowed dependencies**: `user.v1.UserService`, `db:orders`, `db:order_items`

### `CancelOrder`
- **Hint**: Only PENDING orders can transition to CANCELLED; otherwise return ORDER_ERROR_CODE_INVALID_STATE.
- **Must emit**: `order.v1.OrderCancelledEvent`
- **Allowed dependencies**: `user.v1.UserService`, `db:orders`, `db:order_items`

