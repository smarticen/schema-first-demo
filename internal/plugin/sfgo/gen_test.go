package sfgo

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sfv1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/codegen"
	sfproto "schema-first-demo/proto"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestMain(m *testing.M) {
	if os.Getenv("SF_TEST_GO_LAYERS") == "1" {
		if err := Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func put(t *testing.T, dir, path, content string) {
	t.Helper()
	name := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	dir := os.DirFS(root)
	files := map[string]string{}
	if err := fs.WalkDir(dir, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(dir, name)
		files[name] = string(raw)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

func run(t *testing.T, dir string, req *pluginpb.CodeGeneratorRequest) *pluginpb.CodeGeneratorResponse {
	t.Helper()
	raw, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "SF_TEST_GO_LAYERS=1")
	cmd.Stdin = bytes.NewReader(raw)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil || stderr.Len() != 0 {
		t.Fatalf("plugin: %v, %s", err, stderr.Bytes())
	}
	rsp := new(pluginpb.CodeGeneratorResponse)
	if err := proto.Unmarshal(output, rsp); err != nil {
		t.Fatalf("invalid stdout: %v", err)
	}
	return rsp
}

func echoRequest() *pluginpb.CodeGeneratorRequest {
	shared := &descriptorpb.FileDescriptorProto{
		Name: proto.String("shared.proto"), Package: proto.String("shared.v1"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Input")}},
		Service:     []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("ImportedService")}},
	}
	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String("echo.proto"), Package: proto.String("echo.v1"), Syntax: proto.String("proto3"),
		Dependency:  []string{shared.GetName()},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Output")}},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("EchoService"), Method: []*descriptorpb.MethodDescriptorProto{{
			Name: proto.String("Read"), InputType: proto.String(".shared.v1.Input"), OutputType: proto.String(".echo.v1.Output"),
		}}}},
	}
	return &pluginpb.CodeGeneratorRequest{
		ProtoFile: []*descriptorpb.FileDescriptorProto{shared, app}, FileToGenerate: []string{"echo.proto"},
		Parameter: proto.String("go_module=example.org/app,Mshared.proto=example.org/shared/v1,connect=true,dir=overrides"),
	}
}

func TestRequestAndProjectOutputs(t *testing.T) {
	dir := t.TempDir()
	// The plugin must not consult ambient bindings, user code or web assets.
	put(t, dir, "schema/bindings/app.yaml", "invalid: [")
	put(t, dir, "internal/biz/echo.go", "package biz\n// user file\n")
	put(t, dir, "internal/server/index.html", "<body/>")
	put(t, dir, "overrides/biz_noncrud.go.tmpl", "package biz\n// Custom {{.Service.GoName}}\n")
	before := tree(t, dir)
	req := echoRequest()
	rsp := run(t, dir, req)
	if rsp.GetError() != "" || rsp.GetSupportedFeatures()&uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL) == 0 {
		t.Fatalf("invalid plugin response: %s", rsp.GetError())
	}
	if !proto.Equal(rsp, run(t, dir, req)) || !maps.Equal(before, tree(t, dir)) {
		t.Fatal("plugin output depends on invocation or changed its working directory")
	}
	files := map[string]string{}
	for _, file := range rsp.File {
		path := file.GetName()
		if !fs.ValidPath(path) || !strings.HasPrefix(path, "internal/") || files[path] != "" || strings.Contains(path, "imported") || strings.HasPrefix(path, "internal/data/") {
			t.Fatalf("unexpected output: %q", path)
		}
		files[path] = file.GetContent()
	}
	for name, text := range map[string]string{
		"internal/biz/echo.go":             "Custom EchoService",
		"internal/service/echo.go":         "example.org/shared/v1",
		"internal/server/register_gen.go":  "example.org/app/api",
		"internal/server/connect_gen.go":   "EchoService",
		"internal/server/validator_gen.go": "NewProtoValidator",
	} {
		if !strings.Contains(files[name], text) {
			t.Fatalf("missing %q in %s", text, name)
		}
	}
	project := t.TempDir()
	opts := codegen.Options{
		GoModule: "example.org/app", GoMappings: []string{"Mshared.proto=example.org/shared/v1"},
		IncludeFile: func(name string) bool { return name == "echo.proto" },
		Connect:     true, TemplateDir: filepath.Join(dir, "overrides"),
	}
	fds := &descriptorpb.FileDescriptorSet{File: req.ProtoFile}
	if err := generateProject(project, opts, fds); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(files, tree(t, project)) || !proto.Equal(req, echoRequest()) {
		t.Fatal("fresh project differs from plugin output or input descriptors changed")
	}

	// Project mode must retain edits and track only the newly added method.
	const service = "internal/service/echo.go"
	edited := files[service] + "\n// Hand-written\n"
	put(t, project, service, edited)
	put(t, project, "custom/__service__.txt.tmpl", "{{.Service.FullName}}")
	opts.Custom = []codegen.CustomTemplate{{TemplateDir: "custom", Out: "docs"}}
	svc := req.ProtoFile[1].Service[0]
	ping := proto.CloneOf(svc.Method[0])
	ping.Name = proto.String("Ping")
	svc.Method = append(svc.Method, ping)
	if err := generateProject(project, opts, fds); err != nil {
		t.Fatal(err)
	}
	got := tree(t, project)
	if got[service] != edited || got["docs/echo.txt"] != "echo.v1.EchoService" || !strings.Contains(got["internal/service/echo_ping.go"], "Ping(") || got[".sf/stubs/echo.json"] == "" {
		t.Fatal("lost a hand-written service, custom template, or incremental stub")
	}
	svc.Method = svc.Method[:1]
	if err := generateProject(project, opts, fds); err != nil {
		t.Fatal(err)
	}
	got = tree(t, project)
	if got[service] != edited || got["internal/service/echo_ping.go"] != "" {
		t.Fatal("stale stub was not removed safely")
	}
}

