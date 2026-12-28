package sfapp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sftypescript"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestManagedMethodFiles(t *testing.T) {
	const source = "feed/v1/feed.proto"
	const proto = `syntax = "proto3";
package feed.v1;
option go_package = "example.org/demo/api/feed/v1;v1";
message Query {}
message Result {}
service FeedService {
 rpc GetFeed(Query) returns (Result);
`
	const extra = `
 rpc Watch(Query) returns (stream Result);
 rpc Upload(stream Query) returns (Result);
 rpc Chat(stream Query) returns (stream Result);
`
	render := func(cfg Config, ops string) map[string][]byte {
		t.Helper()
		fds, err := compileProtos(map[string]string{source: proto + ops + "}"}, []string{source})
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		opts := codegen.Options{GoModule: "example.org/demo", DB: "none"}
		goPlan, err := sfgo.Prepare(opts, fds)
		if err != nil {
			t.Fatal(err)
		}
		if err := goPlan.EmitWithStubs(cfg.splitHandlers(""), func(name string, body []byte) error {
			files[name] = body
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		gen, err := opts.NewPlugin(fds)
		if err != nil {
			t.Fatal(err)
		}
		webPlan, err := sftypescript.Prepare(gen, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, "none")
		if err != nil {
			t.Fatal(err)
		}
		if err := webPlan.RenderWithStubs("", cfg.splitHandlers("web/server/handlers")); err != nil {
			t.Fatal(err)
		}
		for _, file := range gen.Response().File {
			if rel, ok := strings.CutPrefix(file.GetName(), "__sf_node/handlers/"); ok {
				files["web/server/handlers/"+rel] = []byte(file.GetContent())
			}
		}
		return files
	}
	cfg := Config{Project: "out"}
	if err := cfg.defaults(); err != nil {
		t.Fatal(err)
	}
	original := render(Config{}, extra)
	both := render(cfg, extra)
	for _, name := range []string{"internal/service/feed.go", "web/server/handlers/feed.v1.FeedService.ts"} {
		if len(original[name]) == 0 || !bytes.Equal(cfg.legacyFiles[name], original[name]) || bytes.Equal(both[name], original[name]) {
			t.Fatalf("unexpected inline adoption state for %s", name)
		}
	}
	first := render(cfg, "")
	for _, method := range []string{"GetFeed", "Watch", "Upload", "Chat"} {
		webName := strings.ToLower(method[:1]) + method[1:]
		for _, name := range []string{"internal/service/feed." + method + ".rpc.go", "web/server/handlers/feed.v1.FeedService/rpc_" + webName + ".ts"} {
			if len(both[name]) == 0 || len(original[name]) != 0 {
				t.Fatalf("unexpected split RPC file %s", name)
			}
			if method == "GetFeed" && !bytes.Equal(first[name], both[name]) {
				t.Fatalf("existing method changed when siblings changed: %s", name)
			}
			if method != "GetFeed" && len(first[name]) != 0 {
				t.Fatalf("removed method still generated: %s", name)
			}
		}
	}
}

func TestManagedCRUDWithAdditionalRPC(t *testing.T) {
	gen := mixedRequest(t, "resources.proto", "sync/v1/sync.proto")
	api, err := prepareAPI(gen, Config{GoModule: "example.com/instruments", Models: []string{"resources.proto"}})
	if err != nil {
		t.Fatal(err)
	}
	// Add an ordinary RPC to the full descriptor of an explicit CRUD service.
	for _, f := range api.set.File {
		if f.GetName() != "meter/v1/meter.proto" {
			continue
		}
		svc := f.GetService()[0]
		for _, m := range svc.Method {
			if m.GetName() == "GetMeter" {
				svc.Method = append(svc.Method, &descriptorpb.MethodDescriptorProto{
					Name: proto.String("WatchMeter"), ServerStreaming: proto.Bool(true),
					InputType: m.InputType, OutputType: m.OutputType,
				})
			}
		}
	}
	request, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{ProtoFile: api.set.File, FileToGenerate: api.inputs})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := sftypescript.Prepare(request, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{legacyFiles: make(map[string][]byte)}
	if err := plan.RenderWithStubs("", cfg.splitHandlers("")); err != nil {
		t.Fatal(err)
	}
	const service = "meter.v1.MeterService"
	if !bytes.Contains(cfg.legacyFiles[service+".ts"], []byte("watchMeter(_request")) {
		t.Fatal("missing ordinary RPC in the inline handler")
	}
	files := map[string]string{}
	for _, f := range request.Response().File {
		if name, ok := strings.CutPrefix(f.GetName(), "__sf_node/handlers/"+service); ok {
			files[name] = f.GetContent()
		}
	}
	if len(files) != 2 || !strings.Contains(files[".ts"], "records.create(") || !strings.Contains(files[".ts"], "watchMeter: handler0(options)") || !strings.Contains(files["/rpc_watchMeter.ts"], "/WatchMeter") {
		t.Fatalf("expected stock CRUD operations and one extra handler, got %v", files)
	}
}

func TestManagedServiceOverridesOwnTheirMethods(t *testing.T) {
	cfg := Config{Project: "out", TemplateDir: t.TempDir()}
	if err := cfg.defaults(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.TemplateDir, "node_handler.ts.tmpl"), []byte("custom"), 0644); err != nil {
		t.Fatal(err)
	}
	if cfg.splitHandlers("web/server/handlers", "node_handler.ts.tmpl") != nil || cfg.splitHandlers("", "service_noncrud.go.tmpl") == nil {
		t.Fatal("a custom Node template should own only its own method layout")
	}
}
