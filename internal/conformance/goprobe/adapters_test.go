package goprobe

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfpolicy"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestServerRegistrationChain(t *testing.T) {
	const source = `package server
func NewGRPCServer() *grpc.Server {
	chain := registrar.requestChain(validate.Validator(validateRequest(protoValidator)), access(work))
	opts := []grpc.ServerOption{grpc.Middleware(chain...)}
	srv := grpc.NewServer(opts...)
	registrar.RegisterGRPC(srv, chain...)
	return srv
}`
	for _, tc := range []struct {
		before, after string
		valid         bool
	}{
		{"", "", true},
		{"registrar.requestChain", "other.requestChain", false},
		{"validateRequest(protoValidator)", "validateRequest(other)", false},
		{"access(work)", "validate.Validator(validateRequest(protoValidator))", false},
		{"access(work)", "validateAfterAuth(validate.Validator(validateRequest(protoValidator)))", false},
		{"access(work)", "access(work), tenant(work)", true},
		{"grpc.Middleware(chain...)", "grpc.Middleware(chain...), grpc.Filter(extra(chain))", false},
		{"opts :=", "chain = append(chain, registrar.Middlewares()...); opts :=", false},
		{"srv :=", "if configured { opts = append(opts, grpc.Middleware(skip)) }; srv :=", false},
		{"RegisterGRPC(srv, chain...)", "RegisterGRPC(srv)", true},
		{"RegisterGRPC(srv, chain...)", "RegisterGRPC(srv, recovery.Recovery())", false},
		{"registrar.RegisterGRPC", "other.RegisterGRPC", false},
		{"return srv", "return grpc.NewServer(opts...)", false},
		{"srv :=", "if configured { opts = append(opts, grpc.Timeout(timeout)) }; srv :=", true},
		{"srv :=", "if configured { return alternate }; srv :=", false},
		{"srv :=", "chain[1] = recovery.Recovery(); srv :=", false},
		{"srv :=", "copy(opts, []grpc.ServerOption{grpc.Network(network)}); srv :=", false},
		{"srv :=", "copy(chain[1:], chain[:1]); srv :=", false},
		{"srv :=", "clear(chain); srv :=", false},
		{"srv :=", "if enabled { clear(opts[:1]) }; srv :=", false},
		{"srv :=", "alias := opts; alias[0] = grpc.Timeout(timeout); srv :=", false},
		{"srv :=", "var alias = chain[:]; alias[1] = recovery.Recovery(); srv :=", false},
		{"srv :=", "configure(&opts); srv :=", false},
		{"srv :=", "func() { clear(opts) }(); srv :=", false},
		{"srv :=", "opts = append(opts, tune(chain)); srv :=", false},
		{"srv :=", "if len(chain) > 0 && cap(opts) > 0 { opts = append(opts, config.opts...) }; srv :=", true},
		{"srv :=", "if configured { chain = chain[:1] }; srv :=", false},
		{"srv :=", "if configured { opts = nil }; srv :=", false},
		{"srv :=", "opts = []grpc.ServerOption{}; srv :=", false},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "grpc.go", strings.Replace(source, tc.before, tc.after, 1), parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := serverChain(f.Decls[0].(*ast.FuncDecl)); got != tc.valid {
			t.Errorf("substitution %q: valid=%v, want %v", tc.after, got, tc.valid)
		}
	}
}