func TestGoPluginDiagnostics(t *testing.T) {
	for _, tc := range []struct{ option, want string }{
		{"", "go_module"},
		{"go_module=../bad", "go_module"},
		{"go_module=example.org/app,db=bad", "database dialect"},
		{"go_module=example.org/app,connect=invalid", "connect"},
		{"go_module=example.org/app,spelling=bad", "spelling"},
	} {
		req := echoRequest()
		req.Parameter = proto.String(tc.option)
		rsp := run(t, t.TempDir(), req)
		if len(rsp.File) != 0 || !strings.Contains(rsp.GetError(), tc.want) {
			t.Errorf("expected response error containing %q, got %q (%d files)", tc.want, rsp.GetError(), len(rsp.File))
		}
	}
	req := echoRequest()
	req.FileToGenerate = append(req.FileToGenerate, "echo.proto")
	rsp := run(t, t.TempDir(), req)
	if len(rsp.File) != 0 || !strings.Contains(rsp.GetError(), "FileToGenerate") {
		t.Fatalf("accepted duplicate root: %q", rsp.GetError())
	}
}

func TestInvalidOutputNames(t *testing.T) {
	for _, tc := range []struct{ resource, want string }{
		{"../Bad", "invalid Go resource"},
		{"ProviderGen", "duplicate generated file"},
		{"Imported", "duplicate generated file"},
	} {
		req := echoRequest()
		req.FileToGenerate = append(req.FileToGenerate, "shared.proto")
		service := req.ProtoFile[1].Service[0]
		service.Options = new(descriptorpb.ServiceOptions)
		proto.SetExtension(service.Options, sfv1.E_Service, &sfv1.ServiceOptions{Resource: &sfv1.ResourceSpec{Name: tc.resource}})
		rsp := run(t, t.TempDir(), req)
		if len(rsp.File) != 0 || !strings.Contains(rsp.GetError(), tc.want) {
			t.Fatalf("resource %q: got %d files and %q", tc.resource, len(rsp.File), rsp.GetError())
		}
	}
}

