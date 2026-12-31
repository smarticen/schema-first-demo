package cli_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"schema-first-demo/internal/cli"

	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

// Integration cases share a read-only executable, never their projects.
// Build lazily so unit-only runs do not need to link a CLI.
var testBinDir string

func TestMain(m *testing.M) {
	var err error
	testBinDir, err = os.MkdirTemp("", "sf-cli-tests-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(testBinDir)
	m.Run()
}

var testExecutable = sync.OnceValues(func() (string, error) {
	bin := filepath.Join(testBinDir, "sf.exe")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/sf").CombinedOutput(); err != nil {
		return "", fmt.Errorf("build sf binary: %w\n%s", err, out)
	}
	return bin, nil
})

func buildTestSF(t *testing.T) string {
	t.Helper()
	bin, err := testExecutable()
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

func mustRunSF(t *testing.T, dir, sf string, args ...string) string {
	t.Helper()
	out, err := runBin(dir, sf, args...)
	if err != nil {
		t.Fatalf("sf %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// Exercise the executable's multicall dispatch, including the binary-only
// stdout contract. An empty byte stream is a valid CodeGeneratorRequest.
func TestExecutablePluginDispatch(t *testing.T) {
	sf := buildTestSF(t)
	for _, name := range []string{"crud", "errors", "go", "policy", "template", "topology", "typescript"} {
		t.Run(name, func(t *testing.T) {
			raw, err := exec.Command(sf, "_plugin", name).Output()
			if err != nil {
				t.Fatal(err)
			}
			var response pluginpb.CodeGeneratorResponse
			if err := proto.Unmarshal(raw, &response); err != nil {
				t.Fatalf("invalid plugin output: %v", err)
			}
			if response.GetSupportedFeatures()&uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL) == 0 {
				t.Fatalf("missing proto3 optional support: %v", &response)
			}
		})
	}
	for _, args := range [][]string{{"_plugin"}, {"_plugin", "typo"}, {"_plugin", "policy", "--help"}} {
		if out, err := exec.Command(sf, args...).Output(); err == nil || len(out) != 0 {
			t.Fatalf("sf %v: expected a usage error with empty stdout, got %v, %q", args, err, out)
		}
	}
}

func TestNewGenerateVerifyAndAddResource(t *testing.T) {
	sfBin := buildTestSF(t)
	projDir := filepath.Join(t.TempDir(), "demo")
	if out, err := runBin(filepath.Dir(projDir), sfBin, "new", projDir, "--resource", "item", "--fields", "title:string", "--name", "demo", "--module", "example.com/demo", "--db", "sqlite"); err != nil {
		t.Fatalf("sf new failed: %v\n%s", err, out)
	}

	// Assert ZERO lock-in
	goModBytes, err := os.ReadFile(filepath.Join(projDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := string(goModBytes)
	if strings.Contains(goMod, "replace ") || strings.Contains(goMod, "schema-first-demo") {
		t.Fatalf("standalone go.mod must have zero lock-in:\n%s", goMod)
	}

	// Starter generate + verify (includes generated policy middleware & error helpers tests)
	if out, err := runBin(projDir, sfBin, "generate"); err != nil {
		t.Fatalf("starter sf generate failed: %v\n%s", err, out)
	}
	// Ensure generated options & protos are 100% self-contained inside the project module
	archPB, err := os.ReadFile(filepath.Join(projDir, "api/sf/arch/v2/arch.pb.go"))
	if err != nil {
		t.Fatalf("expected project-local api/sf/arch/v2/arch.pb.go: %v", err)
	}
	if strings.Contains(string(archPB), "schema-first-demo") {
		t.Fatal("api/sf/arch/v2/arch.pb.go must not reference schema-first-demo")
	}
	itemPB, err := os.ReadFile(filepath.Join(projDir, "api/item/v1/item.pb.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(itemPB), "schema-first-demo") || !strings.Contains(string(itemPB), `"example.com/demo/api/sf/arch/v2"`) {
		t.Fatalf("item.pb.go must import the project-local architecture options")
	}
	if out, err := runBin(projDir, sfBin, "verify"); err != nil {
		t.Fatalf("starter sf verify failed: %v\n%s", err, out)
	}

	// Export built-in codegen templates & verify custom template directory
	if out, err := runBin(projDir, sfBin, "template", "export"); err != nil {
		t.Fatalf("sf template export failed: %v\n%s", err, out)
	}
	if out, err := runBin(projDir, sfBin, "template", "init", ".sf/custom-docs"); err != nil {
		t.Fatalf("sf template init failed: %v\n%s", err, out)
	}
	// Override biz.go.tmpl with a harmless comment marker
	bizTmplPath := filepath.Join(projDir, ".sf/templates/go/biz.go.tmpl")
	origBizTmpl, err := os.ReadFile(bizTmplPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bizTmplPath, append([]byte("// OVERRIDE_MARKER_BIZ\n"), origBizTmpl...), 0o644); err != nil {
		t.Fatal(err)
	}
	// Register custom template dir in sf.yaml
	sfYAMLPath := filepath.Join(projDir, "sf.yaml")
	sfCfg := "name: demo\ngo_module: example.com/demo\ndb: sqlite\ncodegen:\n  template_dir: .sf/templates\n  custom:\n    - name: docs\n      template_dir: .sf/custom-docs\n      out: gen/docs\n"
	if err := os.WriteFile(sfYAMLPath, []byte(sfCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	// Add a new CRUD resource with sf.arch.v2 options
	if out, err := runBin(projDir, sfBin, "add", "resource", "article", "--fields", "title:string,body:string,published:bool,views:int64", "--with-migration"); err != nil {
		t.Fatalf("sf add resource failed: %v\n%s", err, out)
	}
	if out, err := runBin(projDir, sfBin, "migrate", "hash"); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	if out, err := runBin(projDir, sfBin, "generate"); err != nil {
		t.Fatalf("sf generate after add resource failed: %v\n%s", err, out)
	}

	for _, rel := range []string{
		"api/item/v1/item_policy.pb.go",
		"api/article/v1/error_reason_errors.pb.go",
		"api/article/v1/article_policy.pb.go",
		"internal/data/sql/snapshot/schema.sql",
		"internal/data/sql/snapshot/schema.json",
		"internal/data/sql/queries/article.sql",
		"internal/data/db/article.sql.go",
		"internal/data/aip_sql_gen.go",
		"internal/biz/article.go",
		"internal/biz/provider_gen.go",
		"internal/data/article.go",
		"internal/data/article_test.go",
		"internal/data/provider_gen.go",
		"internal/service/article.go",
		"internal/service/article_test.go",
		"internal/service/provider_gen.go",
		"internal/server/register_gen.go",
		"cmd/server/wire_gen.go",
		"topology.mmd",
		"topology.json",
		"topology.c4",
		"gen/docs/API_MATRIX.md",
		"gen/docs/article_summary.md",
	} {
		if _, err := os.Stat(filepath.Join(projDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing generated file %s: %v", rel, err)
		}
	}

	bizArticle, err := os.ReadFile(filepath.Join(projDir, "internal/biz/article.go"))
	if err != nil || !strings.Contains(string(bizArticle), "OVERRIDE_MARKER_BIZ") {
		t.Fatalf("expected overridden biz.go.tmpl marker in internal/biz/article.go: err=%v", err)
	}
	matrix, err := os.ReadFile(filepath.Join(projDir, "gen/docs/API_MATRIX.md"))
	if err != nil || !strings.Contains(string(matrix), "ArticleService") || !strings.Contains(string(matrix), "ItemService") {
		t.Fatalf("unexpected API_MATRIX.md: err=%v body=%s", err, string(matrix))
	}

	regBytes, err := os.ReadFile(filepath.Join(projDir, "internal/server/register_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	reg := string(regBytes)
	if !strings.Contains(reg, "ItemService") || !strings.Contains(reg, "ArticleService") || !strings.Contains(reg, "NewArticleServiceMiddleware") {
		t.Fatalf("register_gen.go missing services or policy middlewares:\n%s", reg)
	}

	// Mark existing handwritten service/article.go and add a custom RPC method
	svcFile := filepath.Join(projDir, "internal/service/article.go")
	svcRaw, err := os.ReadFile(svcFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(svcFile, append(svcRaw, []byte("\n// HANDWRITTEN_ARTICLE_MARKER\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	protoPath := filepath.Join(projDir, "proto/api/article/v1/article.proto")
	protoRaw, err := os.ReadFile(protoPath)
	if err != nil {
		t.Fatal(err)
	}
	updatedProto := strings.Replace(
		string(protoRaw),
		"message ArticleSet {",
		"message PingRequest {}\nmessage PingResponse { string message = 1; }\n\nmessage ArticleSet {",
		1,
	)
	idx := strings.Index(updatedProto, "\n}\n\nenum ArticleStatus")
	if idx < 0 {
		t.Fatal("failed to locate end of ArticleService in article.proto")
	}
	updatedProto = updatedProto[:idx] + "\n\n  rpc Ping (PingRequest) returns (PingResponse) {\n    option (google.api.http) = {\n      get: \"/v1/articles/ping\"\n    };\n  }" + updatedProto[idx:]
	if err := os.WriteFile(protoPath, []byte(updatedProto), 0o644); err != nil {
		t.Fatal(err)
	}

	if out, err := runBin(projDir, sfBin, "generate"); err != nil {
		t.Fatalf("incremental sf generate failed: %v\n%s", err, out)
	}
	afterSvc, err := os.ReadFile(svcFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(afterSvc), "HANDWRITTEN_ARTICLE_MARKER") {
		t.Fatal("incremental generate overwrote handwritten internal/service/article.go")
	}
	for _, stub := range []string{"internal/service/article_ping.go", "internal/biz/article_ping.go"} {
		if _, err := os.Stat(filepath.Join(projDir, filepath.FromSlash(stub))); err != nil {
			t.Errorf("missing incremental stub %s: %v", stub, err)
		}
	}

	// Final full verify
	if out, err := runBin(projDir, sfBin, "verify"); err != nil {
		t.Fatalf("final sf verify failed: %v\n%s", err, out)
	}
}

func TestCustomLayoutRepoLocalAndModuleRewrite(t *testing.T) {
	sfBin := buildTestSF(t)
	tmp := t.TempDir()

	layoutDir := filepath.Join(tmp, "custom-layout")
	if out, err := runBin(tmp, sfBin, "template", "export", "--layout", layoutDir); err != nil {
		t.Fatalf("sf template export --layout failed: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(layoutDir, "CUSTOM_LAYOUT.md"), []byte("custom layout marker\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	projDir := filepath.Join(tmp, "mycustom")
	if out, err := runBin(tmp, sfBin, "new", projDir, "-r", layoutDir, "--name", "mycustom", "--module", "example.com/mycustom", "--db", "sqlite"); err != nil {
		t.Fatalf("sf new -r failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(projDir, "CUSTOM_LAYOUT.md")); err != nil {
		t.Fatalf("missing CUSTOM_LAYOUT.md from custom layout: %v", err)
	}
	goMod, err := os.ReadFile(filepath.Join(projDir, "go.mod"))
	if err != nil || !strings.Contains(string(goMod), "module example.com/mycustom") {
		t.Fatalf("expected rewritten go.mod module: err=%v body=%s", err, string(goMod))
	}
	// The exported layout leaves the business model to the project owner.
	mustRunSF(t, projDir, sfBin, "add", "resource", "book", "--fields", "title:string", "--with-migration")
	mustRunSF(t, projDir, sfBin, "migrate", "hash")
	if out, err := runBin(projDir, sfBin, "verify"); err != nil {
		t.Fatalf("custom layout sf verify failed: %v\n%s", err, out)
	}
}

func TestLintDetectsLayerViolation(t *testing.T) {
	projDir := filepath.Join(t.TempDir(), "layered")
	if err := cli.NewWithOptions(cli.NewOptions{TargetDir: projDir, Resource: "item"}); err != nil {
		t.Fatal(err)
	}
	badFile := filepath.Join(projDir, "internal/service/violation.go")
	if err := os.MkdirAll(filepath.Dir(badFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badFile, []byte("package service\nimport _ \"example.com/layered/internal/data\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := cli.Lint(projDir, false)
	if err == nil {
		t.Fatal("expected cli.Lint to fail on layer violation")
	}
	if !strings.Contains(err.Error(), "service must depend on biz, never data") {
		t.Fatalf("unexpected lint error: %v", err)
	}
}

func TestTopologyLintDetectsCycleAndUnknownDep(t *testing.T) {
	projDir := filepath.Join(t.TempDir(), "topo")
	if err := cli.New(projDir, "topo", "example.com/topo", ""); err != nil {
		t.Fatalf("cli.New failed: %v", err)
	}
	writeEchoFile(t, projDir, "proto/api/echo/v1/echo.proto", strings.Replace(echoProto,
		`depends_on: ["echo.v1.InboxService"]`,
		`depends_on: ["ghost.v1.GhostService", "echo.v1.EchoService"]`, 1))
	err := cli.Lint(projDir, false)
	if err == nil {
		t.Fatal("expected cli.Lint to fail on unknown dep and cycle")
	}
	if !strings.Contains(err.Error(), "UNKNOWN_SERVICE_DEP") || !strings.Contains(err.Error(), "DEPENDENCY_CYCLE") {
		t.Fatalf("unexpected topology lint error: %v", err)
	}
}

func listFilesRel(t *testing.T, root string, skip ...string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "out" || slices.Contains(skip, rel) {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("list files under %s: %v", root, err)
	}
	return files
}

func exampleFiles(t *testing.T, root string, skip ...string) []string {
	t.Helper()
	return listFilesRel(t, root, append(skip, "bin", "src/.sf", "node_modules", "src/web/node_modules", "src/web/dist")...)
}

// An example must be usable with the application toolchain alone.
func TestExamplesDoNotRequireFrameworkProofs(t *testing.T) {
	for _, name := range []string{"todo", "wiki"} {
		root := filepath.Join("..", "..", "examples", name)
		for _, rel := range exampleFiles(t, root, "data", ".sf", ".task") {
			switch {
			case strings.HasSuffix(rel, ".lean"), strings.HasPrefix(rel, "proofs/"),
				rel == "lean-toolchain", rel == "lakefile.toml":
				t.Errorf("examples/%s includes framework research file %s", name, rel)
			case rel == "Taskfile.yml" || strings.HasSuffix(rel, "_test.go"):
				data, err := os.ReadFile(filepath.Join(root, rel))
				if err != nil {
					t.Fatal(err)
				}
				for _, step := range []string{"SF_BEHAVIOR_TRACES", "test:formal", "test:models", "lake build", "lake env", "sf prove"} {
					if bytes.Contains(data, []byte(step)) {
						t.Errorf("examples/%s/%s depends on %q", name, rel, step)
					}
				}
			}
		}
	}
}

// Keep the checkout and all previous outputs outside the test workspace.
func isolatedExample(t *testing.T, name string, required ...string) string {
	t.Helper()
	root := filepath.Join("..", "..", "examples", name)
	source := filepath.Join(t.TempDir(), name)
	files := exampleFiles(t, root, "data", ".sf", ".task")
	for _, rel := range append(required, "package.json", "package-lock.json", "tsconfig.json", "src/go.mod", "src/cmd/server/main.go", "src/web/assets.go", "src/web/src/main.tsx") {
		if !slices.Contains(files, rel) {
			t.Fatalf("examples/%s missing %s", name, rel)
		}
	}
	originals := make(map[string][]byte, len(files))
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(source, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
		originals[rel] = data
	}
	t.Cleanup(func() {
		if after := exampleFiles(t, source); !slices.Equal(files, after) {
			t.Errorf("%s input files changed!\nbefore: %v\nafter: %v", name, files, after)
		}
		for rel, original := range originals {
			if data, err := os.ReadFile(filepath.Join(source, rel)); err != nil || !bytes.Equal(original, data) {
				t.Errorf("%s input %s changed: %v", name, rel, err)
			}
		}
	})
	return source
}

// Exercise CLI generation against the standalone Buf plan. Each application's
// own verification job runs its full test suite and builds its frontend.
func verifyExample(t *testing.T, sfBin, source, out string) {
	t.Helper()
	mustRunSF(t, filepath.Dir(source), sfBin, "generate", "--dir", source, "--out", out)
	checkGeneratedExample(t, source, out)
	if testing.Short() {
		return
	}
	// The production Buf plans and CLI must publish the same file set and
	// bytes. Their manifests hash every artifact, including custom templates.
	name, base := filepath.Base(source), t.TempDir()
	app := "examples/" + name
	t.Setenv("PATH", filepath.Join(source, "node_modules", ".bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	if log, err := runBin("../..", "buf", "generate", "--config", app+"/buf.app.yaml", "--template", app+"/buf.gen.yaml", "--output", base); err != nil {
		t.Fatalf("standalone generation: %v\n%s", err, log)
	}
	manifest := func(dir string) []byte {
		raw, err := os.ReadFile(filepath.Join(dir, ".sf", "app.json"))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if !bytes.Equal(manifest(out), manifest(filepath.Join(base, app, "out", name))) {
		t.Fatalf("%s: sf generate and standalone Buf published different generated files", name)
	}
	t.Run("page_rejects_renamed_proto_field", func(t *testing.T) {
		// Change just the field name in the isolated model. A stale SDK, untyped
		// view or excluded TSX entry would silently accept the old property.
		file, decl, field, page := "todo/v1/todo.proto", "bool completed = 4", "completed", "TodoList.tsx"
		if name == "wiki" {
			file, decl, field, page = "retrieval/v1/retrieval.proto", "string snippet = 3", "snippet", "Search.tsx"
		}
		path := filepath.Join(source, "proto/api", file)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.WriteFile(path, raw, 0644); err != nil {
				t.Error(err)
			}
		})
		changed := strings.Replace(decl, field, "renamed_"+field, 1)
		if err := os.WriteFile(path, bytes.Replace(raw, []byte(decl), []byte(changed), 1), 0644); err != nil {
			t.Fatal(err)
		}
		before := manifest(out)
		log, err := runBin(source, sfBin, "verify", "--out", out)
		if err == nil || !strings.Contains(log, page+"(") || !strings.Contains(log, "TS2339: Property '"+field+"'") {
			t.Fatalf("expected a TypeScript error in %s for %s: %v\n%s", page, field, err, log)
		}
		if !bytes.Equal(manifest(out), before) {
			t.Fatal("failed typecheck published a broken SDK")
		}
	})
}

var directRPC = regexp.MustCompile(`\bfetch\s*\(|["']/v1/`)
var signedImageGET = regexp.MustCompile(`\bfetch\(\s*signedUrl,\s*\{\s*mode:\s*"same-origin",\s*credentials:\s*"same-origin",\s*signal,?\s*\}\s*\)`)

func bypassesExampleRPC(example, rel, body string) bool {
	// The GIF decoder reads bytes from a signed URL returned by GetRawAsset.
	// Allow just that same-origin GET. Still inspect the rest of the component.
	if example == "wiki" && rel == "src/web/src/features/MotionImage.tsx" {
		body = strings.Replace(body, signedImageGET.FindString(body), "", 1)
	}
	return directRPC.MatchString(body)
}

func TestExampleRPCGuard(t *testing.T) {
	const file = "src/web/src/features/MotionImage.tsx"
	const get = `fetch(signedUrl, {mode: "same-origin", credentials: "same-origin", signal})`
	if bypassesExampleRPC("wiki", file, get) {
		t.Fatal("signed media download treated as an RPC")
	}
	for _, body := range []string{
		get + "\n" + get,
		get + `; fetch(endpoint)`,
		get + `; const endpoint = "/v1/pages"`,
		strings.Replace(get, "signal", `method: "POST", signal`, 1),
		strings.Replace(get, "same-origin", "cors", 1),
	} {
		if !bypassesExampleRPC("wiki", file, body) {
			t.Errorf("unexpected direct request allowed: %s", body)
		}
	}
	if !bypassesExampleRPC("wiki", "Search.tsx", get) || !bypassesExampleRPC("todo", file, get) {
		t.Fatal("signed media exception escaped the wiki image component")
	}
}

func checkGeneratedExample(t *testing.T, source, out string) {
	t.Helper()
	read := func(root, rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	module := "example.com/" + filepath.Base(source)
	if mod := read(out, "go.mod"); !strings.HasPrefix(mod, "module "+module+"\n") ||
		strings.Contains(mod, "replace ") || strings.Contains(mod, module+"/app") || strings.Contains(mod, "schema-first-demo") {
		t.Fatalf("generated module has unexpected dependencies:\n%s", mod)
	}
	for rel, wants := range map[string][]string{
		"internal/server/connect_gen.go":  {"registerConnect", "connect.NewUnaryHandlerSimple"},
		"web/sdk.ts":                      {"createBrowserClients", "useBinaryFormat: true", "idempotency"},
		"internal/biz/application_gen.go": {"type Application interface {"},
		"internal/biz/provider_gen.go":    {"type Dependencies struct {", "type Factory func(Dependencies) Application"},
		"cmd/server/main.go":              {"package bootstrap", "func Run(", "biz.Factory", "fs.FS"},
		"cmd/server/wire_gen.go":          {"Code generated by Wire", "biz.Dependencies{", "biz.ProvideApplication(", "server.NewWebOptions("},
	} {
		body := read(out, rel)
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing %q", rel, want)
			}
		}
	}
	for _, rel := range []string{"src", "integration", "sf.yaml", "schema", "proto", "internal/data/sql/migrations", "internal/data/sql/queries", "web/src", "web/index.html", "web/dist", "web/package.json", "node_modules", "internal/server/webdist", "internal/server/index.html", "internal/biz/handbook.json"} {
		if _, err := os.Lstat(filepath.Join(out, rel)); !os.IsNotExist(err) {
			t.Errorf("application file or directory in generated module: %s", rel)
		}
	}
	// Some paths (e.g. internal/biz/todo.go) exist in both modules. Reject
	// copies even when renamed or prefixed with a generated-file marker.
	handwritten := make(map[string]string)
	for _, rel := range exampleFiles(t, source) {
		if !strings.HasPrefix(rel, "src/") {
			continue
		}
		switch filepath.Ext(rel) {
		case ".ts", ".tsx", ".js", ".jsx", ".go", ".json", ".html":
			body := read(source, rel)
			handwritten[strings.TrimSpace(body)] = rel
			if strings.HasPrefix(rel, "src/web/src/") {
				if ext := filepath.Ext(rel); ext == ".jsx" || ext == ".js" {
					t.Errorf("%s bypasses strict TypeScript checks", rel)
				}
				if bypassesExampleRPC(filepath.Base(source), rel, body) {
					t.Errorf("%s bypasses generated RPC clients", rel)
				}
			}
		}
	}
	for _, rel := range listFilesRel(t, out) {
		page := strings.HasPrefix(rel, "web/pages/") && strings.HasSuffix(rel, ".tsx")
		if strings.HasPrefix(rel, "web/") && !strings.HasSuffix(rel, ".ts") && !page {
			t.Errorf("unexpected web artifact %s", rel)
		}
		if !strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, ".json") && !strings.HasSuffix(rel, ".ts") && !strings.HasSuffix(rel, ".tsx") {
			continue
		}
		body := read(out, rel)
		if strings.Contains(body, module+"/app") || strings.Contains(body, "../src") || strings.Contains(body, source) {
			t.Errorf("generated %s references the application source", rel)
		}
		if strings.HasPrefix(body, "// Code generated ") || strings.HasPrefix(body, "// @generated by ") {
			_, body, _ = strings.Cut(body, "\n")
		}
		if path, ok := handwritten[strings.TrimSpace(body)]; ok {
			t.Errorf("%s was copied to generated %s", path, rel)
		}
	}
}

func TestSchemaOnlyExampleGenerateAndVerify(t *testing.T) {
	sfBin := buildTestSF(t)
	srcExample := isolatedExample(t, "todo",
		"proto/api/todo/v1/todo.proto", "proto/api/todo/v1/error_reason.proto", "proto/api/audit/v1/audit.proto",
		"proto/conf/conf.proto", "schema/sql/queries/todo.sql", "schema/sql/migrations/atlas.sum",
		"src/internal/biz/todo.go", "src/internal/biz/principal.go", "src/internal/biz/title_test.go",
		"src/internal/behavior/behavior_test.go",
		"src/internal/server/validator_test.go", "src/internal/service/todo_test.go", "src/web/index.html")

	// Lint directly from the project directory.
	if out, err := runBin(srcExample, sfBin, "lint"); err != nil {
		t.Fatalf("schema-only sf lint failed: %v\n%s", err, out)
	}

	// Generate from a clean source tree before creating the default out/ directory.
	outDir := filepath.Join(t.TempDir(), "todo-app")
	verifyExample(t, sfBin, srcExample, outDir)
	spec, err := os.ReadFile(filepath.Join(outDir, "openapi.yaml"))
	if err != nil || !strings.Contains(string(spec), "/v1/todos/list:") {
		t.Fatalf("missing Todo OpenAPI routes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "cmd", "docs")); !os.IsNotExist(err) {
		t.Fatal("default application includes documentation service")
	}
	if out, err := runBin(srcExample, sfBin, "generate"); err != nil {
		t.Fatalf("standalone generate: %v %s", err, out)
	}
	defaultOut := filepath.Join(srcExample, "out", "todo")
	checkGeneratedExample(t, srcExample, defaultOut)
	docs := filepath.Join(srcExample, "out/todo-docs")
	if out, err := runBin(srcExample, sfBin, "docs", "build"); err != nil {
		t.Fatalf("build docs: %v %s", err, out)
	}
	for file, wants := range map[string][]string{
		"index.html":     {"Astro Starlight", "API 接口"},
		"api/index.html": {"TodoService", "ListTodos"},
		"api/operations/todoservice_listtodos/index.html": {"/v1/todos/list", "TodoService_ListTodos"},
		"reference/models/index.html":                     {"todo.v1.Todo", "todo.v1.TodoSet"},
		"architecture/topology/index.html":                {"sf-likec4-frame", "likec4/index.html#/view/index", "架构拓扑"},
		"likec4/index.html":                               {"likec4-root"},
		"database/overview/index.html":                    {"todos", "sqlite"},
		"database/todos/index.html":                       {"idx_todos_active_created"},
		"services/todo/index.html":                        {"TodoService", "todo:write", "CreateTodo"},
		"services/audit/index.html":                       {"AuditService", "In-process audit trail module"},
		"specs/rbac-matrix/index.html":                    {"TodoService", "60/min"},
		"specs/error-catalog/index.html":                  {"TODO_NOT_FOUND", "err.todo.not_found"},
		"specs/event-catalog/index.html":                  {"todo.v1.TodoCreatedEvent"},
		"specs/config-reference/index.html":               {"Server.HTTP.addr", "Data.Database.source"},
		"specs/pii-inventory/index.html":                  {"todo.v1.TodoCreatedEvent.title", "自动脱敏"},
		"ai-context/overview/index.html":                  {"todo.v1.TodoService"},
		"ai-context/todo/index.html":                      {"CreateTodo", "todo:write"},
	} {
		page, err := os.ReadFile(filepath.Join(docs, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(page), want) {
				t.Errorf("%s missing %s", file, want)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(docs, "likec4", "likec4-views.js")); err != nil {
		t.Fatalf("missing built LikeC4 application: %v", err)
	}
	for _, file := range []string{"schema.sql", "schema.json"} {
		raw, err := os.ReadFile(filepath.Join(outDir, "internal/data/sql/snapshot", file))
		if err != nil || !strings.Contains(string(raw), "idx_todos_active_created") || strings.Contains(string(raw), "atlas_schema_revisions") {
			t.Fatalf("invalid %s snapshot: %v", file, err)
		}
	}
	// Internal module AuditService must be injected into TodoUsecase and excluded from server registrar
	bizTodo, err := os.ReadFile(filepath.Join(outDir, "internal/biz/todo.go"))
	if err != nil || !strings.Contains(strings.Join(strings.Fields(string(bizTodo)), " "), "audit *AuditUsecase") {
		t.Fatalf("expected AuditUsecase injected into TodoUsecase: err=%v body=%s", err, string(bizTodo))
	}
	reg, err := os.ReadFile(filepath.Join(outDir, "internal/server/register_gen.go"))
	if err != nil || strings.Contains(string(reg), "AuditService") {
		t.Fatalf("register_gen.go must exclude internal AuditService: err=%v body=%s", err, string(reg))
	}
	topoMMD, err := os.ReadFile(filepath.Join(outDir, "topology.mmd"))
	if err != nil || !strings.Contains(string(topoMMD), "audit_v1_auditservice") || !strings.Contains(string(topoMMD), "emits") || !strings.Contains(string(topoMMD), "consumes") {
		t.Fatalf("unexpected topology.mmd: err=%v body=%s", err, string(topoMMD))
	}
}

func runBin(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestWikiExampleFullCapabilities(t *testing.T) {
	sfBin := buildTestSF(t)
	srcExample := isolatedExample(t, "wiki",
		"schema/bindings/app.yaml", "src/internal/biz/architecture.go", "src/internal/biz/handbook.json",
		"src/internal/biz/search_test.go", "src/integration/fixture_test.go", "src/integration/workspace_test.go")

	if out, err := runBin(srcExample, sfBin, "lint"); err != nil {
		t.Fatalf("wiki sf lint failed: %v\n%s", err, out)
	}

	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "wiki-app")
	verifyExample(t, sfBin, srcExample, outDir)

	// Internal services must stay out of server registrar
	reg, err := os.ReadFile(filepath.Join(outDir, "internal/server/register_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, internal := range []string{"AuditService", "CompilerService", "EmbeddingIndexService"} {
		if strings.Contains(string(reg), internal) {
			t.Errorf("register_gen.go must exclude internal %s:\n%s", internal, string(reg))
		}
	}

	// App-owned custom templates (Option B: MCP tool catalog + Agent SKILL.md)
	tools := []string{"wiki_list_pages", "wiki_read_page", "wiki_search", "raw_read_source", "raw_get_file", "raw_get_asset"}
	for _, rel := range []string{"internal/server/mcp_tools_gen.go", "gen/agent/SKILL.md"} {
		raw, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing custom template output %s: %v", rel, err)
		}
		body := string(raw)
		for _, tool := range tools {
			if !strings.Contains(body, tool) {
				t.Errorf("%s missing tool %q", rel, tool)
			}
		}
	}

	// Pure-Go Markdown PRD export
	prdPath := filepath.Join(tmp, "wiki-prd.md")
	if out, err := runBin(tmp, sfBin, "docs", "export", "--dir", srcExample, "--out", prdPath); err != nil {
		t.Fatalf("wiki sf docs export failed: %v\n%s", err, out)
	}
	prdRaw, err := os.ReadFile(prdPath)
	if err != nil {
		t.Fatal(err)
	}
	prd := string(prdRaw)
	for _, want := range []string{"erDiagram", "sequenceDiagram", "按角色与权限透视", "ACC-01", "ACC-07", "模块一：空间隔离与权限"} {
		if !strings.Contains(prd, want) {
			t.Errorf("wiki-prd.md missing %q", want)
		}
	}
	pubPath := filepath.Join(tmp, "public.md")
	mustRunSF(t, tmp, sfBin, "docs", "export", "--dir", srcExample, "--public", "--out", pubPath)
	public, err := os.ReadFile(pubPath)
	if err != nil {
		t.Fatal(err)
	}
	checkExportCoverage(t, outDir, prd, string(public))
	if count := strings.Count(prd, "| `atomic` | 是 |"); count != 6 {
		t.Errorf("wiki-prd.md identified %d whole-RPC transaction bindings, want 6", count)
	}
	for _, meaning := range []string{"unresolved means", "obsolete removes", "certain requires joint evidence", "unavailable lacks"} {
		if !strings.Contains(prd, meaning) || !bytes.Contains(public, []byte(meaning)) {
			t.Errorf("missing field semantics %q from a Wiki export", meaning)
		}
	}
	for _, private := range []string{"RecordAudit", "CheckPermissionDelivery", "go-streams", "Proto.Actor", "LiteRT-LM", "stateless", "TransactionEffects", "refresh-to-compiler", "wiki-published-audit", "compiler.v1.CompilerService needs application routing"} {
		if !strings.Contains(prd, private) || bytes.Contains(public, []byte(private)) {
			t.Errorf("expected %s only in the internal export", private)
		}
	}

	// Full & public Astro Starlight builds
	fullDocs := filepath.Join(tmp, "wiki-docs")
	if out, err := runBin(tmp, sfBin, "docs", "build", "--dir", srcExample, "--out", fullDocs); err != nil {
		t.Fatalf("wiki sf docs build failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(fullDocs, "index.html")); err != nil {
		t.Fatalf("missing wiki-docs/index.html: %v", err)
	}

	pubDocs := filepath.Join(tmp, "wiki-public")
	if out, err := runBin(tmp, sfBin, "docs", "build", "--dir", srcExample, "--public", "--out", pubDocs); err != nil {
		t.Fatalf("wiki sf docs build --public failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(pubDocs, "index.html")); err != nil {
		t.Fatalf("missing wiki-public/index.html: %v", err)
	}
	err = filepath.WalkDir(pubDocs, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return walkErr
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, internal := range []string{"AuditService", "CompilerService", "EmbeddingIndexService"} {
			if strings.Contains(string(b), internal) {
				t.Errorf("public docs %s leaked internal service %s", p, internal)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Compare both independently built documents with the application's published
// contract. A new method or model must be covered without maintaining a list.
func checkExportCoverage(t *testing.T, app string, editions ...string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(app, "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths      map[string]map[string]any
		Components struct{ Schemas map[string]any }
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	var operations []string
	for _, path := range spec.Paths {
		for _, value := range path {
			op, _ := value.(map[string]any)
			if id, _ := op["operationId"].(string); id != "" {
				operations = append(operations, id)
			}
		}
	}
	if len(operations) == 0 || len(spec.Components.Schemas) == 0 {
		t.Fatal("empty OpenAPI comparison")
	}
	for i, doc := range editions {
		for _, id := range operations {
			if !strings.Contains(doc, "\n操作：`"+id+"`\n") {
				t.Errorf("export %d missing operation %q", i, id)
			}
		}
		for model := range spec.Components.Schemas {
			if !strings.Contains(doc, "\n## "+model+"\n") {
				t.Errorf("export %d missing model %q", i, model)
			}
		}
	}
	t.Logf("%d exports checked against %d operations and %d schemas", len(editions), len(operations), len(spec.Components.Schemas))
}

func TestQualityCheckDetectsInjectedDefects(t *testing.T) {
	sfBin := buildTestSF(t)
	projDir := filepath.Join(t.TempDir(), "qcheck")
	if err := cli.NewWithOptions(cli.NewOptions{TargetDir: projDir, Resource: "item"}); err != nil {
		t.Fatal(err)
	}
	// Start from a buildable project. Missing generated imports would
	// otherwise trigger a type-check failure unrelated to the fixture.
	mustRunSF(t, projDir, sfBin, "generate")

	// 1. Inject >80-line function -> must fail via golangci-lint (funlen)
	if _, err := exec.LookPath("golangci-lint"); err != nil {
		t.Skip("requires golangci-lint")
	}
	var sb strings.Builder
	sb.WriteString("package biz\n\nfunc TooLong(x int) int {\n")
	for i := 0; i < 85; i++ {
		sb.WriteString("\tx++\n")
	}
	sb.WriteString("\treturn x\n}\n")
	badFile := filepath.Join(projDir, "internal/biz/bad_quality.go")
	if err := os.WriteFile(badFile, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runBin(projDir, sfBin, "quality", "check", "--full")
	if err == nil || !strings.Contains(out, "funlen") {
		t.Fatalf("expected complexity failure, err=%v\n%s", err, out)
	}

	// 2. Inject fake GitHub token -> must fail via gitleaks when installed
	if _, err := exec.LookPath("gitleaks"); err == nil {
		// Deliberately synthetic. Repeating a single character does not
		// exercise scanners which use an entropy threshold.
		secret := "ghp_" + strings.Repeat("aoB1CJ2diF3H", 3)
		secretSrc := "package biz\n\nconst SyntheticToken = \"" + secret + "\"\n"
		if err := os.WriteFile(badFile, []byte(secretSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err = runBin(projDir, sfBin, "quality", "check", "--full")
		if err == nil || !strings.Contains(out, "[FAIL] gitleaks") {
			t.Fatalf("expected secret-scan failure, err=%v\n%s", err, out)
		}
	}
}

func TestAddCommandArguments(t *testing.T) {
	for _, tc := range []struct {
		args    string
		wantErr bool
	}{
		{"add", false},
		{"add --help", false},
		{"add unknown", true},
		{"add unknown thing", true},
	} {
		t.Run(tc.args, func(t *testing.T) {
			cmd := cli.NewRootCommand()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetArgs(strings.Fields(tc.args))
			err := cmd.Execute()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Execute() error = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && !strings.Contains(out.String(), "Available Commands:") {
				t.Fatalf("expected add help, got %q", out.String())
			}
		})
	}
}
