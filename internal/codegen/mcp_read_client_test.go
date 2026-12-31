package codegen

import (
	"encoding/json"
	"strings"
	"testing"

	"schema-first-demo/internal/archir"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"buf.build/go/protovalidate"
	"github.com/bufbuild/protocompile"
	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

func readClientModel(t *testing.T, extra string, configure ...func(*descriptorpb.FileDescriptorProto)) *ProjectModel {
	t.Helper()
	src := map[string]string{"books.proto": `syntax="proto3"; package books;
	option go_package="example.org/store/api/books";
	message Filter {int32 min_count=1; repeated string tags=2;}
	message Input {
		string tenant_key=1 [json_name="chosenTenant"];
		repeated Filter filters=2;
		map<string,Filter> facets=3;
		bool include_titles=4;
		` + extra + `
	}
	message Output {string title=1;}
	service Reader {rpc read_books(Input) returns(Output);rpc Untagged(Input) returns(Output);}`}
	compiler := protocompile.Compiler{Resolver: &protocompile.SourceResolver{Accessor: protocompile.SourceAccessorFromMap(src)}}
	files, err := compiler.Compile(t.Context(), "books.proto")
	if err != nil {
		t.Fatal(err)
	}
	file := protodesc.ToFileDescriptorProto(files[0])
	for _, set := range configure {
		set(file)
	}
	m, err := ParseDescriptors(Options{GoModule: "example.org/store", Connect: true}, &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file}})
	if err != nil {
		t.Fatal(err)
	}
	op := archir.Operation{Service: "books.Reader", Method: "read_books", ScopeField: "tenant_key", Kind: "query"}
	m.Operations = []archir.Operation{op}
	method := m.Services[0].Methods[0]
	method.Meta = map[string]string{"mcp_tool": "books.search"}
	method.Auth = &AuthPolicy{Permissions: []string{"books:read"}, ScopeField: op.ScopeField}
	return m
}

func TestMCPReadClient(t *testing.T) {
	m := readClientModel(t, "")
	name, body, err := RenderPreset("mcp-read-client", m)
	if err != nil {
		t.Fatal(err)
	}
	if name != "mcp_read_client_gen.go" || strings.Contains(string(body), "Untagged") {
		t.Fatalf("unexpected output %s:\n%s", name, body)
	}
	for _, want := range []string{"connect.NewClient[", `"/books.Reader/read_books"`, "in.TenantKey = scope", `"tenant_key", "chosenTenant"`, "UseProtoNames: true", "EmitDefaultValues: true"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	client, err := m.MCPReadClient()
	if err != nil || len(client.Tools) != 1 || len(client.Packages) != 1 {
		t.Fatalf("bad projection: %+v %v", client, err)
	}
	schema, err := json.Marshal(client.Tools[0].Schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args  string
		valid bool
	}{
		{`{"filters":[{"min_count":1,"tags":["abc"]}],"facets":{"x":{"min_count":2}},"include_titles":true}`, true},
		{`{"tenant_key":""}`, false}, {`{"chosenTenant":null}`, false}, {`{"filters":[{"minCount":2}]}`, false}, {`{"facets":{"x":{"illegal":true}}}`, false}, {`{"filters":[{"min_count":"one"}]}`, false},
	} {
		var args any
		if err := json.Unmarshal([]byte(tc.args), &args); err != nil {
			t.Fatal(err)
		}
		err := validateAgainstJSONSchema("tool.json", schema, args)
		if (err == nil) != tc.valid {
			t.Errorf("%s: %v; schema %s", tc.args, err, schema)
		}
	}
}

func TestMCPReadClientRequiresExplicitBoundQueries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ProjectModel, *MethodModel)
	}{
		{"hidden", func(m *ProjectModel, _ *MethodModel) { m.Services[0].Internal = true }},
		{"implicit", func(m *ProjectModel, _ *MethodModel) { m.Operations = nil }},
		{"command", func(m *ProjectModel, _ *MethodModel) { m.Operations[0].Kind = "command" }},
		{"event", func(_ *ProjectModel, f *MethodModel) { f.EmitsEvents = []string{"update"} }},
		{"stream", func(_ *ProjectModel, f *MethodModel) { f.ClientStream = true }},
		{"public", func(_ *ProjectModel, f *MethodModel) { f.Auth.Public = true }},
		{"missing_auth", func(_ *ProjectModel, f *MethodModel) { f.Auth = nil }},
		{"ambiguous_permission", func(_ *ProjectModel, f *MethodModel) { f.Auth.Permissions = []string{"one", "two"} }},
		{"unbound", func(_ *ProjectModel, f *MethodModel) { f.Auth.ScopeField = "" }},
		{"non_string", func(m *ProjectModel, f *MethodModel) {
			m.Operations[0].ScopeField = "include_titles"
			f.Auth.ScopeField = "include_titles"
		}},
		{"duplicate", func(m *ProjectModel, f *MethodModel) { m.Services[0].Methods[1].Meta = f.Meta }},
		{"invalid_name", func(_ *ProjectModel, f *MethodModel) { f.Meta["mcp_tool"] = "read books" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := readClientModel(t, "")
			tc.change(model, model.Services[0].Methods[0])
			if _, _, err := RenderPreset("mcp-read-client", model); err == nil {
				t.Fatal("accepted invalid MCP binding")
			}
			if _, _, err := RenderPreset("mcp", model); err != nil {
				t.Fatalf("MCP catalog should render independently of read-client requirements: %v", err)
			}
		})
	}
	for _, extra := range []string{"bytes blob=5;", "Input recursive=5;", "map<int32,string> numbers=5;"} {
		if _, _, err := RenderPreset("mcp-read-client", readClientModel(t, extra)); err == nil {
			t.Errorf("accepted unsupported field %s", extra)
		}
	}
}

