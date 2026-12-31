package apphost

import (
	"context"
	"sync"

	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport"
	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/protobuf/proto"
	updatepb "google.golang.org/protobuf/types/known/fieldmaskpb"
)

// RequiredFields checks the envelope, resource ID and selected fields on partial updates.
func RequiredFields(msg proto.Message, field string, mask *updatepb.FieldMask) error {
	if len(mask.GetPaths()) == 0 {
		return fieldbehavior.ValidateRequiredFields(msg)
	}
	paths := make([]string, 0, len(mask.Paths)+3)
	paths = append(paths, field, "update_mask", field+".id")
	for _, path := range mask.Paths {
		if path == "*" {
			return fieldbehavior.ValidateRequiredFields(msg)
		}
		paths = append(paths, field+"."+path)
	}
	return fieldbehavior.ValidateRequiredFieldsWithMask(msg, &updatepb.FieldMask{Paths: paths})
}

// ValidateRequest applies AIP field behavior and buf.validate rules to decoded request messages.
func ValidateRequest(protoValidator protovalidate.Validator, validateRequired func(proto.Message) error) func(any) error {
	return func(req any) error {
		msg, ok := req.(proto.Message)
		if !ok {
			return nil
		}
		if err := validateRequired(msg); err != nil {
			return err
		}
		return protoValidator.Validate(msg)
	}
}

// ValidateAfterAuth delegates to the matching policy. Unannotated operations
// and transports without an operation still run the same Kratos validator.
func ValidateAfterAuth(v middleware.Middleware, hasRequestPolicy func(string) bool) middleware.Middleware {
	check := v(func(context.Context, any) (any, error) { return nil, nil })
	return func(next middleware.Handler) middleware.Handler {
		direct := v(next)
		return func(ctx context.Context, req any) (any, error) {
			if tr, ok := transport.FromServerContext(ctx); ok && hasRequestPolicy(tr.Operation()) {
				return next(context.WithValue(ctx, requestValidator{}, check), req)
			}
			return direct(ctx, req)
		}
	}
}

type requestValidator struct{}

// PolicyCheck runs the transport's deferred validation or uses the same
// service rules for direct middleware calls without a transport.
func PolicyCheck(provider func() (protovalidate.Validator, error), required func(proto.Message) error) func(context.Context, any) error {
	fallback := sync.OnceValues(func() (middleware.Handler, error) {
		v, err := provider()
		if err != nil {
			return nil, err
		}
		return validate.Validator(ValidateRequest(v, required))(func(context.Context, any) (any, error) {
			return nil, nil
		}), nil
	})
	return func(ctx context.Context, req any) error {
		check, ok := ctx.Value(requestValidator{}).(middleware.Handler)
		if !ok {
			var err error
			check, err = fallback()
			if err != nil {
				return err
			}
		}
		_, err := check(ctx, req)
		return err
	}
}
