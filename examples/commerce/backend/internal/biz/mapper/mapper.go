package mapper

import (
	"time"

	gendb "example.com/commerce/gen/go/db"
	orderv1 "example.com/commerce/gen/go/proto/order/v1"
	userv1 "example.com/commerce/gen/go/proto/user/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// goverter:converter
// goverter:output:file ./generated.go
// goverter:output:package example.com/commerce/backend/internal/biz/mapper
// goverter:extend ParseTimestamp
// goverter:extend ParseOrderStatus
// goverter:extend Int64ToUint32
// goverter:useZeroValueOnPointerInconsistency
// goverter:ignoreUnexported
// goverter:matchIgnoreCase
type Converter interface {
	// goverter:ignore state unknownFields sizeCache
	ToProtoUser(src gendb.User) *userv1.User

	// goverter:ignore state unknownFields sizeCache
	ToProtoOrderItem(src gendb.OrderItem) *orderv1.OrderItem

	// goverter:ignore state unknownFields sizeCache
	// goverter:ignore Items
	ToProtoOrder(src gendb.Order) *orderv1.Order
}

func ParseTimestamp(rfc3339 string) *timestamppb.Timestamp {
	if rfc3339 == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		return nil
	}
	return timestamppb.New(t)
}

func ParseOrderStatus(raw string) orderv1.OrderStatus {
	switch raw {
	case "PENDING":
		return orderv1.OrderStatus_ORDER_STATUS_PENDING
	case "PAID":
		return orderv1.OrderStatus_ORDER_STATUS_PAID
	case "CANCELLED":
		return orderv1.OrderStatus_ORDER_STATUS_CANCELLED
	default:
		return orderv1.OrderStatus_ORDER_STATUS_UNSPECIFIED
	}
}

func Int64ToUint32(v int64) uint32 {
	return uint32(v)
}
