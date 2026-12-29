package goprobe

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
	"time"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestPoliciesAtCompiledBoundary(t *testing.T) {
	const read = "/store.v1.BookService/Read"
	const write = "/store.v1.BookService/Write"
	opts := &descriptorpb.MethodOptions{}
	proto.SetExtension(opts, v1.E_Method, &v1.MethodOptions{TimeoutMs: 3, AuditLog: true})
	proto.SetExtension(opts, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{
		Auth: &v2.AuthPolicySpec{Permissions: []string{"book:read"}}, Cache: &v2.CachePolicySpec{TtlSeconds: 5},
	}})
	svc := &semantics.Service{Name: "store.v1.BookService", Descriptor: &descriptorpb.ServiceDescriptorProto{
		Name: proto.String("BookService"), Method: []*descriptorpb.MethodDescriptorProto{{Name: proto.String("Read"), Options: opts}, {Name: proto.String("Write"), ClientStreaming: proto.Bool(true)}},
	}}
	for _, tc := range []struct {
		name   string
		change func(*compiledPolicy, *compiledPolicy)
	}{
		{"valid", nil},
		{"anonymous", func(r, w *compiledPolicy) { r.Public = true }},
		{"roundoff", func(r, w *compiledPolicy) { r.Timeout += time.Nanosecond }},
		{"audit", func(r, w *compiledPolicy) { r.AuditLog = false }},
		{"writeInvalidation", func(r, w *compiledPolicy) { w.InvalidatesCache = false }},
		{"stream", func(r, w *compiledPolicy) { w.ClientStream = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := compiledPolicy{Timeout: 3 * time.Millisecond, AuditLog: true, Permissions: []string{"book:read"}, CacheTTL: 5 * time.Second}
			w := compiledPolicy{Public: true, ClientStream: true, InvalidatesCache: true}
			if tc.change != nil {
				tc.change(&r, &w)
			}
			// A different package may have the same constructor and a path
			// ending in the expected import path. It must remain unconsumed.
			const extra = "other/api.NewBookServiceMiddleware.func1"
			o := observation{
				Policies:   map[string]map[string]compiledPolicy{"api.BookServicePolicies": {read: r, write: w}},
				Middleware: []string{extra, "api.NewBookServiceMiddleware.func1"},
			}
			p, err := o.checkPolicies("api", svc)
			if tc.change != nil {
				if err == nil || !strings.Contains(err.Error(), "policy differs") {
					t.Fatalf("policy drift: %v", err)
				}
			} else if err != nil || !p[write].Public || p[read].TimeoutMS != 3 {
				t.Fatalf("%v: %v", p, err)
			} else if len(o.Middleware) != 1 || o.Middleware[0] != extra {
				t.Fatalf("middleware owner mismatch: remaining %v", o.Middleware)
			}
		})
	}
}

