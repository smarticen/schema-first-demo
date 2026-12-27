package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/cli"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

func buildTestSF(t *testing.T) string {
	t.Helper()
	sfBin := filepath.Join(t.TempDir(), "sf.exe")
	build := exec.Command("go", "build", "-o", sfBin, "../../cmd/sf")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build sf binary: %v\n%s", err, string(out))
	}
	return sfBin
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
	if out, err := runBin(filepath.Dir(projDir), sfBin, "new", projDir, "--name", "demo", "--module", "example.com/demo", "--db", "sqlite"); err != nil {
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
	sfOptPB, err := os.ReadFile(filepath.Join(projDir, "api/sf/v1/options.pb.go"))
	if err != nil {
		t.Fatalf("expected project-local api/sf/v1/options.pb.go: %v", err)
	}
	if strings.Contains(string(sfOptPB), "schema-first-demo") {
		t.Fatal("api/sf/v1/options.pb.go must not reference schema-first-demo")
	}
	todoPB, err := os.ReadFile(filepath.Join(projDir, "api/todo/v1/todo.pb.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(todoPB), "schema-first-demo") || strings.Contains(string(todoPB), `"sf/v1"`) {
		t.Fatalf("todo.pb.go must not reference schema-first-demo or bare sf/v1")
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
	bizTmplPath := filepath.Join(projDir, ".sf/templates/biz.go.tmpl")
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
	if out, err := runBin(projDir, sfBin, "add", "resource", "article", "--fields", "title:string,body:string,published:bool,views:int64"); err != nil {
		t.Fatalf("sf add resource failed: %v\n%s", err, out)
	}
	migration := filepath.Join(projDir, "internal/data/sql/migrations/002_create_articles.sql")
	if err := os.WriteFile(migration, []byte(`CREATE TABLE articles (
 id TEXT PRIMARY KEY, title TEXT NOT NULL, body TEXT NOT NULL,
 published INTEGER NOT NULL, views BIGINT NOT NULL, status INTEGER NOT NULL,
 created_at TEXT NOT NULL, updated_at TEXT NOT NULL);`), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := runBin(projDir, sfBin, "migrate", "hash"); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	if out, err := runBin(projDir, sfBin, "generate"); err != nil {
		t.Fatalf("sf generate after add resource failed: %v\n%s", err, out)
	}

	for _, rel := range []string{
		"api/todo/v1/todo_policy.pb.go",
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
	if err != nil || !strings.Contains(string(matrix), "ArticleService") || !strings.Contains(string(matrix), "TodoService") {
		t.Fatalf("unexpected API_MATRIX.md: err=%v body=%s", err, string(matrix))
	}

	regBytes, err := os.ReadFile(filepath.Join(projDir, "internal/server/register_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	reg := string(regBytes)
	if !strings.Contains(reg, "TodoService") || !strings.Contains(reg, "ArticleService") || !strings.Contains(reg, "NewArticleServiceMiddleware") {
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
	if out, err := runBin(projDir, sfBin, "verify"); err != nil {
		t.Fatalf("custom layout sf verify failed: %v\n%s", err, out)
	}
}

func TestLintDetectsLayerViolation(t *testing.T) {
	projDir := filepath.Join(t.TempDir(), "layered")
	if err := cli.New(projDir, "layered", "example.com/layered", "sqlite"); err != nil {
		t.Fatalf("cli.New failed: %v", err)
	}
	badFile := filepath.Join(projDir, "internal/service/violation.go")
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
	if err := cli.New(projDir, "topo", "example.com/topo", "sqlite"); err != nil {
		t.Fatalf("cli.New failed: %v", err)
	}
	todoProto := filepath.Join(projDir, "proto/api/todo/v1/todo.proto")
	raw, err := os.ReadFile(todoProto)
	if err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(raw), `depends_on: ["db:todos"]`, `depends_on: ["db:todos", "ghost.v1.GhostService", "todo.v1.TodoService"]`, 1)
	if bad == string(raw) {
		t.Fatal("failed to inject bad depends_on into todo.proto")
	}
	if err := os.WriteFile(todoProto, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	err = cli.Lint(projDir, false)
	if err == nil {
		t.Fatal("expected cli.Lint to fail on unknown dep and cycle")
	}
	if !strings.Contains(err.Error(), "UNKNOWN_SERVICE_DEP") || !strings.Contains(err.Error(), "DEPENDENCY_CYCLE") {
		t.Fatalf("unexpected topology lint error: %v", err)
	}
}

func listFilesRel(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == filepath.Join(root, "out") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("list files under %s: %v", root, err)
	}
	return files
}

func TestSchemaOnlyExampleGenerateAndVerify(t *testing.T) {
	sfBin := buildTestSF(t)
	srcExample, err := filepath.Abs("../../examples/todo")
	if err != nil {
		t.Fatal(err)
	}
	before := listFilesRel(t, srcExample)
	expected := map[string]bool{
		"Taskfile.yml": true, ".gitignore": true, ".gitattributes": true,
		"web/index.html":                                       true,
		"schema/sql/queries/todo.sql":                          true,
		"schema/sql/migrations/20261223122455_sync_schema.sql": true,
		"schema/sql/migrations/atlas.sum":                      true,
		"README.md":                                            true,
		"sf.yaml":                                              true,
		"proto/api/todo/v1/todo.proto":                         true,
		"proto/api/todo/v1/error_reason.proto":                 true,
		"proto/api/audit/v1/audit.proto":                       true,
		"proto/conf/conf.proto":                                true,
	}
	for _, f := range before {
		if strings.HasPrefix(f, "schema/sql/migrations/") && strings.HasSuffix(f, ".sql") {
			expected[f] = true
		}
	}
	if len(before) != len(expected) {
		t.Fatalf("unexpected Todo source tree, got: %v", before)
	}
	for _, f := range before {
		if !expected[f] {
			t.Fatalf("unexpected file in examples/todo: %s", f)
		}
	}

	// Run as an installed CLI consumer, outside the framework checkout.
	standalone := filepath.Join(t.TempDir(), "todo")
	for _, rel := range before {
		data, err := os.ReadFile(filepath.Join(srcExample, rel))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(standalone, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := runBin(standalone, sfBin, "generate"); err != nil {
		t.Fatalf("standalone generate: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(standalone, "out/todo/cmd/server/wire_gen.go")); err != nil {
		t.Fatal(err)
	}
	// Lint directly from the project directory.
	if out, err := runBin(srcExample, sfBin, "lint"); err != nil {
		t.Fatalf("schema-only sf lint failed: %v\n%s", err, out)
	}

	// 2. Verify into explicit --out dir and inspect generated artifacts
	outDir := filepath.Join(t.TempDir(), "todo-app")
	if out, err := runBin(filepath.Dir(srcExample), sfBin, "verify", "--dir", srcExample, "--out", outDir); err != nil {
		t.Fatalf("schema-only sf verify --out failed: %v\n%s", err, out)
	}

	spec, err := os.ReadFile(filepath.Join(outDir, "openapi.yaml"))
	if err != nil || !strings.Contains(string(spec), "/v1/todos/list:") {
		t.Fatalf("missing Todo OpenAPI routes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "cmd", "docs")); !os.IsNotExist(err) {
		t.Fatal("default application includes documentation service")
	}
	docs := filepath.Join(standalone, "out/todo-docs")
	if out, err := runBin(standalone, sfBin, "docs", "build"); err != nil {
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
	for src, dst := range map[string]string{
		"web/index.html":                  "internal/server/index.html",
		"schema/sql/migrations/atlas.sum": "internal/data/sql/migrations/atlas.sum",
		"schema/sql/queries/todo.sql":     "internal/data/sql/queries/todo.sql",
	} {
		want, err := os.ReadFile(filepath.Join(srcExample, src))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(outDir, dst))
		if err != nil || string(got) != string(want) {
			t.Fatalf("source mismatch for %s: %v", dst, err)
		}
	}
	for _, file := range []string{"schema.sql", "schema.json"} {
		raw, err := os.ReadFile(filepath.Join(outDir, "internal/data/sql/snapshot", file))
		if err != nil || !strings.Contains(string(raw), "idx_todos_active_created") || strings.Contains(string(raw), "atlas_schema_revisions") {
			t.Fatalf("invalid %s snapshot: %v", file, err)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "internal/data/sql/schema")); !os.IsNotExist(err) {
		t.Fatal("legacy DDL directory should not exist")
	}
	goModBytes, err := os.ReadFile(filepath.Join(outDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(goModBytes), "replace ") || strings.Contains(string(goModBytes), "schema-first-demo") {
		t.Fatalf("generated go.mod must have zero lock-in:\n%s", string(goModBytes))
	}

	// Internal module AuditService must be injected into TodoUsecase and excluded from server registrar
	bizTodo, err := os.ReadFile(filepath.Join(outDir, "internal/biz/todo.go"))
	if err != nil || !strings.Contains(string(bizTodo), "audit *AuditUsecase") {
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

	// 3. Verify without --out (ephemeral workspace)
	if out, err := runBin(srcExample, sfBin, "verify"); err != nil {
		t.Fatalf("schema-only ephemeral sf verify failed: %v\n%s", err, out)
	}

	// 4. Confirm examples/todo was NEVER modified on disk
	after := listFilesRel(t, srcExample)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("examples/todo was mutated on disk!\nbefore: %v\nafter:  %v", before, after)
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
	srcExample, err := filepath.Abs(filepath.Join("..", "..", "examples", "wiki"))
	if err != nil {
		t.Fatal(err)
	}
	before := listFilesRel(t, srcExample)

	if out, err := runBin(srcExample, sfBin, "lint"); err != nil {
		t.Fatalf("wiki sf lint failed: %v\n%s", err, out)
	}

	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "wiki-app")
	if out, err := runBin(tmp, sfBin, "verify", "--dir", srcExample, "--out", outDir); err != nil {
		t.Fatalf("wiki sf verify --out failed: %v\n%s", err, out)
	}

	// Zero custom runtime lock-in
	goModBytes, err := os.ReadFile(filepath.Join(outDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(goModBytes), "replace ") || strings.Contains(string(goModBytes), "schema-first-demo") {
		t.Fatalf("generated wiki go.mod must have zero lock-in:\n%s", string(goModBytes))
	}

	// Internal services must stay out of server registrar
	reg, err := os.ReadFile(filepath.Join(outDir, "internal/server/register_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, internal := range []string{"AuditService", "CompilerService"} {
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
		for _, internal := range []string{"AuditService", "CompilerService"} {
			if strings.Contains(string(b), internal) {
				t.Errorf("public docs %s leaked internal service %s", p, internal)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Confirm examples/wiki remains untouched pure schema-only
	after := listFilesRel(t, srcExample)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("examples/wiki was mutated on disk!\nbefore: %v\nafter:  %v", before, after)
	}
}

func TestQualityCheckDetectsInjectedDefects(t *testing.T) {
	sfBin := buildTestSF(t)
	projDir := filepath.Join(t.TempDir(), "qcheck")
	if err := cli.New(projDir, "qcheck", "example.com/qcheck", "sqlite"); err != nil {
		t.Fatalf("cli.New failed: %v", err)
	}
	// Start from a buildable project. Missing generated imports would
	// otherwise trigger a type-check failure unrelated to the fixture.
	mustRunSF(t, projDir, sfBin, "generate")

	// 1. Inject >80-line function -> must fail via golangci-lint or the zero-dependency fallback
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
	if err == nil || (!strings.Contains(out, "funlen") && !strings.Contains(out, "[FAIL] go-complexity")) {
		t.Fatalf("expected complexity failure, err=%v\n%s", err, out)
	}

	// 2. Inject fake GitHub token -> must fail via gitleaks or the zero-dependency fallback
	// Deliberately synthetic. Repeating a single character does not
	// exercise scanners which use an entropy threshold.
	secret := "ghp_" + strings.Repeat("aoB1CJ2diF3H", 3)
	secretSrc := "package biz\n\nconst SyntheticToken = \"" + secret + "\"\n"
	if err := os.WriteFile(badFile, []byte(secretSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = runBin(projDir, sfBin, "quality", "check", "--full")
	if err == nil || (!strings.Contains(out, "[FAIL] gitleaks") && !strings.Contains(out, "[FAIL] builtin-secrets")) {
		t.Fatalf("expected secret-scan failure, err=%v\n%s", err, out)
	}
}
