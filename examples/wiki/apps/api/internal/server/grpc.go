package server

import (
	"example.com/wiki/internal/apphost"
	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/domain"

	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

// NewGRPCServer creates a gRPC server and registers all discovered services and policy middlewares.
func NewGRPCServer(c *conf.Server, registrar *Registrar, work domain.Application, protoValidator protovalidate.Validator) *grpc.Server {
	chain := registrar.requestChain(validate.Validator(apphost.ValidateRequest(protoValidator, validateRequired)), access(work))
	opts := []grpc.ServerOption{
		grpc.Middleware(chain...),
	}
	if c.Grpc.Network != "" {
		opts = append(opts, grpc.Network(c.Grpc.Network))
	}
	if c.Grpc.Addr != "" {
		opts = append(opts, grpc.Address(c.Grpc.Addr))
	}
	if c.Grpc.Timeout != nil {
		opts = append(opts, grpc.Timeout(c.Grpc.Timeout.AsDuration()))
	}
	srv := grpc.NewServer(opts...)
	registrar.RegisterGRPC(srv, chain...)
	return srv
}
