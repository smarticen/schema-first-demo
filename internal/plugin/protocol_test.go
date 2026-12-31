package plugin_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	sfproto "schema-first-demo/proto"
	"schema-first-demo/templates"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

var (
	pluginDir   string
	pluginNames = []string{"crud", "errors", "go", "policy", "template", "topology", "typescript"}
)

// Test the shipped protoc executables, including process exit status and
// stdout framing. Never put an sf CLI or a wrapper in the plugin directory.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sf-plugins-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	pluginDir = dir
	args := []string{"build", "-o", dir}
	for _, name := range pluginNames {
		args = append(args, "../../cmd/protoc-gen-sf-"+name)
	}
	build := exec.Command("go", args...)
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic(err)
	}
	m.Run()
}

func executable(name string) string {
	file := filepath.Join(pluginDir, "protoc-gen-sf-"+name)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	return file
}

func invoke(t *testing.T, name string, cmd *exec.Cmd) []byte {
	t.Helper()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || (cmd.Stdin != nil && stderr.Len() != 0) {
		t.Fatalf("%s: %v\n%s", name, err, stderr.Bytes())
	}
	return out
}

func TestMalformedInputFailsBeforeGenerating(t *testing.T) {
	// Neither malformed bytes nor a CLI-style flag supply a request to answer.
	for _, name := range pluginNames {
		for _, args := range [][]string{nil, {"--help"}} {
			cmd := exec.Command(executable(name), args...)
			if len(args) == 0 {
				cmd.Stdin = bytes.NewReader([]byte{0xff})
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if out, err := cmd.Output(); err == nil || len(out) != 0 || stderr.Len() == 0 {
				t.Fatalf("%s %v: expected diagnostic on stderr and empty stdout, got %v, %q, %q", name, args, err, out, stderr.Bytes())
			}
		}
	}
}

func TestGoPluginsRequireImportMapping(t *testing.T) {
	data, err := proto.Marshal(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"catalog.proto"},
		ProtoFile: []*descriptorpb.FileDescriptorProto{{
			Name: proto.String("catalog.proto"), Package: proto.String("catalog"), Syntax: proto.String("proto3"),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"errors", "policy"} {
		cmd := exec.Command(executable(name))
		cmd.Stdin = bytes.NewReader(data)
		var res pluginpb.CodeGeneratorResponse
		if err := proto.Unmarshal(invoke(t, name, cmd), &res); err != nil {
			t.Fatal(err)
		}
		if len(res.File) != 0 || !strings.Contains(res.GetError(), "go_package") {
			t.Errorf("%s: expected a missing Go import diagnostic, got %v", name, &res)
		}
	}
}

func TestGenerationErrorsUseResponseNotProcessFailure(t *testing.T) {
	for _, tc := range []struct{ plugin, option, want string }{
		{"crud", "", "expected proto3 resource messages"},
		{"errors", "", "DefaultErrorBusy"},
		{"go", "", "go_module"},
		{"policy", "", "scope_field"},
		{"template", "", "dir="},
		{"topology", "default_language=typo", "default_language"},
		{"typescript", "server=typo", "server"},
	} {
		t.Run(tc.plugin, func(t *testing.T) {
			opts := new(descriptorpb.EnumValueOptions)
			proto.SetExtension(opts, v2.E_ErrorContract, &v2.ErrorContractOptions{StatusCode: 503, Message: "busy"})
			policy := new(descriptorpb.MethodOptions)
			proto.SetExtension(policy, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{ScopeField: "missing"}}})
			file := &descriptorpb.FileDescriptorProto{
				Name: proto.String("app.proto"), Package: proto.String("app.v1"), Syntax: proto.String("proto3"),
				Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.org/app")},
				MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("DefaultErrorBusy")}},
				EnumType: []*descriptorpb.EnumDescriptorProto{{Name: proto.String("Reason"),
					Value: []*descriptorpb.EnumValueDescriptorProto{
						{Name: proto.String("UNSPECIFIED"), Number: proto.Int32(0)},
						{Name: proto.String("BUSY"), Number: proto.Int32(1), Options: opts},
					}}},
				Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("App"),
					Method: []*descriptorpb.MethodDescriptorProto{{Name: proto.String("Read"),
						InputType: proto.String(".app.v1.DefaultErrorBusy"), OutputType: proto.String(".app.v1.DefaultErrorBusy"), Options: policy}}}},
			}
			req := &pluginpb.CodeGeneratorRequest{FileToGenerate: []string{file.GetName()},
				ProtoFile: []*descriptorpb.FileDescriptorProto{file}, Parameter: proto.String(tc.option)}
			raw, err := proto.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(executable(tc.plugin))
			cmd.Stdin = bytes.NewReader(raw)
			var response pluginpb.CodeGeneratorResponse
			if err := proto.Unmarshal(invoke(t, tc.plugin, cmd), &response); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(response.GetError(), tc.want) || len(response.File) != 0 {
				t.Fatalf("expected a single response error containing %q, got %v", tc.want, &response)
			}
		})
	}
}

