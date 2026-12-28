package sftopology

import (
	"encoding/json"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func svcOpt(unit string, internal bool, deps, consumes []string) *descriptorpb.ServiceOptions {
	var body []byte
	for _, d := range deps {
		body = protowire.AppendTag(body, 5, protowire.BytesType)
		body = protowire.AppendString(body, d)
	}
	if unit != "" {
		body = protowire.AppendTag(body, 6, protowire.BytesType)
		body = protowire.AppendString(body, unit)
	}
	if internal {
		body = protowire.AppendTag(body, 7, protowire.VarintType)
		body = protowire.AppendVarint(body, 1)
	}
	for _, c := range consumes {
		body = protowire.AppendTag(body, 8, protowire.BytesType)
		body = protowire.AppendString(body, c)
	}
	var wrap []byte
	wrap = protowire.AppendTag(wrap, sfopts.ExtService, protowire.BytesType)
	wrap = protowire.AppendBytes(wrap, body)
	out := &descriptorpb.ServiceOptions{}
	_ = proto.Unmarshal(wrap, out)
	return out
}

func mtdOpt(emits []string) *descriptorpb.MethodOptions {
	var body []byte
	for _, e := range emits {
		body = protowire.AppendTag(body, 8, protowire.BytesType)
		body = protowire.AppendString(body, e)
	}
	var wrap []byte
	wrap = protowire.AppendTag(wrap, sfopts.ExtMethod, protowire.BytesType)
	wrap = protowire.AppendBytes(wrap, body)
	out := &descriptorpb.MethodOptions{}
	_ = proto.Unmarshal(wrap, out)
	return out
}

func TestGenerateTopology(t *testing.T) {
	audit := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("api/audit/v1/audit.proto"),
		Package: proto.String("audit.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/demo/api/audit/v1;v1")},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Req")},
			{Name: proto.String("Resp")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("AuditService"),
				Options: svcOpt("core", true, nil, []string{"todo.v1.TodoCreatedEvent"}),
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("Log"), InputType: proto.String(".audit.v1.Req"), OutputType: proto.String(".audit.v1.Resp")},
				},
			},
		},
	}
	todo := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("api/todo/v1/todo.proto"),
		Package: proto.String("todo.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/demo/api/todo/v1;v1")},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("TodoCreatedEvent")},
			{Name: proto.String("Req")},
			{Name: proto.String("Resp")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("TodoService"),
				Options: svcOpt("core", false, []string{"audit.v1.AuditService", "db:todos"}, nil),
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("Create"), InputType: proto.String(".todo.v1.Req"), OutputType: proto.String(".todo.v1.Resp"), Options: mtdOpt([]string{"todo.v1.TodoCreatedEvent"})},
				},
			},
		},
	}

	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{audit.GetName(), todo.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{audit, todo},
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen); err != nil {
		t.Fatal(err)
	}
	resp := gen.Response()
	if resp.Error != nil {
		t.Fatalf("plugin error: %s", *resp.Error)
	}
	files := map[string]string{}
	for _, f := range resp.File {
		files[f.GetName()] = f.GetContent()
	}

	if _, ok := files["reference.json"]; ok {
		t.Fatal("the reference must be opt-in")
	}
	withRef, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := generate(withRef, v2.TargetLanguage_TARGET_LANGUAGE_GO, true); err != nil {
		t.Fatal(err)
	}
	var reference Reference
	for _, f := range withRef.Response().File {
		if f.GetName() == "reference.json" {
			if err := json.Unmarshal([]byte(f.GetContent()), &reference); err != nil {
				t.Fatal(err)
			}
		} else if files[f.GetName()] != f.GetContent() {
			t.Fatalf("reference option changed %s", f.GetName())
		}
	}
	if len(reference.Services) != 2 || !reference.Services[0].Internal ||
		len(reference.RBAC) != 1 || reference.RBAC[0].RPC != "Create" ||
		len(reference.Events) != 1 || len(reference.Events[0].Consumers) != 1 || len(reference.Events[0].Producers) != 1 {
		t.Fatalf("reference disagrees with the service graph: %+v", reference)
	}

	var g Graph
	if err := json.Unmarshal([]byte(files["topology.json"]), &g); err != nil {
		t.Fatalf("invalid topology.json: %v\n%s", err, files["topology.json"])
	}
	if len(g.TopologicalOrder) != 2 || g.TopologicalOrder[0] != "audit.v1.AuditService" || g.TopologicalOrder[1] != "todo.v1.TodoService" {
		t.Fatalf("unexpected topological order: %v", g.TopologicalOrder)
	}
	if !strings.Contains(files["topology.mmd"], "flowchart LR") || !strings.Contains(files["topology.mmd"], "in-process") || !strings.Contains(files["topology.mmd"], "emits") || !strings.Contains(files["topology.mmd"], "consumes") {
		t.Errorf("unexpected topology.mmd:\n%s", files["topology.mmd"])
	}
	c4 := files["topology.c4"]
	for _, want := range []string{
		"element deploymentUnit",
		"unit_core = deploymentUnit 'core'",
		"client -> unit_core.todo_v1_todoservice 'HTTP / gRPC'",
		"unit_core.todo_v1_todoservice -> unit_core.audit_v1_auditservice 'in-process'",
		"view index",
		"view unit_core of unit_core",
		"link /services/todo/ '服务文档'",
	} {
		if !strings.Contains(c4, want) {
			t.Errorf("topology.c4 missing %q:\n%s", want, c4)
		}
	}
	if strings.Contains(c4, "todo_v1_todoservice -> audit_v1_auditservice") {
		t.Errorf("topology.c4 should nest services under deployment units:\n%s", c4)
	}
}