func TestCompiledEndpointAndExposure(t *testing.T) {
	const name = "example.v1.BookService"
	const op = "/" + name + "/Watch"
	const symbol = "api._BookService_Watch_Handler"
	fd := &descriptorpb.FileDescriptorProto{
		Syntax: proto.String("proto3"), Name: proto.String("example/v1/api.proto"), Package: proto.String("example.v1"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Filter")}, {Name: proto.String("Book")}},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("BookService"), Method: []*descriptorpb.MethodDescriptorProto{{
			Name: proto.String("Watch"), ServerStreaming: proto.Bool(true),
			InputType: proto.String(".example.v1.Filter"), OutputType: proto.String(".example.v1.Book"),
		}}}},
	}
	imported := &descriptorpb.FileDescriptorProto{
		Syntax: proto.String("proto3"), Name: proto.String("library.proto"), Package: proto.String("shared.v1"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("ImportedService")}},
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fd, imported}}
	src, err := semantics.Read(fds, v2.TargetLanguage_TARGET_LANGUAGE_GO, func(p string) bool { return p == fd.GetName() })
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(fd)
	if err != nil {
		t.Fatal(err)
	}
	fixture := func() observation {
		return observation{
			Files:    map[string][]byte{"api.File_example": raw},
			GRPC:     map[string]registeredService{name: {Metadata: fd.GetName(), Methods: []registeredMethod{{Name: "Watch", IsServerStream: true}}}},
			Dispatch: map[string]dispatchMethod{op: {Handler: symbol, Input: "example.v1.Filter", Output: "example.v1.Book"}},
			HTTP:     []observedRoute{{"POST", "/rpc" + op, "^/rpc" + op + "$", "/rpc" + op}},
			bindings: bindings{
				grpc:         map[string]handler{"api.BookService.Watch": {method: "Watch"}},
				grpcSymbols:  map[string]string{"api.BookService.Watch": symbol},
				methods:      map[string]bool{"BookService.Watch": true},
				connect:      map[string]handler{op: {"connectServerStream", "book.Watch"}},
				fields:       map[string]string{"book": "BookService"},
				setOperation: true, middleware: map[string]bool{"connectServerStream": true},
			},
		}
	}
	o := fixture()
	got, err := o.compare(fds, src, true)
	if err != nil || len(got) != 1 || got[0].Input != "example.v1.Filter" || got[0].Output != "example.v1.Book" || !got[0].ServerStream || !got[0].Policy.Public {
		t.Fatalf("endpoint: %+v, %v", got, err)
	}
	for _, change := range []func(*observation){
		func(o *observation) { o.GRPC["shared.v1.ImportedService"] = registeredService{} },
		func(o *observation) { o.GRPC[name].Methods[0].IsServerStream = false },
		func(o *observation) { o.Dispatch = nil },
		func(o *observation) { o.Dispatch["/"+name+"/Extra"] = o.Dispatch[op] },
		func(o *observation) {
			o.Dispatch[op] = dispatchMethod{"api._BookService_Read_Handler", "example.v1.Filter", "example.v1.Book"}
		},
		func(o *observation) { o.Dispatch[op] = dispatchMethod{symbol, "example.v1.Book", "example.v1.Book"} },
		func(o *observation) {
			o.Dispatch[op] = dispatchMethod{symbol, "example.v1.Filter", "example.v1.Filter"}
		},
		func(o *observation) { o.methods = nil },
		func(o *observation) { o.connect[op] = handler{"connectServerStream", "book.Other"} },
		func(o *observation) { o.middleware["connectServerStream"] = false },
		func(o *observation) { o.HTTP = append(o.HTTP, o.HTTP[0]) },
		func(o *observation) { o.Files = nil },
	} {
		o = fixture()
		change(&o)
		if _, err := o.compare(fds, src, true); err == nil {
			t.Fatal("accepted a changed artifact")
		}
	}
	for _, c := range []*semantics.Service{
		{Name: name, LocalFile: true, Internal: true, Language: v2.TargetLanguage_TARGET_LANGUAGE_GO},
		{Name: name, LocalFile: true, Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT},
	} {
		src.ByName[name] = c
		o = fixture()
		if _, err := o.compare(fds, src, true); err == nil || !strings.Contains(err.Error(), "unexpected gRPC") {
			t.Fatalf("unexpected service accepted: %v", err)
		}
	}
}

func TestReadRESTBinding(t *testing.T) {
	const code = `package v1
const OperationGet = "/books.v1.Service/Get"
func Register(srv any) { routes.Handle("GET","/v1/{name:books/[^/]+}", _Get_HTTP_Handler(srv)) }
func _Get_HTTP_Handler(srv any) { http.SetOperation(ctx, OperationGet); ctx.Middleware(func() { srv.Get(ctx, in) }) }
`
	f, err := parser.ParseFile(token.NewFileSet(), "books_http.pb.go", code, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var b bindings
	b.scan(f, "api", false)
	r := route{"GET", kratosPath("/v1/{name=books/*}")}
	if got := b.rest[r]; len(got) != 1 || got[0] != (handler{"/books.v1.Service/Get", "Get"}) {
		t.Fatalf("route %v: %v", r, got)
	}
}
