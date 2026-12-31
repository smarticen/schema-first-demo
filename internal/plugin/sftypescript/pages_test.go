package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

// The API and state live in different files and use non-default envelope
// names. Method names alone are insufficient to produce a working page.
func pageFiles(pkg, name, plural string) (state, api *descriptorpb.FileDescriptorProto) {
	prefix := "." + pkg + "."
	text := descriptorpb.FieldDescriptorProto_TYPE_STRING
	field := func(name string, kind descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Type: kind.Enum(), Options: &descriptorpb.FieldOptions{}}
	}
	object := func(name, typ string) *descriptorpb.FieldDescriptorProto {
		f := field(name, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE)
		f.TypeName = proto.String(typ)
		return f
	}
	message := func(name string, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
		for i, f := range fields {
			f.Number = proto.Int32(int32(i + 1))
		}
		return &descriptorpb.DescriptorProto{Name: proto.String(name), Field: fields, Options: &descriptorpb.MessageOptions{}}
	}
	label := field("display_name", text)
	proto.SetExtension(label.Options, v2.E_FieldContract, &v2.FieldContractOptions{Meta: map[string]string{"label": "名称", "multiline": "true"}})
	proto.SetExtension(label.Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED, annotations.FieldBehavior_IMMUTABLE})
	rules := new(validate.FieldRules)
	rules.SetString(&validate.StringRules{MinLen: proto.Uint64(2), MaxLen: proto.Uint64(40)})
	proto.SetExtension(label.Options, validate.E_Field, rules)
	ids := field("links", text)
	ids.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	computed := field("score", descriptorpb.FieldDescriptorProto_TYPE_INT32)
	proto.SetExtension(computed.Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_OUTPUT_ONLY})
	record := message(name, field("id", text), field("team_id", text), field("etag", descriptorpb.FieldDescriptorProto_TYPE_INT64), label, ids, computed, object("config", ".google.protobuf.Empty"))
	proto.SetExtension(record.Options, v2.E_TypeContract, &v2.TypeContractOptions{Crud: &v2.CrudOptions{Title: "目录", DisplayField: "display_name"}})
	state = &descriptorpb.FileDescriptorProto{
		Name: proto.String(pkg + "/state.proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		Dependency: []string{"google/protobuf/empty.proto"}, MessageType: []*descriptorpb.DescriptorProto{record},
	}
	method := func(verb, input, output string) *descriptorpb.MethodDescriptorProto {
		return &descriptorpb.MethodDescriptorProto{Name: proto.String(verb), InputType: proto.String(prefix + input), OutputType: proto.String(output)}
	}
	svc := &descriptorpb.ServiceDescriptorProto{Name: proto.String("Catalog"), Options: &descriptorpb.ServiceOptions{},
		Method: []*descriptorpb.MethodDescriptorProto{
			method("Create"+name, "New", prefix+name), method("Get"+name, "Key", prefix+name), method("Update"+name, "Edit", prefix+name),
			method("Delete"+name, "Key", ".google.protobuf.Empty"), method("List"+plural, "Filter", prefix+"Result"),
			method("RunJob", "New", ".google.protobuf.Empty"),
		},
	}
	proto.SetExtension(svc.Options, v2.E_Cell, &v2.CellOptions{State: &v2.StateSpec{StateMessage: pkg + "." + name, ScopeField: "team_id", VersionField: "etag"}})
	rows := object("matched_rows", prefix+name)
	rows.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	api = &descriptorpb.FileDescriptorProto{
		Name: proto.String(pkg + "/api.proto"), Package: state.Package, Syntax: state.Syntax, Service: []*descriptorpb.ServiceDescriptorProto{svc},
		Dependency: []string{state.GetName(), "google/protobuf/empty.proto", "google/protobuf/field_mask.proto"},
		MessageType: []*descriptorpb.DescriptorProto{
			message("New", object("new_data", prefix+name)),
			message("Edit", object("new_data", prefix+name), object("update_mask", ".google.protobuf.FieldMask")),
			message("Key", field("id", text)),
			message("Filter", field("team_id", text), field("page_size", descriptorpb.FieldDescriptorProto_TYPE_INT32), field("page_token", text)),
			message("Result", rows, field("next_page_token", text)),
		},
	}
	return state, api
}

