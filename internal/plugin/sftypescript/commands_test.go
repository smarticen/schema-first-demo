package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestCommandFormSelection(t *testing.T) {
	for _, tc := range []struct {
		method     string
		node, form bool
	}{
		{"Update", false, true},
		{"List", false, false},
		{"Update", true, false},
	} {
		req := inventoryReaders(t, false, false, tc.method)
		gen, err := (protogen.Options{}).New(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := generate(gen, "", tc.node); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range gen.Response().File {
			switch f.GetName() {
			case "pages/controls.tsx":
				found = true
				if !strings.Contains(f.GetContent(), "export const commandForms") {
					t.Fatal("missing command forms")
				}
			case "sdk.ts", "views.ts":
				if strings.Contains(f.GetContent(), `from "react"`) || strings.Contains(f.GetContent(), "controls.js") {
					t.Fatalf("React leaked into %s", f.GetName())
				}
			case "pages/App.tsx":
				t.Fatal("a command does not own an application route")
			}
		}
		if found != tc.form {
			t.Fatalf("%s node=%t: form generated=%t", tc.method, tc.node, found)
		}
	}
}

func TestCommandFormEditableFields(t *testing.T) {
	req := inventoryReaders(t, false, true, "Update")
	file := req.ProtoFile[0]
	port := proto.GetExtension(file.Service[0].Method[0].Options, v2.E_Port).(*v2.PortOptions)
	port.Policy = &v2.PolicySpec{Auth: &v2.AuthPolicySpec{ScopeField: "page_token"}}
	msg := file.MessageType[0]
	for i, name := range []string{"contact", "serial", "computed", "settings", "operators", "packed", "raw_data"} {
		opts := new(descriptorpb.FieldOptions)
		f := &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(int32(6 + i)),
			Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: opts}
		switch name {
		case "contact":
			proto.SetExtension(opts, v2.E_FieldContract, &v2.FieldContractOptions{Pii: true})
		case "serial":
			proto.SetExtension(opts, v2.E_FieldContract, &v2.FieldContractOptions{Immutable: true})
		case "computed":
			proto.SetExtension(opts, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_OUTPUT_ONLY})
		case "settings":
			f.Type, f.TypeName = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), proto.String(".store.v1.Item")
		case "operators":
			f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
		case "packed":
			f.Type, opts.Jstype = descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(), descriptorpb.FieldOptions_JS_STRING.Enum()
		case "raw_data":
			f.Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
		}
		msg.Field = append(msg.Field, f)
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Prepare(gen, v2.TargetLanguage_TARGET_LANGUAGE_GO, "none")
	if err != nil {
		t.Fatal(err)
	}
	command := plan.views.Commands[0]
	if len(command.Inputs) != 3 || command.Inputs[0].Prop != "stockCount" || command.Inputs[1].Prop != "constructor$" {
		t.Fatalf("unexpected editable fields: %+v", command.Inputs)
	}
}
