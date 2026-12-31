package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
)

func TestOperationDelivery(t *testing.T) {
	files := syntheticArticleFDS()
	svc := files.File[len(files.File)-1].Service[0]
	svc.Options = nil
	svc.Method = nil
	for _, name := range []string{"Read", "Preview", "Public"} {
		method := &pb.MethodDescriptorProto{Name: proto.String(name), InputType: proto.String(".article.v1.PingRequest"), OutputType: proto.String(".article.v1.PingResponse"), Options: &pb.MethodOptions{}}
		if name != "Public" {
			proto.SetExtension(method.Options, v2.E_Port, &v2.PortOptions{Operation: &v2.OperationSpec{Kind: v2.OperationSpec_KIND_QUERY, DeliveryGuard: "CheckRead"}})
		} else {
			proto.SetExtension(method.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Public: true}}})
		}
		svc.Method = append(svc.Method, method)
	}
	model, err := ParseDescriptors(Options{GoModule: "example.com/demo", GoOnly: true, DB: "sqlite"}, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Operations) != 2 {
		t.Fatalf("operations: %+v", model.Operations)
	}
	root := t.TempDir()
	put := func(name, body string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	const path = "schema/bindings/app.yaml"
	for _, tc := range []struct{ config, want string }{
		{"", "bindings.application"},
		{"application: Catalog", "bindings.middleware"},
		{"application: Catalog\nmiddleware: CheckRead", "duplicate application method"},
	} {
		if tc.config != "" {
			put(path, tc.config)
		}
		if err := model.LoadBindings(root); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%q: %v", tc.config, err)
		}
	}
	put(path, "application: Catalog\nmiddleware: Access\nresponse_guard: Recheck")
	if err := model.LoadBindings(root); err != nil {
		t.Fatal(err)
	}
	if err := model.bind(root, ""); err != nil {
		t.Fatal(err)
	}
	port := assertValidGo(t, filepath.Join(root, "internal/biz/application_gen.go"))
	if strings.Count(port, "CheckRead(context.Context, protoreflect.Message, protoreflect.Message) error") != 1 {
		t.Fatal(port)
	}
	fixture, err := os.ReadFile("testdata/delivery/access_test.go")
	if err != nil {
		t.Fatal(err)
	}
	put("internal/server/access_test.go", string(fixture))
	put("go.mod", "module example.com/demo\n\ngo 1.26.11\nrequire (\ngithub.com/go-kratos/kratos/v3 v3.0.1-0.20261123032133-56cfd65deee9\ngoogle.golang.org/grpc v1.86.0\ngoogle.golang.org/protobuf v1.36.12\n)\n")
	cmd := exec.Command("go", "test", "-mod=mod", "hooks.go", "access_test.go")
	cmd.Dir = filepath.Join(root, "internal/server")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
