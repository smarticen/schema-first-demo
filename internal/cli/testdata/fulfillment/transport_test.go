package integration

import (
	"log/slog"
	"net/http/httptest"
	"testing"

	pb "example.org/shipping/api/fulfillment/v1"
	"example.org/shipping/internal/biz"
	"example.org/shipping/internal/conf"
	"example.org/shipping/internal/server"
	"example.org/shipping/internal/service"

	"google.golang.org/protobuf/encoding/protojson"
)

func TestComposedHTTP(t *testing.T) {
	// No application method implementation. The typed handlers satisfy the
	// generated port and the request still enters through the Kratos chain.
	var app biz.Application = ports()
	svc := service.NewShippingService(biz.NewShippingUsecase(), app)
	reg := server.NewRegistrar(server.NewServerOptions(slog.Default(), app), svc)
	v, err := server.NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	srv := server.NewHTTPServer(&conf.Server{Http: &conf.Server_HTTP{}}, reg, app, v)
	get := func(path string) []byte {
		t.Helper()
		res := httptest.NewRecorder()
		srv.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
		if res.Code != 200 {
			t.Fatalf("HTTP %d: %s", res.Code, res.Body.String())
		}
		return res.Body.Bytes()
	}
	result := new(pb.Summary)
	if err := protojson.Unmarshal(get("/v1/overview/west"), result); err != nil || result.Price.Cents != 42 || !result.Stock.Available || result.Arrival.Days != 3 {
		t.Fatal(result, err)
	}
	eta := new(pb.ETA)
	if err := protojson.Unmarshal(get("/v1/arrival/north"), eta); err != nil || eta.Days != 5 {
		t.Fatal(eta, err)
	}
}