func projectTestPages(t *testing.T, files ...*descriptorpb.FileDescriptorProto) ([]Page, error) {
	t.Helper()
	set := &descriptorpb.FileDescriptorSet{File: append([]*descriptorpb.FileDescriptorProto{
		protodesc.ToFileDescriptorProto(emptypb.File_google_protobuf_empty_proto),
		protodesc.ToFileDescriptorProto(fieldmaskpb.File_google_protobuf_field_mask_proto)}, files...)}
	gen, err := (codegen.Options{GoModule: "example.com/test"}).NewPlugin(set)
	if err != nil {
		t.Fatal(err)
	}
	var descriptors []protoreflect.FileDescriptor
	for _, f := range gen.Files {
		descriptors = append(descriptors, f.Desc)
	}
	arch, err := archir.BuildFromFiles(descriptors)
	if err != nil {
		t.Fatal(err)
	}
	plan := &Plan{gen: gen, Application: plugin.Application{Arch: arch}, Services: PlanServices(set.File, arch, v2.TargetLanguage_TARGET_LANGUAGE_GO)}
	return plan.Pages()
}

func TestResourcePages(t *testing.T) {
	book, catalog := pageFiles("books", "Book", "Books")
	people, directory := pageFiles("people", "Person", "People")
	person := people.MessageType[0]
	proto.ClearExtension(person.Options, v2.E_TypeContract)
	proto.SetExtension(person.Options, annotations.E_Resource, &annotations.ResourceDescriptor{Type: "directory.example.com/Person"})
	proto.SetExtension(book.MessageType[0].Field[4].Options, annotations.E_ResourceReference, &annotations.ResourceReference{Type: "directory.example.com/Person"})
	pages, err := projectTestPages(t, people, directory, book, catalog)
	if err != nil || len(pages) != 2 {
		t.Fatalf("want one page per state, got %+v, %v", pages, err)
	}
	p := pages[0]
	if p.Name != "Book" || p.Title != "目录" || p.Display != "displayName" || p.Property != "newData" || p.Items != "matchedRows" ||
		p.Module != "books/state_pb.js" || p.Schema != "BookSchema" || p.QueryModule != "books/api-Catalog_connectquery.js" ||
		p.Scope != "teamId" || p.Version != "etag" || !p.Paginated || len(p.Fields) != 4 {
		t.Fatalf("incorrect binding: %+v", p)
	}
	label, ref := p.Fields[0], p.Fields[1]
	if label.Name != "display_name" || label.Prop != "displayName" || !label.Required || !label.Immutable || !label.Multiline ||
		label.Label != "名称" || label.MinLength != 2 || label.MaxLength != 40 || !p.Fields[2].OutputOnly || p.Fields[2].Kind != "int32" {
		t.Fatalf("lost field contract: %+v", p.Fields)
	}
	if ref.Reference != "Person" || !ref.Repeated || ref.RefPlural != "People" || ref.RefDisplay != "displayName" || ref.RefScope != "teamId" ||
		p.Fields[3].Kind != "custom" || pages[1].Fields[1].Kind != "custom" {
		t.Fatalf("bad reference or custom field: %+v", pages)
	}
	rendered, err := codegen.RenderTemplate("", "web/pages/resource.tsx.tmpl", p)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"../books/state_pb.js", "../books/api-Catalog_connectquery.js", "page.matchedRows",
		"usePeople as useOptions_links", "teamId: scope", "newData: draft", "newData: resource",
	} {
		if !strings.Contains(string(rendered), fragment) {
			t.Errorf("page template did not bind %q", fragment)
		}
	}
	proto.GetExtension(catalog.Service[0].Options, v2.E_Cell).(*v2.CellOptions).State.ScopeField = ""
	if _, err := projectTestPages(t, book, catalog, people, directory); err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("unscoped resource lookup: %v", err)
	}
}

func TestApplicationRoutes(t *testing.T) {
	book, catalog := pageFiles("books", "Book", "Books")
	team, directory := pageFiles("teams", "Team", "Teams")
	const parent = "directory.example.com/Team"
	proto.SetExtension(team.MessageType[0].Options, annotations.E_Resource, &annotations.ResourceDescriptor{Type: parent})
	proto.GetExtension(directory.Service[0].Options, v2.E_Cell).(*v2.CellOptions).State.ScopeField = ""
	proto.SetExtension(book.MessageType[0].Field[1].Options, annotations.E_ResourceReference, &annotations.ResourceReference{Type: parent})
	pages, err := projectTestPages(t, book, catalog, team, directory)
	if err != nil || len(pages) != 2 || pages[0].Parent != "Team" || pages[1].Parent != "" {
		t.Fatalf("missing scope navigation: %+v, %v", pages, err)
	}
	app, err := codegen.RenderTemplate("", "web/pages/app.tsx.tmpl", pages)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{`parent: "Team", scoped: true`, "list: rpc0.listBooks", "edit: rpc0.updateBook", "detail: rpc1.getTeam", "create: rpc1.createTeam", "createHashRouter(", "<RouterProvider router={router} />"} {
		if !strings.Contains(string(app), code) {
			t.Errorf("missing route binding %s", code)
		}
	}
	if strings.Contains(string(app), "runJob") {
		t.Error("unrelated RPC became a page")
	}
}

