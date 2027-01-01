package server

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"buf.build/go/protovalidate"
	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/service"
	"github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// Start with the protocol so a missing service cannot silently skip its tests.
func TestPublishedRPCBindings(t *testing.T) {
	r := NewRegistrar(nil, new(service.SpaceService), new(service.MetaSchemaService),
		new(service.RefreshService), new(service.SourceService), new(service.WikiService), new(service.RetrievalService))
	web, rpc := http.NewServer(), grpc.NewServer()
	t.Cleanup(rpc.Stop)
	r.RegisterHTTP(web)
	r.RegisterGRPC(rpc)
	routes := make(map[string]bool)
	if err := web.WalkRoute(func(route http.RouteInfo) error {
		routes[route.Method+" "+route.Path] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	validator, err := NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	services := rpc.GetServiceInfo()
	for _, file := range publishedFiles() {
		for i := 0; i < file.Services().Len(); i++ {
			desc := file.Services().Get(i)
			name := string(desc.FullName())
			info, ok := services[name]
			if !ok {
				t.Errorf("%s: missing gRPC service declared in %s", name, file.Path())
			}
			delete(services, name)
			methods := desc.Methods()
			if len(info.Methods) != methods.Len() {
				t.Errorf("%s: %d registered methods, want %d", name, len(info.Methods), methods.Len())
			}
			for j := 0; j < methods.Len(); j++ {
				method := methods.Get(j)
				methodName := string(method.Name())
				path := "/" + name + "/" + methodName
				// check:bindings matches these successful subtests against the Buf inputs.
				signature := path[1:] + "/" + string(method.Input().FullName()) + "/" + string(method.Output().FullName())
				t.Run(signature, func(t *testing.T) {
					if !slices.ContainsFunc(info.Methods, func(m grpc.MethodInfo) bool { return m.Name == methodName }) {
						t.Error("missing gRPC method")
					}
					if !routes["POST /rpc"+path] {
						t.Error("missing Connect registration")
					}
					rule, _ := proto.GetExtension(method.Options(), annotations.E_Http).(*annotations.HttpRule)
					if rule != nil {
						checkHTTPBinding(t, rule, routes)
					}
					ctx := domain.WithRPCOperation(t.Context(), path)
					input := method.Input().FullName()
					if op, ok := domain.LookupRPC(ctx, input); !ok || op.Method != methodName {
						t.Errorf("missing application binding for %s", input)
					}
					if !hasRequestPolicy(path) {
						t.Error("missing request policy")
					}
					typ, err := protoregistry.GlobalTypes.FindMessageByName(input)
					if err != nil {
						t.Fatal(err)
					}
					// An empty message may violate constraints. A missing compiled
					// validator is an infrastructure error, not a validation error.
					if err = validator.Validate(typ.New().Interface()); err != nil {
						if _, ok := errors.AsType[*protovalidate.ValidationError](err); !ok {
							t.Errorf("request validation: %v", err)
						}
					}
				})
			}
		}
	}
	for name := range services {
		t.Errorf("%s: gRPC service missing from published protocol set", name)
	}
}

func checkHTTPBinding(t *testing.T, rule *annotations.HttpRule, routes map[string]bool) {
	t.Helper()
	message := rule.ProtoReflect()
	pattern := message.WhichOneof(message.Descriptor().Oneofs().ByName("pattern"))
	if pattern == nil {
		t.Fatal("missing HTTP pattern")
	}
	method, path := strings.ToUpper(string(pattern.Name())), message.Get(pattern).String()
	if custom := rule.GetCustom(); custom != nil {
		method, path = custom.Kind, custom.Path
	}
	if !routes[method+" "+path] {
		t.Errorf("missing HTTP binding %s %s", method, path)
	}
	for _, alias := range rule.AdditionalBindings {
		checkHTTPBinding(t, alias, routes)
	}
}