func put(t *testing.T, dir, path, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestProtocSubsetWithImports(t *testing.T) {
	protoc, err := exec.LookPath("protoc")
	if err != nil {
		t.Skip("protoc not installed")
	}
	dir := t.TempDir()
	include, err := filepath.Abs("../../proto")
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "dep.proto", `syntax = "proto3";
package support.v1;
import "sf/arch/v2/arch.proto";
message Row { string secret = 1 [(sf.arch.v2.field_contract).pii = true]; }
message DefaultErrorBusy {}
message ExportServicePrincipal {}
service Reader { rpc Get(Row) returns (Row); }
service Unrelated {}
enum ImportedFailure { NONE = 0; OTHER = 1 [(sf.arch.v2.error_contract) = {status_code: 409 message: "imported"}]; }`)
	put(t, dir, "app.proto", `syntax = "proto3";
package app.v1;
import "dep.proto";
import "sf/arch/v2/arch.proto";
option (sf.arch.v2.file_arch) = {
  manifest: { topology: { channels: [{
    id: "lookup"
    src: { cell: "app.v1.ExportService" port: "read" }
    dst: { cell: "support.v1.Reader" port: "Get" }
    interaction: INTERACTION_KIND_SYNC_RPC
    transport: WIRE_TRANSPORT_GRPC
  }] } }
};
message Reply { optional string note = 1; }
enum Failure { NONE = 0; BUSY = 1 [(sf.arch.v2.error_contract) = {status_code: 503 message: "local"}]; }
service ExportService {
  option (sf.arch.v2.cell) = { depends_on: ["support.v1.Reader", "kv:counter"] };
  rpc Constructor(support.v1.Row) returns (Reply) { option (sf.arch.v2.port).policy.audit_log = true; }
}`)
	put(t, dir, "index.txt.tmpl", `{{range .Services}}{{.FullName}} {{.PkgImportPath}}{{end}}`)
	const goOptions = "paths=source_relative,Mapp.proto=example.org/app,Mdep.proto=example.org/support"
	for _, tc := range []struct{ name, option, file, want string }{
		{"errors", goOptions, "app_error_helpers.pb.go", "func DefaultErrorBusy()"},
		{"go", "go_module=example.org/app," + goOptions, "internal/service/export.go", "func (s *ExportService) Constructor("},
		{"policy", goOptions, "app_policy.pb.go", `"secret": "[REDACTED]"`},
		{"template", "dir=.,Mapp.proto=example.org/explicit", "index.txt", "app.v1.ExportService example.org/explicit"},
		{"topology", "", "topology.json", `"id": "support.v1.Reader"`},
		{"typescript", "server=true", "__sf_node/handlers/app.v1.ExportService.ts", "async constructor$("},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest := t.TempDir()
			args := []string{"-I.", "-I" + include, "--plugin=protoc-gen-probe=" + executable(tc.name), "--probe_out=" + dest}
			if tc.option != "" {
				args = append(args, "--probe_opt="+tc.option)
			}
			cmd := exec.Command(protoc, append(args, "app.proto")...)
			cmd.Dir = dir
			invoke(t, tc.name, cmd)
			data, err := os.ReadFile(filepath.Join(dest, tc.file))
			if err != nil || !strings.Contains(string(data), tc.want) || strings.Contains(string(data), "Unrelated") {
				t.Fatalf("expected %s with %q: %v\n%s", tc.file, tc.want, err, data)
			}
			for _, unwanted := range []string{"dep_policy.pb.go", "dep_error_helpers.pb.go", "__sf_node/handlers/support.v1.Reader.ts"} {
				if _, err := os.Stat(filepath.Join(dest, unwanted)); !os.IsNotExist(err) {
					t.Errorf("unexpected imported output %s", unwanted)
				}
			}
		})
	}
	// Mapping the same descriptors to a single Go package creates name
	// conflicts even though neither supporting message is a generation target.
	for _, tc := range []struct{ plugin, symbol string }{
		{"errors", "DefaultErrorBusy"}, {"policy", "ExportServicePrincipal"},
	} {
		t.Run(tc.plugin+"-shared-package", func(t *testing.T) {
			cmd := exec.Command(protoc, "-I.", "-I"+include, "--plugin=protoc-gen-probe="+executable(tc.plugin),
				"--probe_out="+t.TempDir(), "--probe_opt=Mapp.proto=example.org/shared,Mdep.proto=example.org/shared", "app.proto")
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err == nil || !bytes.Contains(out, []byte("support.v1."+tc.symbol)) || bytes.Contains(out, []byte("Plugin failed with status")) {
				t.Fatalf("expected a response error naming the imported declaration, got %v, %s", err, out)
			}
		})
	}
}

