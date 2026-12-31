package sfgo

import (
	"maps"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
)

func TestTransactionOnlyPreflight(t *testing.T) {
	req := echoRequest()
	svc := req.ProtoFile[1].Service[0]
	svc.Name = proto.String("Ledger")
	m := svc.Method[0]
	m.Name, m.Options = proto.String("Transfer"), new(pb.MethodOptions)
	proto.SetExtension(m.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Transaction: "atomic"}})
	opts := codegen.Options{GoModule: "example.org/app", DB: "sqlite", GoMappings: []string{"Mshared.proto=example.org/shared/v1"},
		IncludeFile: func(path string) bool { return path == "echo.proto" }}
	set := &pb.FileDescriptorSet{File: req.ProtoFile}
	plan, err := Prepare(opts, set)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	check := func(want map[string]bool, message string) {
		t.Helper()
		before := tree(t, root)
		err := plan.CheckBindings(root)
		if (message == "" && err != nil) || (message != "" && (err == nil || !strings.Contains(err.Error(), message))) || !maps.Equal(plan.TransactionRPCs, want) {
			t.Fatalf("expected %v and %q, got %v and %v", want, message, plan.TransactionRPCs, err)
		}
		if !maps.Equal(before, tree(t, root)) || plan.model.Bindings != nil || !plan.model.Services[0].NeedsTx {
			t.Fatal("preflight changed project files or constructor dependencies")
		}
	}
	check(nil, "")
	const binding = "schema/bindings/app.yaml"
	put(t, root, binding, "application: App\ntransaction_effect: atomic\n")
	check(map[string]bool{"echo.v1.Ledger.Transfer": true}, "")
	put(t, root, binding, "application: App\ntransaction_effect: typo\n")
	check(nil, "matches no RPC")
	if err := plan.Render(root); err == nil || !strings.Contains(err.Error(), "matches no RPC") {
		t.Fatalf("render: %v", err)
	}
	put(t, root, binding, "application: App\ntransaction_effect: atomic\n")
	m.ServerStreaming = proto.Bool(true)
	plan, err = Prepare(opts, set)
	if err != nil {
		t.Fatal(err)
	}
	check(nil, "unary RPC")
}
