package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/cli"
)

const echoConfig = "name: echo\ngo_module: example.com/echo\n"
const echoProto = `syntax = "proto3";
package echo.v1;

import "google/api/annotations.proto";
import "sf/arch/v2/arch.proto";

option go_package = "example.com/echo/api/echo/v1;echov1";

service EchoService {
  option (sf.arch.v2.cell) = {
    cell_id: "echo"
    depends_on: ["echo.v1.InboxService"]
  };
  rpc Echo(EchoRequest) returns (EchoResponse) {
    option (google.api.http) = {post: "/v1/echo" body: "*"};
    option (sf.arch.v2.port) = { policy: { auth: { public: true } } };
  }
}

message EchoRequest { string text = 1; }
message EchoResponse { string text = 1; }

service InboxService {
  option (sf.arch.v2.cell) = {
    cell_id: "inbox"
    internal: true
    concurrency: { model: CONCURRENCY_MODEL_SINGLE_WRITER }
  };
}
`

func writeEchoFile(t *testing.T, root, rel, value string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaWithoutSQL(t *testing.T) {
	sf := buildTestSF(t)
	project, output := t.TempDir(), t.TempDir()
	cfg := echoConfig + "codegen:\n  business_dir: application\n"
	writeEchoFile(t, project, "sf.yaml", cfg)
	writeEchoFile(t, project, "proto/api/echo/v1/echo.proto", echoProto)
	// Imported modules can include unrelated, non-Go contracts. They must
	// not be inputs to app plugins (or overwrite the OpenAPI document).
	writeEchoFile(t, project, "proto/third_party/remote/v1/remote.proto", `syntax = "proto3";
package remote.v1;
message Extra {}
service UnusedService { rpc Get(Extra) returns (Extra); }
`)
	writeEchoFile(t, project, "schema/bindings/app.yaml", "application: Application\n")
	writeEchoFile(t, project, "application/go.mod", "module example.com/echo/app\n\ngo 1.26.11\n\nrequire example.com/echo v0.0.0\n")
	writeEchoFile(t, project, "application/cmd/server/main.go", `package main
import (
 "example.com/echo/app/internal/biz"
 "example.com/echo/cmd/server"
)
func main(){bootstrap.Run(biz.Build,nil)}
`)
	writeEchoFile(t, project, "application/internal/biz/application.go", echoApplication)
	writeEchoFile(t, project, "application/integration/echo_test.go", echoHTTPTest)

	log, err := runBin(project, sf, "verify", "--out", output)
	if err != nil || !strings.Contains(log, "PASS: TestEchoThroughActor") {
		t.Fatalf("verify: %v\n%s", err, log)
	}
	api, err := os.ReadFile(filepath.Join(output, "openapi.yaml"))
	if err != nil || !strings.Contains(string(api), "/v1/echo") || strings.Contains(string(api), "UnusedService") {
		t.Fatalf("incomplete or out-of-scope OpenAPI: %v\n%s", err, api)
	}
	for _, path := range []string{"api/sf/arch/v2/arch.pb.go", "internal/conf/conf.pb.go"} {
		if _, err := os.Stat(filepath.Join(output, path)); err != nil {
			t.Error(err)
		}
	}
	if strings.Contains(log, "sqlc generate") || strings.Contains(log, "Replay migrations") {
		t.Fatal("database tool invoked without SQL")
	}
	if _, err := os.Stat(filepath.Join(output, "internal/data")); !os.IsNotExist(err) {
		t.Fatalf("unexpected storage layer: %v", err)
	}
	for _, path := range []string{"go.mod", "cmd/server/wire_gen.go", "configs/config.yaml"} {
		body, err := os.ReadFile(filepath.Join(output, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"modernc.org/sqlite", "/internal/data", "DATABASE_SOURCE", "sqlc", "atlas", "schema-first-demo", "replace "} {
			if strings.Contains(string(body), forbidden) {
				t.Errorf("%s contains %s", path, forbidden)
			}
		}
	}
	for _, rel := range []string{"sf.yaml", "proto", "schema", "integration", "application", "internal/biz/application.go"} {
		if _, err := os.Lstat(filepath.Join(output, rel)); !os.IsNotExist(err) {
			t.Errorf("unexpected application input in output: %s", rel)
		}
	}
	raw, err := os.ReadFile(filepath.Join(project, "sf.yaml"))
	if err != nil || string(raw) != cfg {
		t.Fatal("source config changed")
	}
}

func TestSchemaWithoutSQLRejectsDatabaseContracts(t *testing.T) {
	const crud = `
service EntryService {
  rpc CreateEntry(WriteEntry) returns (Entry);
  rpc GetEntry(EchoRequest) returns (Entry);
  rpc ListEntries(EchoRequest) returns (Entries);
  rpc UpdateEntry(WriteEntry) returns (Entry);
  rpc DeleteEntry(EchoRequest) returns (EchoResponse);
}
message Entry { string id = 1; }
message WriteEntry { Entry entry = 1; }
message Entries { repeated Entry entries = 1; }`
	for _, tc := range []struct{ name, proto, binding, expected string }{
		{"table", strings.Replace(echoProto, `"echo.v1.InboxService"`, `"db:log"`, 1), "", "db:log"},
		{"state", strings.Replace(echoProto, `cell_id: "echo"`, `cell_id: "echo" state: {durability: {storage_ref: "db:items"}}`, 1), "", "db:items"},
		{"transaction", strings.Replace(echoProto, "policy: {", `policy: { transaction: "tx"`, 1), "", "transaction"},
		{"crud", echoProto + crud, "", "CRUD"},
		{"sqlc", echoProto, "application: Application\nsqlc: true\n", "sqlc bindings require an application source with a database"},
		{"scopes", echoProto, "application: Application\nscopes: {Echo: Tenant}\n", "bindings.scopes requires sqlc: true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			writeEchoFile(t, project, "sf.yaml", echoConfig+"db: none\n")
			writeEchoFile(t, project, "proto/api/echo/v1/echo.proto", tc.proto)
			if tc.binding != "" {
				writeEchoFile(t, project, "schema/bindings/app.yaml", tc.binding)
			}
			err := cli.Lint(project, false)
			// Bindings are checked while staging SQL, before linting service contracts.
			if err == nil || !strings.Contains(err.Error(), tc.expected) || (tc.binding == "" && !strings.Contains(err.Error(), "db: none")) {
				t.Fatalf("expected db: none to reject %s: %v", tc.name, err)
			}
		})
	}
}

func TestStorageInferenceKeepsExistingSQL(t *testing.T) {
	project := t.TempDir()
	writeEchoFile(t, project, "proto/api/echo/v1/echo.proto", echoProto)
	// Imported modules can include unrelated, non-Go contracts. They must
	// not be inputs to app plugins (or overwrite the OpenAPI document).
	writeEchoFile(t, project, "proto/third_party/remote/v1/remote.proto", `syntax = "proto3";
package remote.v1;
message Extra {}
service UnusedService { rpc Get(Extra) returns (Extra); }
`)
	writeEchoFile(t, project, "sf.yaml", echoConfig+"db: sqlite\n")
	if err := cli.Lint(project, false); err == nil || !strings.Contains(err.Error(), "requires migrations") {
		t.Fatalf("missing explicit SQL migrations accepted: %v", err)
	}
	oldOutput := t.TempDir()
	writeEchoFile(t, oldOutput, "internal/data/sql/migrations/001.sql", "CREATE TABLE items(id INTEGER);")
	writeEchoFile(t, project, "sf.yaml", echoConfig)
	if err := cli.GenerateTo(project, oldOutput); err == nil || !strings.Contains(err.Error(), "cannot reuse SQL output") {
		t.Fatalf("old SQL output reused: %v", err)
	}
	writeEchoFile(t, project, "schema/sql/migrations/001.sql", "CREATE TABLE items(id INTEGER);")
	cfg, err := cli.LoadConfig(project)
	if err != nil || cfg.DB != "sqlite" {
		t.Fatalf("SQL defaults changed: %+v, %v", cfg, err)
	}
	if err := cli.Lint(project, false); err == nil || !strings.Contains(err.Error(), "missing atlas.sum") {
		t.Fatalf("migration validation bypassed: %v", err)
	}
	writeEchoFile(t, project, "sf.yaml", echoConfig+"db: none\n")
	if _, err := cli.LoadConfig(project); err == nil || !strings.Contains(err.Error(), "db: none") {
		t.Fatalf("expected SQL directory conflict: %v", err)
	}
}

const echoApplication = `package biz

import (
	"context"

	gen "example.com/echo/internal/biz"
	contract "example.com/echo/internal/biz/contracts/echo"
)

type message struct {
	text  string
	reply chan string
}
type Application struct {
	inbox *gen.ActorRuntime[struct{}, message]
}

func Build(gen.Dependencies) gen.Application { return &Application{} }
func (app *Application) RegisterArchitecture(rt *gen.ArchRuntime) {
	supervisor, actor := gen.NewInboxSupervisor(app, 8)
	rt.Supervise(supervisor, actor)
	app.inbox = actor
}
func (app *Application) Init() struct{} { return struct{}{} }
func (app *Application) Handle(_ context.Context, state struct{}, m message) struct{} {
	m.reply <- m.text
	return state
}
func (app *Application) Echo(ctx context.Context, req *contract.EchoRequest) (*contract.EchoResponse, error) {
	m := message{req.Text, make(chan string, 1)}
	if err := app.inbox.Send(ctx, m); err != nil {
		return nil, err
	}
	select {
	case text := <-m.reply:
		return &contract.EchoResponse{Text: text}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
`
const echoHTTPTest = `package integration

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/echo/internal/biz"
	logic "example.com/echo/app/internal/biz"
	"example.com/echo/internal/conf"
	"example.com/echo/internal/server"
	"example.com/echo/internal/service"
)

func TestEchoThroughActor(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	app := logic.Build(biz.Dependencies{})
	opts := server.NewServerOptions(slog.Default(), app)
	uc := biz.NewEchoUsecase(biz.NewInboxUsecase())
	svc := service.NewEchoService(uc, app)
	reg := server.NewRegistrar(opts, svc, biz.NewArchRuntime(app))
	validator, err := server.NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	srv := server.NewHTTPServer(&conf.Server{Http: &conf.Server_HTTP{}}, reg, app, validator)
	lifecycle := opts.ExtraServers[0]
	done := make(chan error, 1)
	go func() { done <- lifecycle.Start(ctx) }()
	req := httptest.NewRequestWithContext(ctx, "POST", "/v1/echo", strings.NewReader("{\"text\":\"ping\"}"))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "ping") {
		t.Errorf("HTTP %d: %s", res.Code, res.Body.String())
	}
	if err := lifecycle.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
`

// Reusing --out after a source move must not leave a second copy of the
// message declarations or a transport that is no longer in the schema.
func TestGoBindingsFollowCurrentContracts(t *testing.T) {
	sf := buildTestSF(t)
	source, output := t.TempDir(), t.TempDir()
	writeEchoFile(t, source, "sf.yaml", echoConfig)
	const api = "proto/api/echo/v1/"
	writeEchoFile(t, source, api+"echo.proto", echoProto)
	generate := func() {
		t.Helper()
		if log, err := runBin(source, sf, "generate", "--out", output); err != nil {
			t.Fatalf("generate: %v\n%s", err, log)
		}
	}
	generate()
	check := func(name string, shouldExist bool) {
		t.Helper()
		_, err := os.Stat(filepath.Join(output, "api/echo/v1", name))
		if (shouldExist && err != nil) || (!shouldExist && !os.IsNotExist(err)) {
			t.Fatalf("unexpected binding %s (want present=%v): %v", name, shouldExist, err)
		}
	}
	for _, suffix := range []string{".pb.go", "_grpc.pb.go", "_http.pb.go", "_policy.pb.go"} {
		check("echo"+suffix, true)
	}
	if err := os.Remove(filepath.Join(source, api+"echo.proto")); err != nil {
		t.Fatal(err)
	}
	grpcOnly := strings.NewReplacer(
		`import "google/api/annotations.proto";`, "",
		`option (google.api.http) = {post: "/v1/echo" body: "*"};`, "",
		`option (sf.arch.v2.port) = { policy: { auth: { public: true } } };`, "",
	).Replace(echoProto)
	writeEchoFile(t, source, api+"moved.proto", grpcOnly)
	writeEchoFile(t, output, "api/echo/v1/manual.go", "package echov1\n")
	generate()
	for _, suffix := range []string{".pb.go", "_grpc.pb.go", "_http.pb.go", "_policy.pb.go"} {
		check("echo"+suffix, false)
	}
	check("manual.go", true)
	check("moved.pb.go", true)
	check("moved_grpc.pb.go", true)
	check("moved_http.pb.go", false)
	check("moved_policy.pb.go", false)
	if log, err := runBin(output, "go", "build", "./..."); err != nil {
		t.Fatalf("old declarations survived: %v\n%s", err, log)
	}
	writeEchoFile(t, source, api+"moved.proto", `syntax = "proto3"; package echo.v1; message EchoRequest {}`)
	if log, err := runBin(source, sf, "generate", "--out", output); err == nil || !strings.Contains(log, "no Go services") {
		t.Fatalf("stale routes accepted after deleting every service: %v\n%s", err, log)
	}
}
