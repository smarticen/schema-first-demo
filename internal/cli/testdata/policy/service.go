package service

import (
	"context"
	"sync/atomic"

	gateway "example.com/fixture/api/gateway/v1"
	shared "example.com/fixture/api/shared/v1"
)

type GatewayService struct {
	gateway.UnimplementedGatewayServiceServer
	Writes atomic.Int64
	Reads  atomic.Int64
}

func NewGatewayService() *GatewayService { return &GatewayService{} }

func (s *GatewayService) Save(_ context.Context, req *shared.Input) (*shared.Result, error) {
	s.Writes.Add(1)
	return &shared.Result{Value: req.Id}, nil
}

func (s *GatewayService) Read(_ context.Context, req *shared.Input) (*shared.Result, error) {
	s.Reads.Add(1)
	return &shared.Result{Value: req.Id}, nil
}

func (s *GatewayService) Preview(_ context.Context, req *shared.Input) (*shared.Result, error) {
	return &shared.Result{Value: req.Id}, nil
}

func (s *GatewayService) Watch(req *shared.Input, stream gateway.GatewayService_WatchServer) error {
	return stream.Send(&shared.Result{Value: req.Id})
}
