package server

import (
	"example.com/todo/internal/apphost"
	"example.com/todo/internal/conf"
	"example.com/todo/internal/domain"

	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// NewHTTPServer creates an HTTP server and registers all discovered services and policy middlewares.
func NewHTTPServer(c *conf.Server, registrar *Registrar, work domain.Application, protoValidator protovalidate.Validator) *http.Server {
	chain := registrar.requestChain(validate.Validator(apphost.ValidateRequest(protoValidator, validateRequired)))
	opts := []http.ServerOption{
		http.Middleware(chain...), http.Filter(browserRoutes(work)),
	}
	if c.Http.Network != "" {
		opts = append(opts, http.Network(c.Http.Network))
	}
	if c.Http.Addr != "" {
		opts = append(opts, http.Address(c.Http.Addr))
	}
	if c.Http.Timeout != nil {
		opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
	}
	srv := http.NewServer(opts...)
	registrar.RegisterHTTP(srv)
	return srv
}
