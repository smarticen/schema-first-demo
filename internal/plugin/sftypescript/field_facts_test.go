package sftypescript

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sftopology"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

// Use one descriptor graph for the reference, editable controls, templates and
// scoped MCP client. Changing a single limit must update every projection.
func TestFieldFactsAcrossProjections(t *testing.T) {
	for _, limit := range []uint64{0, 3} {
		state, api := pageFiles("metrology", "Probe", "Probes")
		msg := state.MessageType[0]
		msg.Field[2].Type = descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()
		scope, label := msg.Field[1], msg.Field[3]
		scope.JsonName = proto.String("boundTeam")
		proto.SetExtension(scope.Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
		// Ignoring the validation rule must preserve AIP REQUIRED + IMMUTABLE.
		proto.GetExtension(label.Options, validate.E_Field).(*validate.FieldRules).SetIgnore(validate.Ignore_IGNORE_ALWAYS)

		note := msg.Field[6]
		note.Name, note.JsonName = proto.String("zero_mark"), proto.String("mark")
		note.Type, note.TypeName = descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), nil
		msg.OneofDecl = []*descriptorpb.OneofDescriptorProto{{Name: proto.String("_zero_mark")}}
		note.OneofIndex, note.Proto3Optional = proto.Int32(0), proto.Bool(true)
		proto.SetExtension(note.Options, validate.E_Field, validate.FieldRules_builder{
			Required: proto.Bool(true), String: validate.StringRules_builder{MaxLen: &limit, MaxBytes: proto.Uint64(8)}.Build(),
		}.Build())

		read := api.Service[0].Method[5]
		read.Name, read.InputType = proto.String("Preview"), proto.String(".metrology.Probe")
		read.Options = new(descriptorpb.MethodOptions)
		proto.SetExtension(read.Options, v2.E_Port, &v2.PortOptions{
			Meta:      map[string]string{"mcp_tool": "probe.preview"},
			Policy:    &v2.PolicySpec{Auth: &v2.AuthPolicySpec{ScopeField: "team_id", Permissions: []string{"probe:read"}}},
			Operation: &v2.OperationSpec{Kind: v2.OperationSpec_KIND_QUERY},
		})
		opts := codegen.Options{GoModule: "example.org/lab", Connect: true}
		gen, err := opts.NewPlugin(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
			protodesc.ToFileDescriptorProto(emptypb.File_google_protobuf_empty_proto),
			protodesc.ToFileDescriptorProto(fieldmaskpb.File_google_protobuf_field_mask_proto), state, api,
		}})
		if err != nil {
			t.Fatal(err)
		}
		model, err := codegen.ParsePlugin(opts, gen)
		if err != nil {
			t.Fatal(err)
		}
		input := model.Services[0].Methods[5].InputFields[6]
		if !input.Required || !input.Facts.HasPresence || input.Facts.NonZero || input.Facts.JSONName != "mark" {
			t.Fatalf("template input: %+v", input)
		}
		docs, err := sftopology.ProjectReference(gen, model.Arch)
		if err != nil {
			t.Fatal(err)
		}
		fields := docs.Models["metrology.Probe"]
		if !fields[3].Immutable || !fields[3].Required || len(fields[3].Constraints) != 0 || !fields[6].Required ||
			!slices.Equal(fields[6].Constraints, []string{"string.max_len=" + strconv.FormatUint(limit, 10), "string.max_bytes=8"}) {
			t.Fatalf("reference fields: %+v", fields)
		}
		pages, err := projectTestPages(t, state, api)
		if err != nil {
			t.Fatal(err)
		}
		page := pages[0]
		if page.Fields[0].HasMaxLength || !page.Fields[0].Required || !page.Fields[0].Immutable || !page.Fields[2].OutputOnly {
			t.Fatalf("editable fields: %+v", page.Fields)
		}
		body, err := codegen.RenderTemplate("", "web/pages/resource.tsx.tmpl", page)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "required: true, presenceOnly: true, max: "+strconv.FormatUint(limit, 10)) {
			t.Fatalf("missing explicit presence or limit: %s", body)
		}
		client, err := model.MCPReadClient()
		if err != nil {
			t.Fatal(err)
		}
		schema, err := json.Marshal(client.Tools[0].Schema)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(schema), "team_id") || strings.Contains(string(schema), "boundTeam") ||
			!strings.Contains(string(schema), `"required":["display_name","zero_mark"]`) ||
			!strings.Contains(string(schema), `"zero_mark":{"maxLength":`+strconv.FormatUint(limit, 10)+`,"type":"string"}`) {
			t.Fatalf("scoped input: %s", schema)
		}
	}
}