func TestPageOptIn(t *testing.T) {
	for _, mode := range []string{"unmarked", "internal", "remote", "incomplete", "starter"} {
		state, api := pageFiles("books", "Book", "Books")
		cell := proto.GetExtension(api.Service[0].Options, v2.E_Cell).(*v2.CellOptions)
		switch mode {
		case "unmarked":
			proto.ClearExtension(state.MessageType[0].Options, v2.E_TypeContract)
			proto.SetExtension(api.MessageType[0].Options, v2.E_TypeContract, &v2.TypeContractOptions{Crud: &v2.CrudOptions{}})
		case "internal":
			cell.Internal = true
		case "remote":
			cell.Deployment = &v2.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT}
		case "incomplete":
			api.Service[0].Method = api.Service[0].Method[:1]
		case "starter":
			cell.Domain = "book"
			cell.Meta = map[string]string{"sf.starter": "crud"}
			status := &descriptorpb.EnumDescriptorProto{Name: proto.String("BookStatus")}
			for i, s := range []string{"UNSPECIFIED", "ACTIVE", "DELETED"} {
				status.Value = append(status.Value, &descriptorpb.EnumValueDescriptorProto{Name: proto.String("BOOK_STATUS_" + s), Number: proto.Int32(int32(i))})
			}
			state.EnumType = []*descriptorpb.EnumDescriptorProto{status}
			state.MessageType[0].Field = append(state.MessageType[0].Field, &descriptorpb.FieldDescriptorProto{
				Name: proto.String("status"), Number: proto.Int32(8), Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".books.BookStatus"),
			})
		}
		if pages, err := projectTestPages(t, state, api); err != nil || len(pages) != 0 {
			t.Errorf("%s must not emit a page: %+v, %v", mode, pages, err)
		}
	}
}

func TestPageInvalidContracts(t *testing.T) {
	for _, want := range []string{"update_mask", "repeated", "unary", "display_field", "resource_reference", "pages/Book.tsx", "pages/App.tsx", "next_page_token", "same resource field", "must return", "unsupported required argument"} {
		state, api := pageFiles("books", "Book", "Books")
		files := []*descriptorpb.FileDescriptorProto{state, api}
		switch want {
		case "update_mask":
			api.MessageType[1].Field[1].TypeName = proto.String(".google.protobuf.Empty")
		case "repeated":
			api.MessageType[4].Field[0].Label = nil
		case "unary":
			api.Service[0].Method[0].ClientStreaming = proto.Bool(true)
		case "display_field":
			proto.GetExtension(state.MessageType[0].Options, v2.E_TypeContract).(*v2.TypeContractOptions).Crud.DisplayField = "missing"
		case "resource_reference":
			proto.SetExtension(state.MessageType[0].Field[4].Options, annotations.E_ResourceReference, &annotations.ResourceReference{Type: "other.example.com/Missing"})
		case "pages/App.tsx":
			app, routes := pageFiles("apps", "App", "Apps")
			files = append(files, app, routes)
		case "pages/Book.tsx":
			other, duplicate := pageFiles("other", "Book", "Books")
			files = append(files, other, duplicate)
		case "next_page_token":
			api.MessageType[4].Field = api.MessageType[4].Field[:1]
		case "same resource field":
			api.MessageType[1].Field[0].Name = proto.String("item")
		case "must return":
			for _, method := range api.Service[0].Method[:3] {
				method.OutputType = proto.String(".google.protobuf.Empty")
			}
		case "unsupported required argument":
			extra := proto.CloneOf(state.MessageType[0].Field[3])
			api.MessageType[0].Field = append(api.MessageType[0].Field, extra)
		}
		if _, err := projectTestPages(t, files...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q error, got %v", want, err)
		}
	}
}
