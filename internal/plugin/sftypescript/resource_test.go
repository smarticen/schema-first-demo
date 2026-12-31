package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// The compact resource surface emits a CRUD service alongside the source
// message. Import the state from its own file, including during symbol checks.
func TestSplitResourceBinding(t *testing.T) {
	field := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("stock_count"), Number: proto.Int32(1),
		Type: descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(), Options: &descriptorpb.FieldOptions{},
	}
	state := &descriptorpb.FileDescriptorProto{
		Name: proto.String("item/v1/item.proto"), Package: proto.String("item.v1"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Item"), Field: []*descriptorpb.FieldDescriptorProto{field}}},
	}
	api := &descriptorpb.FileDescriptorProto{
		Name: proto.String("item/v1/item_sf_crud.proto"), Package: state.Package, Syntax: state.Syntax,
		Dependency: []string{state.GetName()},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: proto.String("ItemService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name: proto.String("CreateItem"), InputType: proto.String(".item.v1.Item"), OutputType: proto.String(".item.v1.Item"),
			}},
		}},
	}
	column, _ := codegen.NewResourceField("stock_count", "int64")
	spec := &codegen.ResourceSpec{Name: "item", FullName: "item.v1.ItemService", Type: "Item", Table: "items", Fields: []codegen.ResourceField{column}}
	bind := func(node bool) (*resourceModel, error) {
		t.Helper()
		files, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{state, api}})
		if err != nil {
			t.Fatal(err)
		}
		service, err := files.FindDescriptorByName(protoreflect.FullName(spec.FullName))
		if err != nil {
			t.Fatal(err)
		}
		return resourceBinding(service.(protoreflect.ServiceDescriptor), spec, make(exports), node)
	}
	model, err := bind(true)
	if err != nil {
		t.Fatal(err)
	}
	data := resourceSet{Resources: []*resourceModel{model}}
	out, err := codegen.RenderTemplate("", "web/resource.ts.tmpl", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		`ItemSchema as schema0 } from "./item/v1/item_pb.js"`,
		`ItemService as service0 } from "./item/v1/item_sf_crud_pb.js"`,
	} {
		if !strings.Contains(string(out), fragment) {
			t.Errorf("missing %q", fragment)
		}
	}
	field.Options.Jstype = descriptorpb.FieldOptions_JS_STRING.Enum()
	for _, node := range []bool{true, false} {
		if _, err := bind(node); err == nil || !strings.Contains(err.Error(), "JS_STRING") {
			t.Fatalf("unsupported bigint binding: %v", err)
		}
	}
	field.Options.Jstype = nil
	proto.SetExtension(field.Options, v2.E_FieldContract, &v2.FieldContractOptions{SqlType: "CUSTOM"})
	if _, err := bind(true); err == nil || !strings.Contains(err.Error(), "custom storage") {
		t.Fatalf("Node accepted custom SQL type: %v", err)
	}
	if _, err := bind(false); err != nil {
		t.Fatalf("browser should not depend on SQL storage: %v", err)
	}
	state.MessageType = append(state.MessageType, &descriptorpb.DescriptorProto{Name: proto.String("ItemSchema")})
	if _, err := bind(false); err == nil || !strings.Contains(err.Error(), "unambiguous") {
		t.Fatalf("wrong schema export: %v", err)
	}
}

func TestResourceDriverSelection(t *testing.T) {
	if err := generateWithDatabase(nil, "", true, "other"); err == nil || !strings.Contains(err.Error(), "unsupported TypeScript CRUD database") {
		t.Fatalf("unsupported driver accepted: %v", err)
	}
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		model := &resourceModel{ResourceSpec: codegen.ResourceSpec{Name: "item", Table: "items"}}
		data := resourceSet{Resources: []*resourceModel{model}, Dialect: dialect}
		sql, err := codegen.RenderTemplate("", "node/node_resource_sql.ts.tmpl", data)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(sql), "./resource_driver.js") != (dialect != "sqlite") {
			t.Errorf("unexpected SQL driver linkage for %s", dialect)
		}
		if dialect == "sqlite" {
			continue
		}
		driver, err := codegen.RenderTemplate("", "node/node_resource_driver.ts.tmpl", data)
		if err != nil {
			t.Fatal(err)
		}
		for db, module := range map[string]string{"postgres": "pg", "mysql": "mysql2/promise"} {
			if strings.Contains(string(driver), `from "`+module+`"`) != (dialect == db) {
				t.Errorf("unexpected %s import in %s driver", module, dialect)
			}
		}
	}
}

func TestResourceCollectionBindings(t *testing.T) {
	data := resourceSet{Resources: []*resourceModel{
		{ResourceSpec: codegen.ResourceSpec{Name: "book", Type: "Book", Table: "books"}},
		{ResourceSpec: codegen.ResourceSpec{Name: "author", Type: "Author", Table: "authors"}},
	}}
	out, err := codegen.RenderTemplate("", "web/resource.ts.tmpl", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"BookSchema as schema0",
		"AuthorSchema as schema1",
		"ResourceClient<MessageInitShape<typeof schema0>, MessageShape<typeof schema0>>",
		"ResourceClient<MessageInitShape<typeof schema1>, MessageShape<typeof schema1>>",
		"export const resources = [",
		"entry0, entry1,",
		"] as const satisfies readonly ResourceDefinition[]",
	} {
		if !strings.Contains(string(out), fragment) {
			t.Errorf("missing resource binding %q", fragment)
		}
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.HasPrefix(line, "export ") && !strings.HasPrefix(line, "export type ") && !strings.HasPrefix(line, "export const resources = ") {
			t.Errorf("unexpected runtime export %q", line)
		}
	}
}
