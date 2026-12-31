package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func inventoryPlugin(t *testing.T, projection, invalidates []string) *protogen.Plugin {
	t.Helper()
	field := func(name string, n int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{Name: &name, Number: &n, Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()}
	}
	count := field("stock_count", 1)
	count.JsonName = proto.String("custom")
	note := field("note_text", 3)
	note.OneofIndex = proto.Int32(0)
	method := func(name string, op *v2.OperationSpec) *descriptorpb.MethodDescriptorProto {
		opts := new(descriptorpb.MethodOptions)
		proto.SetExtension(opts, v2.E_Port, &v2.PortOptions{Operation: op})
		item := proto.String(".store.v1.Item")
		return &descriptorpb.MethodDescriptorProto{Name: &name, InputType: item, OutputType: item, Options: opts}
	}
	file := &descriptorpb.FileDescriptorProto{
		Name: proto.String("inventory.proto"), Package: proto.String("store.v1"), Syntax: proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/store/v1")},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Item"), Field: []*descriptorpb.FieldDescriptorProto{count, field("constructor", 2), note},
			OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("item_info")}},
		}},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Inventory"), Method: []*descriptorpb.MethodDescriptorProto{
			method("Update", &v2.OperationSpec{Kind: v2.OperationSpec_KIND_COMMAND, Invalidates: invalidates}),
			method("List", &v2.OperationSpec{Kind: v2.OperationSpec_KIND_QUERY, View: "stock", Projection: projection}),
			method("Get", &v2.OperationSpec{Kind: v2.OperationSpec_KIND_QUERY, View: "detail"}),
		}}},
	}
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{FileToGenerate: []string{file.GetName()}, ProtoFile: []*descriptorpb.FileDescriptorProto{file}})
	if err != nil {
		t.Fatal(err)
	}
	return gen
}

func TestViewBindings(t *testing.T) {
	gen := inventoryPlugin(t, []string{"stock_count", "constructor", "note_text"}, []string{"stock", "detail"})
	if err := Generate(gen, ""); err != nil {
		t.Fatal(err)
	}
	var views string
	for _, f := range gen.Response().File {
		if f.GetName() == "views.ts" {
			views = f.GetContent()
		}
	}
	for _, want := range []string{
		`["stock"]`, `services["store.v1.Inventory"].method.list`, `"stockCount": value.stockCount`, `"constructor$": value.constructor$`,
		`"noteText": value.itemInfo.case === "noteText" ? value.itemInfo.value : undefined`,
		`return value;`, `"/store.v1.Inventory/Update": command(services["store.v1.Inventory"].method.update, ["detail", "stock"`,
	} {
		if !strings.Contains(views, want) {
			t.Errorf("missing %q in %s", want, views)
		}
	}
	write, notify, _ := strings.Cut(views, "const output = await callUnaryMethod(")
	if strings.Contains(write, "invalidate(view)") || !strings.Contains(notify, "invalidate(view)") {
		t.Fatal("invalidation must only run after a successful RPC")
	}
}

func TestViewExplicitScalarPresence(t *testing.T) {
	req := inventoryPlugin(t, []string{"stock_count", "constructor", "note_text"}, nil).Request
	file := req.ProtoFile[0]
	file.Syntax = proto.String("proto2")
	for _, field := range file.MessageType[0].Field {
		field.Label = descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	}
	file.MessageType[0].Field[0].DefaultValue = proto.String("pending")
	views := renderInventoryViews(t, req)
	for _, want := range []string{
		"  isFieldSet,",
		`"stockCount": isFieldSet(value, services["store.v1.Inventory"].method.list.output.field.stockCount) ? value.stockCount : undefined`,
		`"constructor$": isFieldSet(value, services["store.v1.Inventory"].method.list.output.field.constructor$) ? value.constructor$ : undefined`,
		`"noteText": value.itemInfo.case === "noteText" ? value.itemInfo.value : undefined`,
	} {
		if !strings.Contains(views, want) {
			t.Errorf("missing %q in %s", want, views)
		}
	}
}

