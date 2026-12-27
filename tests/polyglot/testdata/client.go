// This client is built in the generated application's Go module. Use its
// actual protobuf types to replay a write sent by the browser SDK.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"connectrpc.com/connect"
	v1 "example.com/inventory/api/stock_item/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	base, key, id := os.Args[1]+"/stock_item.v1.StockItemService/", os.Args[2], os.Args[3]
	create := connect.NewClient[v1.CreateStockItemRequest, v1.StockItem](http.DefaultClient, base+"CreateStockItem")
	item := &v1.StockItem{
		Label: "跨语言", Count: 9007199254740993, Available: true,
		ReleaseDate: &timestamppb.Timestamp{Seconds: 1700000000, Nanos: 123456789},
	}
	req := connect.NewRequest(&v1.CreateStockItemRequest{StockItem: item})
	req.Header().Set("Idempotency-Key", key)
	req.Header().Set("X-SF-Local", "1")
	reply, err := create.CallUnary(ctx, req)
	if err != nil {
		log.Fatal(err)
	}
	got := reply.Msg
	if reply.Header().Get("X-Idempotency-Replay") != "true" || got.Id != id || got.Count != item.Count ||
		got.Label != item.Label || got.Available != item.Available || got.ReleaseDate.GetSeconds() != item.ReleaseDate.Seconds ||
		got.ReleaseDate.GetNanos() != item.ReleaseDate.Nanos {
		log.Fatalf("inconsistent binary replay: %v (%v)", got, reply.Header())
	}
	// Changing only a bit outside JS's exact number range must conflict.
	item.Count--
	_, err = create.CallUnary(ctx, req)
	var fault *connect.Error
	if !errors.As(err, &fault) || fault.Code() != connect.CodeAlreadyExists || fault.Meta().Get("X-Error-Reason") != "IDEMPOTENCY_CONFLICT" {
		log.Fatalf("distinct int64 not rejected: %v", err)
	}
}
