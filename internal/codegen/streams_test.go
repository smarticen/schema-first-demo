package codegen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Each added method has its own file. A unary sibling cannot supply a use
// for an import accidentally placed in a server-streaming stub.
func TestIncrementalStreamStubs(t *testing.T) {
	root := t.TempDir()
	svc := &ServiceModel{
		Slug: "feed", Resource: "Feed", GoName: "FeedService",
		PkgAlias: "feedv1", PkgImportPath: "example.com/demo/api/feed/v1",
		Methods: []*MethodModel{
			{GoName: "Echo", InputGoName: "Frame", OutputGoName: "Frame"},
			{GoName: "Upload", ClientStream: true},
			{GoName: "Chat", ClientStream: true, ServerStream: true},
		},
	}
	sync := func() {
		t.Helper()
		if err := syncMissingMethods(root, "", &ProjectModel{}, svc); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	svc.Methods = append(svc.Methods, &MethodModel{GoName: "Watch", InputGoName: "Frame", ServerStream: true})
	sync()
	for name, args := range map[string]string{
		"echo": "(ctx, req)", "watch": "(req, stream)", "upload": "(stream)", "chat": "(stream)",
	} {
		body, err := os.ReadFile(filepath.Join(root, "internal/service/feed_"+name+".go"))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(body, []byte(`"context"`)) != (name == "echo") || !bytes.Contains(body, []byte(args)) {
			t.Errorf("incorrect %s stub:\n%s", name, body)
		}
	}
}

func TestStreamContracts(t *testing.T) {
	for _, tool := range []string{"protoc", "protoc-gen-go", "protoc-gen-go-grpc", "protoc-gen-go-http"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s unavailable", tool)
		}
	}
	root := t.TempDir()
	put := func(path string, body []byte) {
		t.Helper()
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	run := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	put("go.mod", []byte("module example.com/demo\n\ngo 1.26.11\nrequire (\ngithub.com/go-kratos/kratos/v3 v3.0.1-0.20261123032133-56cfd65deee9\ngithub.com/google/wire v0.7.0\ngithub.com/google/uuid v1.6.0\ngoogle.golang.org/grpc v1.86.0\ngoogle.golang.org/protobuf v1.36.12\n)\n"))
	put("schema/bindings/app.yaml", []byte(`application: Application
principal: Principal
middleware: Authenticate
cookie: sid
local: /local
header: X-Local
downloads: /download
schedule: "@hourly"
`))
	put("stream.proto", read("../../proto/testdata/stream/v1/stream.proto"))
	run("go", "mod", "download", "github.com/go-kratos/kratos/v3")
	location := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/go-kratos/kratos/v3")
	location.Dir = root
	location.Env = append(os.Environ(), "GOWORK=off")
	cache, err := location.Output()
	if err != nil {
		t.Fatal(err)
	}
	run("protoc", "-I.", "-I"+filepath.Join(string(bytes.TrimSpace(cache)), "third_party"), "--include_imports", "--go-http_out=.", "--go-http_opt=module=example.com/demo", "--descriptor_set_out=api.pb", "--go_out=.", "--go_opt=module=example.com/demo", "--go-grpc_out=.", "--go-grpc_opt=module=example.com/demo", "stream.proto")
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(read(filepath.Join(root, "api.pb")), &fds); err != nil {
		t.Fatal(err)
	}
	impl := read("testdata/streams/app.go")
	put("internal/biz/app.go", impl)
	put("internal/service/roundtrip_test.go", read("testdata/streams/roundtrip_test.go"))
	for i := 0; i < 2; i++ {
		if err := Generate(root, Options{GoModule: "example.com/demo"}, &fds); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(impl, read(filepath.Join(root, "internal/biz/app.go"))) {
		t.Fatal("implementation replaced")
	}
	registrar := func() []byte { return read(filepath.Join(root, "internal/server/register_gen.go")) }
	if !bytes.Contains(registrar(), []byte("RegisterFeedServiceHTTPServer")) {
		t.Fatal("missing HTTP routes")
	}
	run("go", "test", "-mod=mod", "-count=1", "./internal/service")
	for _, file := range fds.File {
		for _, svc := range file.Service {
			for _, rpc := range svc.Method {
				rpc.Options = nil
			}
		}
	}
	if err := Generate(root, Options{GoModule: "example.com/demo"}, &fds); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(registrar(), []byte("RegisterFeedServiceHTTPServer")) || !bytes.Contains(registrar(), []byte("RegisterFeedServiceServer")) {
		t.Fatal("gRPC-only registration failed")
	}
}
