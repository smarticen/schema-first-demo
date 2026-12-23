// Package server wires generated protobuf bindings to the two API transports.
package server

import (
	"errors"
	"io"
	"net/http"
	"time"

	"buf.build/go/protovalidate"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/metadata"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	kg "github.com/go-kratos/kratos/v3/transport/grpc"
	kh "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func New(httpAddr, grpcAddr string, timeout time.Duration, providers ...middleware.Middleware) (*kh.Server, *kg.Server) {
	valid := validate.Validator(func(v any) error {
		if protovalidate.Validate(v.(proto.Message)) != nil {
			return errors.New("invalid request")
		}
		return nil
	})
	chain := append([]middleware.Middleware{recovery.Recovery(), metadata.Server(), valid}, providers...)
	h := kh.NewServer(kh.Address(httpAddr), kh.Timeout(timeout),
		kh.Middleware(chain...),
		kh.NotFoundHandler(http.NotFoundHandler()), kh.MethodNotAllowedHandler(http.NotFoundHandler()),
		kh.RequestDecoder(func(r *http.Request, v any) error {
			b, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
			if err != nil || protojson.Unmarshal(b, v.(proto.Message)) != nil {
				return kerrors.BadRequest("BAD_JSON", "invalid JSON")
			}
			return nil
		}), kh.ResponseEncoder(func(w http.ResponseWriter, _ *http.Request, v any) error {
			b, err := (protojson.MarshalOptions{EmitUnpopulated: true}).Marshal(v.(proto.Message))
			if err != nil {
				return err
			}
			w.Header().Set("Content-Type", "application/json")
			_, err = w.Write(b)
			return err
		}))
	g := kg.NewServer(kg.Address(grpcAddr), kg.Timeout(timeout), kg.Middleware(chain...))
	return h, g
}
