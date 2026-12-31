package sfgo

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoComponentOptions(t *testing.T) {
	const opts = "components=true,go_module=example.org/host"
	dir, req := t.TempDir(), echoRequest()
	reject := func(params, want string) {
		t.Helper()
		req.Parameter = proto.String(params)
		rsp := run(t, dir, req)
		if len(rsp.File) != 0 || !strings.Contains(rsp.GetError(), want) {
			t.Fatalf("expected %q, got %d files and %q", want, len(rsp.File), rsp.GetError())
		}
	}
	reject(opts, "no Go workers")
	reject(opts+",connect=true", "connect")
	reject(opts+",db=sqlite", "db")
	reject("components=true", "go_module")

	// Homonymous services in different proto packages only collide when
	// both actually emit constructors for the same worker.
	service := req.ProtoFile[1].Service[0]
	service.Name = proto.String("ImportedService")
	service.Options = new(descriptorpb.ServiceOptions)
	proto.SetExtension(service.Options, v2.E_Cell, &v2.CellOptions{
		Concurrency: &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER},
	})
	req.FileToGenerate = append(req.FileToGenerate, "shared.proto")
	req.Parameter = proto.String(opts + ",db=none,dir=overrides")
	put(t, dir, "overrides/go/arch_contract_test.go.tmpl", "package {{.Package}}\n// custom contract\n")
	rsp := run(t, dir, req)
	if rsp.GetError() != "" || len(rsp.File) != 3 || !strings.Contains(rsp.File[2].GetContent(), "custom contract") {
		t.Fatalf("component override: %q (%d files)", rsp.GetError(), len(rsp.File))
	}
	put(t, dir, "overrides/go/arch_contract_test.go.tmpl", "package biz\n")
	reject(opts+",dir=overrides", "expected package components")
	req.ProtoFile[0].Service[0].Options = service.Options
	reject(opts, "NewImported")
}