func TestBufCRUD(t *testing.T) {
	buf, err := exec.LookPath("buf")
	if err != nil {
		t.Skip("requires buf")
	}
	dir := t.TempDir()
	arch, err := sfproto.FS.ReadFile("sf/arch/v2/arch.proto")
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "deps/sf/arch/v2/arch.proto", string(arch))
	put(t, dir, "buf.yaml", "version: v2\nmodules:\n  - path: deps\n  - path: api\n")
	put(t, dir, "buf.gen.yaml", fmt.Sprintf("version: v2\nplugins:\n  - local: %q\n    out: gen\n    strategy: all\n    opt: go_module=example.org/app\n", os.Args[0]))
	put(t, dir, "api/article/v1/article.proto", `syntax = "proto3";
package article.v1;
import "sf/arch/v2/arch.proto";
import "google/protobuf/timestamp.proto";
import "google/protobuf/empty.proto";
import "google/protobuf/field_mask.proto";
service ArticleService {
 option (sf.arch.v2.cell) = {
   domain: "article"
   meta: { key: "sf.starter" value: "crud" }
   state: { state_message: "article.v1.Article" access_mode: STATE_ACCESS_MODE_EXTERNAL_STORE durability: {storage_ref: "db:articles"} }
 };
 rpc CreateArticle(CreateArticleRequest) returns (Article);
 rpc GetArticle(GetArticleRequest) returns (Article);
 rpc UpdateArticle(UpdateArticleRequest) returns (Article);
 rpc DeleteArticle(DeleteArticleRequest) returns (google.protobuf.Empty);
 rpc ListArticles(ListArticlesRequest) returns (ArticleSet);
}
enum ArticleStatus {
 ARTICLE_STATUS_UNSPECIFIED=0; ARTICLE_STATUS_ACTIVE=1; ARTICLE_STATUS_DELETED=2;
}
message Article {
 string id=1; string title=2; bool published=3; int64 views=4;
 google.protobuf.Timestamp created_at=5; google.protobuf.Timestamp updated_at=6; ArticleStatus status=7;
}
message ArticleSet { repeated Article articles=1; string next_page_token=2; }
message CreateArticleRequest { Article article=1; }
message GetArticleRequest { string id=1; }
message UpdateArticleRequest { Article article=1; google.protobuf.FieldMask update_mask=2; }
message DeleteArticleRequest { string id=1; }
message ListArticlesRequest { int32 page_size=1; string page_token=2; string filter=3; string order_by=4; }
`)
	for _, args := range [][]string{{"generate", "api"}, {"build", "api", "--as-file-descriptor-set", "-o", "api.binpb"}} {
		cmd := exec.CommandContext(t.Context(), buf, args...)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "SF_TEST_GO_LAYERS=1")
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("buf %v: %v\n%s", args, err, raw)
		}
	}
	files := tree(t, filepath.Join(dir, "gen"))
	for name, text := range map[string]string{
		"internal/biz/article.go":               "ArticleUsecase",
		"internal/service/article.go":           "UpdateArticle",
		"internal/data/article.go":              "NewArticleRepo",
		"internal/data/sql/queries/article.sql": "UPDATE",
		"internal/server/register_gen.go":       "example.org/app/api/article/v1",
	} {
		if !strings.Contains(files[name], text) {
			t.Errorf("expected %q in %s", text, name)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "api.binpb"))
	if err != nil {
		t.Fatal(err)
	}
	fds := new(descriptorpb.FileDescriptorSet)
	if err = proto.Unmarshal(data, fds); err != nil {
		t.Fatal(err)
	}
	opts := codegen.Options{GoModule: "example.org/app", DB: "sqlite", IncludeFile: func(name string) bool { return name == "article/v1/article.proto" }}
	dst := t.TempDir()
	if err = generateProject(dst, opts, fds); err != nil {
		t.Fatal(err)
	}
	app := tree(t, dst)
	if !strings.Contains(app[".sf/crud-layers.json"], "internal/data/sql/queries/article.sql") {
		t.Fatal("missing incremental CRUD ownership")
	}
	delete(app, ".sf/crud-layers.json")
	if !maps.Equal(files, app) {
		t.Fatal("Buf and project generation disagree")
	}
	req := &pluginpb.CodeGeneratorRequest{ProtoFile: fds.File, FileToGenerate: []string{"article/v1/article.proto"}, Parameter: proto.String("go_module=example.org/app,db=none")}
	rsp := run(t, dir, req)
	if !strings.Contains(rsp.GetError(), "db: none") || len(rsp.File) != 0 {
		t.Fatalf("db=none dropped a CRUD dependency: %q", rsp.GetError())
	}
}

func generateProject(root string, opts codegen.Options, fds *descriptorpb.FileDescriptorSet) error {
	plan, err := Prepare(opts, fds)
	if err != nil {
		return err
	}
	return plan.Render(root)
}