func TestBufLocalPlugin(t *testing.T) {
	buf, err := exec.LookPath("buf")
	if err != nil {
		t.Skip("buf not installed")
	}
	dir := t.TempDir()
	for _, name := range []string{"model", "api", "tpl"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.CopyFS(filepath.Join(dir, "deps"), sfproto.FS); err != nil {
		t.Fatal(err)
	}
	lock, err := templates.FS.ReadFile("kratos-layout/buf.lock")
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "buf.lock", string(lock))
	put(t, dir, "buf.yaml", `version: v2
modules:
  - path: model
  - path: api
    name: buf.build/sample/catalog
  - path: deps
deps:
  - buf.build/googleapis/googleapis
  - buf.build/bufbuild/protovalidate
`)
	put(t, dir, "model/domain.proto", `syntax = "proto3";
package app.v1;
import "google/api/resource.proto";
message Book {
  option (google.api.resource) = { type: "app.example.com/Book" };
  string title = 1;
}
`)
	put(t, dir, "tpl/index.txt.tmpl", `{{range .Services}}{{.FullName}} {{.PkgImportPath}}{{end}}
`)
	put(t, dir, "buf.gen.model.yaml", `version: v2
inputs:
  - directory: model
plugins:
  - local: protoc-gen-sf-crud
    out: api
    strategy: all
`)
	put(t, dir, "buf.gen.yaml", `version: v2
inputs:
  - directory: api
managed:
  enabled: true
  override:
    - file_option: go_package_prefix
      value: example.org/app/api
      module: buf.build/sample/catalog
plugins:
  - local: protoc-gen-sf-go
    out: gen
    strategy: all
    opt: [go_module=example.org/app,connect=true]
  - local: protoc-gen-sf-errors
    out: gen/api
    opt: paths=source_relative
  - local: protoc-gen-sf-policy
    out: gen/api
    opt: paths=source_relative
  - local: protoc-gen-sf-topology
    out: gen
    strategy: all
    opt: reference=true
  - local: protoc-gen-sf-template
    out: gen
    strategy: all
    opt: dir=tpl
  - local: protoc-gen-sf-typescript
    out: gen/web
    strategy: all
    opt: server=true
`)
	// Only the seven standalone plugin binaries are discoverable. No sf CLI,
	// shell, or other code generator can participate in these two Buf runs.
	for _, plan := range []string{"buf.gen.model.yaml", "buf.gen.yaml"} {
		cmd := exec.CommandContext(t.Context(), buf, "generate", "--template", plan)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+pluginDir)
		invoke(t, plan, cmd)
	}
	for name, want := range map[string]string{
		"api/book/v1/book.proto":                            "rpc ListBooks",
		"gen/api/book/v1/error_reason_error_helpers.pb.go":  "func DefaultErrorBookNotFound()",
		"gen/api/book/v1/book_policy.pb.go":                 "book:write",
		"gen/internal/server/connect_gen.go":                "/book.v1.BookService/CreateBook",
		"gen/index.txt":                                     "book.v1.BookService example.org/app/api/book/v1",
		"gen/reference.json":                                "book.v1.BookService",
		"gen/web/sdk.ts":                                    "book.v1.BookService",
		"gen/web/resource.ts":                               "BookSchema",
		"gen/web/__sf_node/handlers/book.v1.BookService.ts": "openResource",
	} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Contains(raw, []byte(want)) {
			t.Errorf("%s: expected %q, got %v", name, want, err)
		}
	}
}

func TestProtocKratosConstructorNames(t *testing.T) {
	protoc, err := exec.LookPath("protoc")
	if err != nil {
		t.Skip("protoc not installed")
	}
	if _, err := exec.LookPath("protoc-gen-go-errors"); err != nil {
		t.Skip("protoc-gen-go-errors not installed")
	}
	include, err := filepath.Abs("../../proto")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	put(t, dir, "fault.proto", `syntax = "proto3";
package app.v1;
import "errors/errors.proto";
import "sf/arch/v2/arch.proto";
option go_package = "example.org/app";
enum Fault {
  NONE = 0;
  InvalidURL = 1 [(errors.code) = 400, (sf.arch.v2.error_contract).message = "invalid"];
  INVALID_HTTP_STATUS = 2 [(errors.code) = 422, (sf.arch.v2.error_contract).message = "invalid"];
  USER_2FA_MessageID = 3 [(errors.code) = 403, (sf.arch.v2.error_contract).message = "invalid"];
}`)
	cmd := exec.Command(protoc, "-I.", "-I"+include, "--plugin=protoc-gen-probe="+executable("errors"),
		"--go-errors_out=paths=source_relative:.", "--probe_out=paths=source_relative:.", "fault.proto")
	cmd.Dir = dir
	invoke(t, "errors", cmd)
	read := func(path string) string {
		content, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	official, helpers := read("fault_errors.pb.go"), read("fault_error_helpers.pb.go")
	for _, name := range []string{"ErrorInvalidURL", "ErrorInvalidHttpStatus", "ErrorUser2FaMessageID"} {
		if !strings.Contains(official, "func "+name+"(") || !strings.Contains(helpers, "return "+name+"(") {
			t.Errorf("missing Kratos constructor or mismatched helper %s", name)
		}
	}
}