// Check the projected subset with the real server-side validation libraries.
func TestMCPFieldFactsMatchValidators(t *testing.T) {
	m := readClientModel(t, "optional string marker=5; string query=6;", func(file *descriptorpb.FileDescriptorProto) {
		configure := func(f *descriptorpb.FieldDescriptorProto, rules *validate.FieldRules) {
			f.Options = new(descriptorpb.FieldOptions)
			proto.SetExtension(f.Options, validate.E_Field, rules)
		}
		filter, input := file.MessageType[0].Field, file.MessageType[1].Field
		// Nested validation applies to filters but not to ignored facet values.
		// AIP is independent and still applies to both paths.
		filter[0].Options = new(descriptorpb.FieldOptions)
		proto.SetExtension(filter[0].Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
		configure(filter[1], validate.FieldRules_builder{Required: proto.Bool(true), Repeated: validate.RepeatedRules_builder{MaxItems: proto.Uint64(2), Unique: proto.Bool(true)}.Build()}.Build())
		configure(input[2], validate.FieldRules_builder{Ignore: validate.Ignore_IGNORE_ALWAYS.Enum()}.Build())
		configure(input[4], validate.FieldRules_builder{Required: proto.Bool(true), String: validate.StringRules_builder{Len: proto.Uint64(0)}.Build()}.Build())
		configure(input[5], validate.FieldRules_builder{Ignore: validate.Ignore_IGNORE_IF_ZERO_VALUE.Enum(), String: validate.StringRules_builder{MinLen: proto.Uint64(2)}.Build()}.Build())
	})
	plan, err := m.MCPReadClient()
	if err != nil {
		t.Fatal(err)
	}
	schema, err := json.Marshal(plan.Tools[0].Schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input string
		valid bool
	}{
		{`{}`, false},
		{`{"marker":"x"}`, false},
		{`{"marker":"","query":""}`, true},
		{`{"marker":"","query":"🔬"}`, false},
		{`{"marker":"","query":"🔬图"}`, true},
		{`{"marker":"","filters":[{"min_count":1}]}`, false},
		{`{"marker":"","filters":[{"min_count":1,"tags":["x","x"]}]}`, false},
		{`{"marker":"","filters":[{"min_count":1,"tags":["x","y"]}]}`, true},
		{`{"marker":"","filters":[{"min_count":1,"tags":["x","y","z"]}]}`, false},
		{`{"marker":"","facets":{"a":{"min_count":1}}}`, true},
		{`{"marker":"","facets":{"a":{"min_count":0}}}`, false},
	} {
		var args any
		if err := json.Unmarshal([]byte(tc.input), &args); err != nil {
			t.Fatal(err)
		}
		err := validateAgainstJSONSchema("tool.json", schema, args)
		msg := dynamicpb.NewMessage(plan.Tools[0].Method.Input.Desc)
		if e := protojson.Unmarshal([]byte(tc.input), msg); e != nil {
			t.Fatal(e)
		}
		msg.Set(plan.Tools[0].Scope.Desc, protoreflect.ValueOfString("bound"))
		aip, pv := fieldbehavior.ValidateRequiredFields(msg), protovalidate.Validate(msg)
		if (err == nil) != tc.valid || (aip == nil && pv == nil) != tc.valid {
			t.Errorf("%s: expected %v, MCP=%v, AIP=%v, Protovalidate=%v", tc.input, tc.valid, err, aip, pv)
		}
	}
}
