package codegen

import (
	"strings"
	"testing"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestStringChoices(t *testing.T) {
	app, shared := inputDescriptors()
	opt := new(descriptorpb.FieldOptions)
	proto.SetExtension(opt, validate.E_Field, validate.FieldRules_builder{
		String: validate.StringRules_builder{In: []string{"", "ready"}}.Build(),
	}.Build())
	shared.MessageType[0].Field = []*descriptorpb.FieldDescriptorProto{
		{Name: proto.String("state"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: opt},
		{Name: proto.String("kind"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		{Name: proto.String("tags"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()},
		{Name: proto.String("count"), Number: proto.Int32(4), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
	}
	m, err := ParseDescriptors(Options{IncludeFile: func(name string) bool { return name == app.GetName() }},
		&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{shared, app}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := decodeStructuredData([]byte("choices: [{id: ready, label: Ready, tone: good}, {id: '', label: All}]"))
	if err != nil {
		t.Fatal(err)
	}
	choices := rows.(map[string]any)["choices"].([]any)
	got, err := m.StringChoices("shared.Row.state", choices)
	if err != nil || got[0].(map[string]any)["tone"] != "good" {
		t.Fatal(got, err)
	}
	if _, err = m.StringChoices("shared.Row.kind", choices[:1]); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		field  string
		values []any
		want   string
	}{
		{"shared.Row.kind", nil, "empty"},
		{"shared.Row.state", choices[:1], "missing choice"},
		{"shared.Row.state", []any{map[string]any{"id": "done", "label": "Done"}}, "outside"},
		{"shared.Row.kind", []any{choices[0], choices[0]}, "duplicate"},
		{"shared.Row.kind", []any{map[string]any{"id": "bad", "label": " "}}, "requires"},
		{"shared.Row.kind", []any{false}, "requires"},
		{"shared.Row.tags", choices, "singular"},
		{"shared.Row.count", choices, "singular"},
		{"shared.Row.stale", choices, "singular"},
		{"missing.Row.state", choices, "unknown protobuf message"},
		{"bad field", choices, "protobuf field"},
	} {
		if _, err = m.StringChoices(tc.field, tc.values); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.field, err, tc.want)
		}
	}
}
