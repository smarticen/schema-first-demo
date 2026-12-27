package plugin_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sfv1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/plugin/sfcrud"
	"schema-first-demo/internal/plugin/sferrors"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sfpolicy"
	"schema-first-demo/internal/plugin/sftemplate"
	"schema-first-demo/internal/plugin/sftopology"
	"schema-first-demo/internal/plugin/sftypescript"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Expose the real entry points as a temporary protoc plugin without building
// the CLI or writing shell wrappers. stdout must contain only the response.
func TestMain(m *testing.M) {
	run := map[string]func() error{
		"crud": sfcrud.Run, "errors": sferrors.Run, "go": sfgo.Run, "policy": sfpolicy.Run, "template": sftemplate.Run,
		"topology": sftopology.Run, "typescript": sftypescript.Run,
	}[os.Getenv("SF_TEST_PROTOC_PLUGIN")]
	if run == nil {
		os.Exit(m.Run())
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func invoke(t *testing.T, name string, cmd *exec.Cmd) []byte {
	t.Helper()
	cmd.Env = append(os.Environ(), "SF_TEST_PROTOC_PLUGIN="+name)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || (cmd.Stdin != nil && stderr.Len() != 0) {
		t.Fatalf("%s: %v\n%s", name, err, stderr.Bytes())
	}
	return out
}

func TestMalformedInputFailsBeforeGenerating(t *testing.T) {
	// Wire errors have no request to answer. Test both the Go and the
	// language-neutral protogen entry points.
	for _, name := range []string{"crud", "go", "policy", "typescript"} {
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "SF_TEST_PROTOC_PLUGIN="+name)
		cmd.Stdin = bytes.NewReader([]byte{0xff})
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if out, err := cmd.Output(); err == nil || len(out) != 0 || stderr.Len() == 0 {
			t.Fatalf("%s: expected diagnostic on stderr and empty stdout, got %v, %q, %q", name, err, out, stderr.Bytes())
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
			proto.SetExtension(opts, sfv1.E_Error, &sfv1.ErrorOptions{Message: "busy"})
			policy := new(descriptorpb.MethodOptions)
			proto.SetExtension(policy, sfv1.E_Method, &sfv1.MethodOptions{Auth: &sfv1.AuthPolicy{ScopeField: "missing"}})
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
			cmd := exec.Command(os.Args[0])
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
import "sf/v1/options.proto";
message Row { string secret = 1 [(sf.v1.field).pii = true]; }
message DefaultErrorBusy {}
message ExportServicePrincipal {}
service Reader { rpc Get(Row) returns (Row); }
service Unrelated {}
enum ImportedFailure { NONE = 0; OTHER = 1 [(sf.v1.error).message = "imported"]; }`)
	put(t, dir, "app.proto", `syntax = "proto3";
package app.v1;
import "dep.proto";
import "sf/v1/options.proto";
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
enum Failure { NONE = 0; BUSY = 1 [(sf.v1.error).message = "local"]; }
service ExportService {
  option (sf.v1.service) = { depends_on: ["support.v1.Reader", "kv:counter"] };
  rpc Constructor(support.v1.Row) returns (Reply) { option (sf.v1.method).audit_log = true; }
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
			args := []string{"-I.", "-I" + include, "--plugin=protoc-gen-probe=" + os.Args[0], "--probe_out=" + dest}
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
			cmd := exec.Command(protoc, "-I.", "-I"+include, "--plugin=protoc-gen-probe="+os.Args[0],
				"--probe_out="+t.TempDir(), "--probe_opt=Mapp.proto=example.org/shared,Mdep.proto=example.org/shared", "app.proto")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "SF_TEST_PROTOC_PLUGIN="+tc.plugin)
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
	put(t, dir, "buf.yaml", "version: v2\n")
	put(t, dir, "buf.gen.yaml", fmt.Sprintf("version: v2\nplugins:\n  - local: %q\n    out: gen\n    strategy: all\n", os.Args[0]))
	put(t, dir, "app.proto", `syntax = "proto3"; package app.v1; service Echo {}`)
	cmd := exec.Command(buf, "generate")
	cmd.Dir = dir
	invoke(t, "typescript", cmd)
	data, err := os.ReadFile(filepath.Join(dir, "gen/sdk.ts"))
	if err != nil || !bytes.Contains(data, []byte("app.v1.Echo")) {
		t.Fatalf("missing service in generated SDK: %v\n%s", err, data)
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
	cmd := exec.Command(protoc, "-I.", "-I"+include, "--plugin=protoc-gen-probe="+os.Args[0],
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