func TestInvalidViewBindings(t *testing.T) {
	for _, tc := range []struct {
		field, view string
		node        bool
		want        string
	}{
		{"custom", "stock", false, "unknown projection"},
		{"stock_count", "missing", false, "unknown view"},
		{"stock_count", "stock", true, "unsupported"},
	} {
		gen := inventoryPlugin(t, []string{tc.field}, []string{tc.view})
		if err := generate(gen, "", tc.node); err == nil || !strings.Contains(err.Error(), tc.want) || len(gen.Response().File) != 0 {
			t.Fatalf("want %q before emission, got %v", tc.want, err)
		}
	}
}

func inventoryReaders(t *testing.T, list, token bool, only string) *pluginpb.CodeGeneratorRequest {
	t.Helper()
	req := inventoryPlugin(t, []string{"stock_count"}, nil).Request
	file := req.ProtoFile[0]
	if only != "" {
		for _, method := range file.Service[0].Method {
			if method.GetName() == only {
				file.Service[0].Method = []*descriptorpb.MethodDescriptorProto{method}
				break
			}
		}
	}
	msg := file.MessageType[0]
	if list {
		msg.Field[0].Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	}
	for i, name := range []string{"next_page_token", "page_token"} {
		if i == 1 && !token {
			continue
		}
		msg.Field = append(msg.Field, &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(int32(i + 4)), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()})
	}
	return req
}

func renderInventoryViews(t *testing.T, req *pluginpb.CodeGeneratorRequest) string {
	t.Helper()
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen, ""); err != nil {
		t.Fatal(err)
	}
	for _, file := range gen.Response().File {
		if file.GetName() == "views.ts" {
			return file.GetContent()
		}
	}
	t.Fatal("no generated views")
	return ""
}

func TestViewReadersInferOnlyPlainTokenCollections(t *testing.T) {
	for _, tc := range []struct {
		name              string
		list, token, want bool
	}{
		{"page", true, true, true}, {"scalar", false, true, false}, {"missing request token", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			views := renderInventoryViews(t, inventoryReaders(t, tc.list, tc.token, ""))
			if !strings.Contains(views, `async ["stock"]`) || !strings.Contains(views, "if (!enabled) return view.select(create(view.method.output))") ||
				strings.Contains(views, "return collectPages(") != tc.want {
				t.Fatal(views)
			}
			if tc.want {
				for _, marker := range []string{
					`Omit<MessageInitShape<D>, keyof Message | "pageToken">`,
					`input: PageInput<typeof views["stock"]`,
					"view.select(page).stockCount", "{ ...input, pageToken }, { signal }",
				} {
					if !strings.Contains(views, marker) {
						t.Errorf("missing %q in %s", marker, views)
					}
				}
			} else if strings.Contains(views, "type PageInput") || strings.Contains(views, "type Message,") {
				t.Fatalf("single reads should not import pagination types: %s", views)
			}
		})
	}
}

func TestOptionalPageTokensKeepSingleResponse(t *testing.T) {
	for _, name := range []string{"page_token", "next_page_token"} {
		t.Run(name, func(t *testing.T) {
			req := inventoryReaders(t, true, true, "List")
			msg := req.ProtoFile[0].MessageType[0]
			for _, field := range msg.Field {
				if field.GetName() == name {
					field.Proto3Optional = proto.Bool(true)
					field.OneofIndex = proto.Int32(int32(len(msg.OneofDecl)))
					msg.OneofDecl = append(msg.OneofDecl, &descriptorpb.OneofDescriptorProto{Name: proto.String("_" + name)})
				}
			}
			if src := renderInventoryViews(t, req); strings.Contains(src, "collectPages") || !strings.Contains(src, "return view.select(await callUnaryMethod") {
				t.Fatal(src)
			}
		})
	}
}

// A command-only, paged-only or single-read SDK should have no unused imports.
func TestViewImportsFollowOperations(t *testing.T) {
	for _, method := range []string{"Update", "List", "Get"} {
		t.Run(method, func(t *testing.T) {
			src := renderInventoryViews(t, inventoryReaders(t, true, true, method))
			imports, _, _ := strings.Cut(src, "export const views")
			for name, want := range map[string]bool{
				"type DescMethodUnary": method == "Update",
				"type DescMessage":     method != "Get",
				"type MessageShape":    method != "Update",
				"type Message,":        method == "List",
				"collectPages":         method == "List",
				"create,":              method == "Get",
				"isFieldSet,":          false,
			} {
				if strings.Contains(imports, name) != want {
					t.Errorf("expected import %q = %t for %s:\n%s", name, want, method, imports)
				}
			}
		})
	}
}
