package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestProtoDataUsesLocalDescriptorsAndValidation(t *testing.T) {
	app, shared := inputDescriptors()
	opts := new(descriptorpb.FieldOptions)
	proto.SetExtension(opts, validate.E_Field, validate.FieldRules_builder{
		String: validate.StringRules_builder{MinBytes: proto.Uint64(3)}.Build(),
	}.Build())
	shared.MessageType[0].Field = []*descriptorpb.FieldDescriptorProto{
		{Name: proto.String("book_title"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: opts},
		{Name: proto.String("total"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum()},
	}
	model, err := ParseDescriptors(Options{IncludeFile: func(name string) bool { return name == app.GetName() }},
		&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{shared, app}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "book.json.tmpl"), []byte(`{{toJSON (.ProtoData "shared.Row" .Data.book)}}`), 0644); err != nil {
		t.Fatal(err)
	}
	model.Data, err = decodeStructuredData([]byte("book: {book_title: 书, total: 9007199254740993}"))
	if err != nil {
		t.Fatal(err)
	}
	var got string
	if err := RenderTemplates(dir, model, func(_ string, raw []byte) error { got = string(raw); return nil }); err != nil {
		t.Fatal(err)
	}
	if got != `{"bookTitle":"书","total":"9007199254740993"}` {
		t.Fatal(got)
	}
	for _, tc := range []struct{ name, raw, want string }{
		{"shared.Row", `{bookTitle: ab}`, "validate shared.Row"},
		{"shared.Row", `{bookTitle: abc, unknown: 4}`, "unknown field"},
		{"shared.Row", `{bookTitle: abc, total: 1.5}`, "decode shared.Row"},
		{"shared.Row", `{bookTitle: abc, book_title: xyz}`, "duplicate field"},
		{"google.protobuf.FileDescriptorProto", `{}`, "unknown protobuf message"},
	} {
		data, err := decodeStructuredData([]byte(tc.raw))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = model.ProtoData(tc.name, data); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: expected %q, got %v", tc.name, tc.raw, tc.want, err)
		}
	}
}