func TestHTTPOptionsPreservePolicy(t *testing.T) {
	const source = `package server
func NewHTTPServer() *http.Server {
	chain := registrar.requestChain(validate.Validator(validateRequest(protoValidator)), access(work))
	opts := []http.ServerOption{http.Middleware(chain...), http.Filter(browserRoutes(work))}
	if c.Http.Network != "" { opts = append(opts, http.Network(c.Http.Network)) }
	srv := http.NewServer(opts...)
	registrar.RegisterHTTP(srv)
	return srv
}`
	for _, mutate := range []string{"", "copy(opts, []http.ServerOption{http.Address(c.Http.Addr)}); "} {
		f, err := parser.ParseFile(token.NewFileSet(), "http.go", strings.Replace(source, "srv :=", mutate+"srv :=", 1), parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := serverChain(f.Decls[0].(*ast.FuncDecl)); got != (mutate == "") {
			t.Fatalf("HTTP server with %q: valid=%v", mutate, got)
		}
	}
}

func TestExplicitServiceMethods(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "service.go", `package service
type CatalogService struct { api.UnimplementedCatalogServiceServer }
func (*CatalogService) Get() {}
func (CatalogService) List() {}
func (OtherService) Delete() {}
func Delete() {}
`, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var b bindings
	b.scanService(f)
	if !b.methods["CatalogService.Get"] || !b.methods["CatalogService.List"] || b.methods["CatalogService.Delete"] {
		t.Fatalf("explicit methods: %v", b.methods)
	}
}

func TestGeneratedRegistrarAndHTTPBindings(t *testing.T) {
	method := &descriptorpb.MethodDescriptorProto{
		Name: proto.String("Get"), InputType: proto.String(".catalog.v1.Item"), OutputType: proto.String(".catalog.v1.Item"),
		Options: &descriptorpb.MethodOptions{},
	}
	proto.SetExtension(method.Options, annotations.E_Http, &annotations.HttpRule{Pattern: &annotations.HttpRule_Get{Get: "/v1/items"}})
	fd := &descriptorpb.FileDescriptorProto{
		Name: proto.String("catalog/v1/catalog.proto"), Package: proto.String("catalog.v1"), Syntax: proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/app/api/catalog/v1;v1")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Item")}},
		Service:     []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("CatalogService"), Method: []*descriptorpb.MethodDescriptorProto{method}}},
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fd}}
	request := &pluginpb.CodeGeneratorRequest{ProtoFile: fds.File, FileToGenerate: []string{fd.GetName()}, Parameter: proto.String("paths=source_relative")}
	plugin := func(t *testing.T) *protogen.Plugin {
		t.Helper()
		gen, err := (protogen.Options{}).New(proto.CloneOf(request))
		if err != nil {
			t.Fatal(err)
		}
		return gen
	}
	gen := plugin(t)
	if checkCoverage("protoc-gen-go-http", gen, nil) == nil {
		t.Fatal("accepted an absent HTTP decoder")
	}
	http := &pluginpb.CodeGeneratorResponse_File{Name: proto.String("catalog/v1/catalog_http.pb.go"), Content: proto.String("package v1")}
	if err := checkCoverage("protoc-gen-go-http", gen, []*pluginpb.CodeGeneratorResponse_File{http}); err != nil {
		t.Fatal(err)
	}
	t.Run("standalone", func(t *testing.T) { checkRegistrar(t, fds, plugin, false) })
	t.Run("application bindings", func(t *testing.T) { checkRegistrar(t, fds, plugin, true) })
	method.Options = nil
	if err := checkCoverage("protoc-gen-go-http", plugin(t), nil); err != nil {
		t.Fatalf("gRPC-only service: %v", err)
	}
}

func checkRegistrar(t *testing.T, fds *descriptorpb.FileDescriptorSet, plugin func(*testing.T) *protogen.Plugin, bound bool) {
	t.Helper()
	dir := t.TempDir()
	bindings := filepath.Join(dir, "schema", "bindings", "app.yaml")
	if bound {
		if err := os.MkdirAll(filepath.Dir(bindings), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bindings, []byte("application: CatalogApp\nprincipal: Principal\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	opts := codegen.Options{GoOnly: true, GoModule: "example.com/app", DB: "none", Connect: bound}
	if err := codegen.Generate(dir, opts, fds); err != nil {
		t.Fatal(err)
	}
	gen := plugin(t)
	if err := sfpolicy.Generate(gen); err != nil {
		t.Fatal(err)
	}
	for _, file := range gen.Response().File {
		name := filepath.Join(dir, "api", file.GetName())
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(file.GetContent()), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err = checkAdapters(root, plugin(t), opts); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join("internal", "server", "register_gen.go")
	raw, err := root.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, registration := range []string{"RegisterCatalogServiceServer", "RegisterCatalogServiceHTTPServer"} {
		changed := strings.Replace(string(raw), registration+"(srv, r.catalog)", registration+"(srv, catalogv1.UnimplementedCatalogServiceServer{})", 1)
		if changed == string(raw) {
			t.Fatalf("missing fixture: %s", registration)
		}
		if err = root.WriteFile(name, []byte(changed), 0600); err != nil {
			t.Fatal(err)
		}
		if err = checkAdapters(root, plugin(t), opts); err == nil || !strings.Contains(err.Error(), "register_gen.go") {
			t.Errorf("accepted changed receiver %s: %v", registration, err)
		}
	}
	if bound {
		// A correctly registered service still fails if the application port changed.
		if err := root.WriteFile(name, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bindings, []byte("application: OtherApp\nprincipal: Principal\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := checkAdapters(root, plugin(t), opts); err == nil || !strings.Contains(err.Error(), "register_gen.go") {
			t.Errorf("accepted a stale application binding: %v", err)
		}
	}
}
