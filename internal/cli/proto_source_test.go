package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

const rawService = `syntax = "proto3";
package echo.v1;
service EchoService { rpc Echo(EchoRequest) returns (EchoResponse); }
message EchoRequest { string message = 1; }
message EchoResponse { string message = 1; }
`

func TestProtoOnlyLayouts(t *testing.T) {
	for _, prefix := range []string{"proto/api", "proto", "."} {
		t.Run(prefix, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "My Project")
			src := putFixture(t, root, filepath.Join(prefix, "echo/v1/echo.proto"), rawService)
			for _, target := range []string{targetGo, targetFullStack, targetTypeScript} {
				cfg, err := loadConfigForTarget(root, target)
				if err != nil {
					t.Fatal(err)
				}
				if !cfg.protoOnly || cfg.Target != target || cfg.Name != "my-project" || !isSchemaOnlyDir(root) {
					t.Fatal(cfg)
				}
				if target == targetTypeScript && cfg.GoModule != "" || target != targetTypeScript && (cfg.GoModule != "example.com/my-project" || cfg.DB != dbNone) {
					t.Fatalf("wrong defaults for %s: %+v", target, cfg)
				}
				tmp := t.TempDir()
				if err = syncModelInputs(root, tmp); err != nil {
					t.Fatal(err)
				}
				if fixtureContent(t, filepath.Join(tmp, "proto/api/echo/v1/echo.proto")) != rawService {
					t.Fatal("source-relative import path changed")
				}
			}
			if files, _ := os.ReadDir(root); len(files) != 1 || fixtureContent(t, src) != rawService {
				t.Fatalf("model was modified: %v", files)
			}
		})
	}
}

func TestStandaloneProtoPreservesImportRoot(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	root := t.TempDir()
	out := filepath.Join(root, "build")
	putFixture(t, root, "echo.proto", rawService)
	putFixture(t, root, "conf/conf.proto", `syntax="proto3"; package conf; message Settings {}`)
	putFixture(t, root, "third_party/shared/v1/shared.proto", `syntax="proto3"; package shared.v1; message Shared {}`)
	for _, dir := range []string{"node_modules", "vendor", ".hidden", "out", "another", "nested/out", "nested/vendor", "nested/node_modules"} {
		putFixture(t, root, dir+"/invalid.proto", "not part of this model")
	}
	putFixture(t, root, "another/go.mod", "module example.com/other")
	for range 2 {
		cfg, err := loadConfigForTarget(root, targetGo)
		if err != nil {
			t.Fatal(err)
		}
		if err := materializeSchemaDir(root, out, cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.DB != dbNone || fileExists(filepath.Join(out, "internal/data/data.go")) {
			t.Fatal("invented storage for a plain RPC")
		}
		if fixtureContent(t, filepath.Join(out, "proto/api/echo.proto")) != rawService ||
			!fileExists(filepath.Join(out, "proto/conf/conf.proto")) || !fileExists(filepath.Join(out, "proto/third_party/shared/v1/shared.proto")) {
			t.Fatal("misplaced standalone API or import")
		}
		if entries, _ := os.ReadDir(apiRoot(out)); len(entries) != 1 {
			t.Fatalf("nested project or dependency included in the API: %v", entries)
		}
		if err := runCmd(out, buildToolEnv(), "buf", "lint"); err != nil {
			t.Fatal(err)
		}
	}
	// Only a root-level file gets the path exception. Bad package names
	// still fail the same Buf lint that checks regular projects.
	putFixture(t, out, "proto/api/echo.proto", strings.Replace(rawService, "echo.v1", "echo", 1))
	cmd := exec.Command("buf", "lint")
	cmd.Dir = out
	if log, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(log), "version") {
		t.Fatalf("lost package version validation: %v %s", err, log)
	}
	if err := os.Remove(filepath.Join(root, "echo.proto")); err != nil {
		t.Fatal(err)
	}
	if isProtoSource(root) {
		t.Fatal("the application output or a dependency was mistaken for a new model")
	}
}

