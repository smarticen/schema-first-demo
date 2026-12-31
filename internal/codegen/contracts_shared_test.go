package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestSharedContracts(t *testing.T) {
	// The bridge sees both Node types. One has a recursive map and a
	// transitive dependency, the other has an unrelated wire and Go type.
	src := map[string]string{
		"left.proto": `syntax = "proto3"; package left; option go_package = "example.org/demo/api/left";
			message Node { map<string, Node> children = 1; repeated Item items = 2; }
			message Item { Node parent = 1; }`,
		"right.proto": `syntax = "proto3"; package right; option go_package = "example.org/demo/api/right";
			message Node { string text = 1; }`,
		"bridge.proto": `syntax = "proto3"; package bridge; option go_package = "example.org/demo/api/bridge";
			import "left.proto"; import "right.proto";
			message Pair { left.Node first = 1; right.Node second = 2; }`,
	}
	compiler := protocompile.Compiler{Resolver: &protocompile.SourceResolver{Accessor: protocompile.SourceAccessorFromMap(src)}}
	files, err := compiler.Compile(t.Context(), "left.proto", "right.proto", "bridge.proto")
	if err != nil {
		t.Fatal(err)
	}
	req := &pluginpb.CodeGeneratorRequest{}
	for _, f := range files {
		req.ProtoFile = append(req.ProtoFile, protodesc.ToFileDescriptorProto(f))
	}
	plugin, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	svc := func(name, file string) *ServiceModel {
		msg := plugin.FilesByPath[file+".proto"].Messages[0]
		return &ServiceModel{Slug: name, GoName: "Service" + name, Methods: []*MethodModel{{GoName: "Call", Input: msg, Output: msg}}}
	}
	hidden, resource := svc("hidden", "bridge"), svc("resource", "bridge")
	hidden.Internal = true
	resource.IsCRUD, resource.Methods[0].CRUDRole = true, "get"
	left, right := svc("left", "left"), svc("right", "right")
	model := ProjectModel{GoModule: "example.org/demo", Services: []*ServiceModel{left, right, svc("bridge", "bridge"), hidden, resource}}
	root := t.TempDir()
	dir := filepath.Join(root, "internal/biz/contracts")
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	generate := func() {
		t.Helper()
		if err := model.contracts(root); err != nil {
			t.Fatal(err)
		}
	}
	generate()
	shared := read("shared_gen.go")
	if strings.Contains(shared, "type Pair") || strings.Count(shared, " struct {") != 3 {
		t.Fatalf("unexpected shared closure:\n%s", shared)
	}
	slices.Reverse(model.Services)
	generate()
	if shared != read("shared_gen.go") {
		t.Fatal("service order changed shared declarations")
	}
	// Compile consumers through their service packages. Assignments must
	// cross packages with no casts, including the recursive collection.
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.org/demo\n\ngo 1.26\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shared_types_test.go"), []byte(`package contracts_test
import (
 "example.org/demo/internal/biz/contracts/bridge"
 "example.org/demo/internal/biz/contracts/left"
 "example.org/demo/internal/biz/contracts/right"
)
var a = left.Node{Children: map[string]*bridge.Node{}, Items: []*bridge.Item{}}
var b = right.Node{Text: "right"}
var pair = bridge.Pair{First:&a, Second:&b}
`), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "./internal/biz/contracts/...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	left.Methods, right.Methods = nil, nil
	generate()
	path := filepath.Join(dir, "shared_gen.go")
	if _, err := os.Stat(path); !os.IsNotExist(err) || strings.Contains(read("bridge/types_gen.go"), "contracts.") {
		t.Fatal("stale shared declarations after removing consumers")
	}
	const hand = "package contracts\n"
	if err := os.WriteFile(path, []byte(hand), 0644); err != nil {
		t.Fatal(err)
	}
	generate()
	if read("shared_gen.go") != hand {
		t.Fatal("hand-written contract removed")
	}
	model.Services = append(model.Services, svc("more", "left"))
	if err := model.contracts(root); err == nil || read("shared_gen.go") != hand {
		t.Fatal("hand-written contract overwritten")
	}
}