func TestSourceRelativeBindings(t *testing.T) {
	root := t.TempDir()
	putFixture(t, root, "proto/api/echo/v1/echo.proto", rawService)
	putFixture(t, root, "buf.gen.yaml", `version: v2
plugins:
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative
  - local: [sf, _plugin, policy]
    out: api
`)
	f := func(name, pkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{Name: proto.String(name), Options: &descriptorpb.FileOptions{GoPackage: proto.String(pkg)}}
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		f("common/v1/row.proto", "example.org/a/api/common/v1;rowpb"),
		f("echo/v1/echo.proto", "example.org/imported/echo;echopb"),
	}}
	cfg := protoSourceConfig(root, targetGo)
	include := apiInputs(root)
	mod, err := inferGoModule(fds, include, cfg.GoModule)
	if err != nil || mod != cfg.GoModule {
		t.Fatal("a dependency decided the application module")
	}
	plan, err := appGoBufPlan(root, cfg, fds)
	if err != nil {
		t.Fatal(err)
	}
	opts := codegen.Options{IncludeFile: include, GoModule: cfg.GoModule, GoMappings: plan.mappings}
	_, got := opts.DescriptorInputs(fds)
	want := "Mecho/v1/echo.proto=" + mod + "/api/echo/v1;echopb"
	if !slices.Equal(got, []string{want}) {
		t.Fatalf("wrong in-process mapping: %s", got)
	}
	raw, err := plan.render(root, "/bin/sf", mod, cfg.Codegen.TemplateDir, fds)
	if err != nil || strings.Count(string(raw), want) != 2 {
		t.Fatalf("Buf and model mappings disagree: %v %s", err, raw)
	}
	fds.File[1] = f("echo/v1/echo.proto", "example.org/original/api/echo/v1;echopb")
	if mod, err := inferGoModule(fds, include, "fallback"); err != nil || mod != "example.org/original" {
		t.Fatalf("did not infer module: %s %v", mod, err)
	}
}

func TestPlainTodoFilenameDoesNotSelectExample(t *testing.T) {
	root := t.TempDir()
	putFixture(t, root, "proto/api/todo/v1/todo.proto", strings.Replace(rawService, "echo.v1", "todo.v1", 1))
	if err := BootstrapSkeleton(root, &ProjectConfig{Name: "app", GoModule: "example.org/app", DB: dbNone}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"internal/server/hooks.go", "README.md"} {
		if strings.Contains(strings.ToLower(fixtureContent(t, filepath.Join(root, rel))), "todo") {
			t.Fatalf("sample conventions leaked into %s", rel)
		}
	}
	if fileExists(filepath.Join(root, "internal/biz/todo.go")) {
		t.Fatal("sample implementation leaked into the application")
	}
}

func TestLooseRootGuardsInputsAndChecksBreaking(t *testing.T) {
	for _, tool := range []string{"git", "buf"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("requires %s", tool)
		}
	}
	for _, prefix := range []string{".", "proto"} {
		t.Run(prefix, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(prefix, "echo/v1/echo.proto")
			putFixture(t, root, file, rawService)
			git := func(args ...string) {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = root
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git: %v %s", err, out)
				}
			}
			git("init", "-q")
			git("add", ".")
			git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.org", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "initial")
			if err := checkModelDestination(root, filepath.Join(root, prefix, "echo/v1")); err == nil {
				t.Fatal("would overwrite API source")
			}
			if err := lintTarget(root, targetTypeScript, "", true, false); err != nil {
				t.Fatalf("unchanged model: %v", err)
			}
			putFixture(t, root, file, strings.Replace(rawService, "string message = 1;", "", 1))
			if err := lintTarget(root, targetTypeScript, "", true, false); err == nil || !strings.Contains(err.Error(), "buf breaking") {
				t.Fatalf("removed field passed: %v", err)
			}
		})
	}
}
