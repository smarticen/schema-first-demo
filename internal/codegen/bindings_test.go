package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestApplicationBindings(test *testing.T) {
	root := test.TempDir()
	dir := filepath.Join(root, "schema", "bindings")
	if err := os.MkdirAll(dir, 0755); err != nil {
		test.Fatal(err)
	}
	configuration := `application: Catalog
principal: Principal
downloads: /documents
download_auth: CheckDocument
download_guard: CheckPart
http_handlers: {Events: /events/}
hooks: [BeforeCreateArticle, AfterGetArticle, BeforeListArticles, BeforeUpdateArticle, BeforeDeleteArticle]
sqlc: true
`
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(configuration), 0644); err != nil {
		test.Fatal(err)
	}
	files := syntheticArticleFDS()
	service := files.File[len(files.File)-1].Service[0]
	service.Method = append(service.Method, &descriptorpb.MethodDescriptorProto{Name: proto.String("Preview"), InputType: proto.String(".article.v1.GetArticleRequest"), OutputType: proto.String(".article.v1.Article")})
	options := Options{GoModule: "example.com/demo", DB: "sqlite"}
	if err := Generate(root, options, files); err != nil {
		test.Fatal(err)
	}
	check := func(path string, expected ...string) string {
		test.Helper()
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			test.Fatal(err)
		}
		for _, want := range append(expected, "DO NOT EDIT") {
			if !strings.Contains(string(raw), want) {
				test.Errorf("%s missing %q", path, want)
			}
		}
		return string(raw)
	}
	check("internal/service/article_rpc_gen.go", "s.app.Preview")
	check("internal/biz/statements_gen.go", "Q(context.Context) db.Querier")
	check("internal/biz/contracts/article/types_gen.go", "type GetArticleRequest struct")
	check("cmd/server/wire.go", "biz.ProvideApplication")
	check("internal/biz/application_gen.go", "type ArticleActions interface {\n\tTransaction")
	check("internal/biz/provider_gen.go", "wire.Bind(new(ArticleActions), new(*ArticleUsecase))")
	const port = "internal/biz/application_gen.go"
	check(port, "type Catalog interface", "Events() http.Handler", `const EventsPrefix = "/events/"`,
		"BeforeCreateArticle(context.Context, *Article) error",
		"AfterGetArticle(context.Context, *Article) error",
		"BeforeListArticles(context.Context, *ListOptions) (context.Context, error)",
		"BeforeUpdateArticle(context.Context, *Article) error",
		"BeforeDeleteArticle(context.Context, uuid.UUID) (context.Context, error)",
		"CheckPart(context.Context, url.Values) error",
		"CheckDocument(context.Context, url.Values, string, string) (context.Context, error)",
		"Preview(context.Context, *article.GetArticleRequest) (*article.Article, error)",
		"Principal(context.Context) (string, []string, []string, []string, error)")
	handlers := check("internal/service/article.go", "app biz.Catalog", "s.uc.InTx(ctx,", "s.app.BeforeCreateArticle", "s.app.AfterGetArticle", "s.app.BeforeListArticles", "s.app.BeforeUpdateArticle", "s.app.BeforeDeleteArticle")
	if strings.Contains(handlers, "*biz.Catalog") || strings.Contains(handlers, "selectAction") || strings.Contains(handlers, "selectDelete") {
		test.Fatal("service must depend on the application interface and use hooks instead of overrides")
	}
	hooks := check("internal/server/hooks.go", "work.CheckPart(ctx, query)", "writer = &checkedDownload", "func (d *checkedDownload) Write(", "srv.HandlePrefix(biz.EventsPrefix, work.Events())", "work biz.Catalog", "work.Principal(ctx)", "errors.Forbidden")
	if guard, read := strings.Index(hooks, "work.CheckDocument("), strings.Index(hooks, "work.Download(ctx,"); guard < 0 || guard >= read || !strings.Contains(hooks, `request.Header.Get("Authorization")`) {
		test.Fatal("downloads must check authorization before reading content")
	}
	if strings.Contains(hooks, "func access(") || strings.Contains(hooks, "biz.Denied") || strings.Contains(hooks, "protobuf/proto") {
		test.Fatal("principal-only bindings included middleware dependencies")
	}

	// Changing the RPC shape must update the adapter, never the usecase.
	bizPath := filepath.Join(root, "internal/biz/article.go")
	custom := []byte("package biz\n// app-owned implementation\n")
	if err := os.WriteFile(bizPath, custom, 0644); err != nil {
		test.Fatal(err)
	}
	preview := service.Method[len(service.Method)-1]
	preview.ServerStreaming = proto.Bool(true)
	if err := Generate(root, options, files); err != nil {
		test.Fatal(err)
	}
	adapter := filepath.Join(root, "internal/service/article_rpc_gen.go")
	if raw, err := os.ReadFile(adapter); err != nil || !strings.Contains(string(raw), "stream.Send(") {
		test.Fatalf("stream conversion missing: %v", err)
	}
	check(port, "Preview(context.Context, *article.GetArticleRequest, func(*article.Article) error) error")
	service.Method = service.Method[:len(service.Method)-1]
	if err := Generate(root, options, files); err != nil {
		test.Fatal(err)
	}
	if _, err := os.Stat(adapter); !os.IsNotExist(err) {
		test.Fatal("obsolete stream adapter retained")
	}
	if _, err := os.Stat(filepath.Join(root, "internal/biz/contracts/article/types_gen.go")); !os.IsNotExist(err) || strings.Contains(check(port), "Preview") {
		test.Fatal("obsolete application contract retained")
	}
	if raw, err := os.ReadFile(bizPath); err != nil || string(raw) != string(custom) {
		test.Fatal("business implementation changed")
	}
	servicePath := filepath.Join(root, "internal/service/article.go")
	if err := os.WriteFile(servicePath, []byte("package service\n"), 0644); err != nil {
		test.Fatal(err)
	}
	if err := Generate(root, options, files); err == nil {
		test.Fatal("expected ownership conflict")
	}
	if raw, err := os.ReadFile(servicePath); err != nil || string(raw) != "package service\n" {
		test.Fatal("hand-written service replaced")
	}
}

func TestResponseGuard(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "schema", "bindings")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	config := "application: Catalog\nmiddleware: Access\nresponse_guard: Recheck\n"
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite"}, syntheticArticleFDS()); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(root, "internal/server/hooks.go"))
	if err != nil {
		t.Fatal(err)
	}
	remainder := string(src)
	for _, call := range []string{"app.Access(ctx,", "reply, err := next(ctx, input)", "return nil, err", "app.Recheck(ctx, msg.ProtoReflect())", "return nil, err", "return reply, nil"} {
		var ok bool
		_, remainder, ok = strings.Cut(remainder, call)
		if !ok {
			t.Fatalf("missing or misplaced %q in access middleware\n%s", call, src)
		}
	}
}

func TestInvalidApplicationBindings(t *testing.T) {
	for config, want := range map[string]string{
		"application: Catalog\nqueries: {Count: SELECT 1}":                                      "field queries not found",
		"application: Catalog\nsqlc: true\nqueries: {Count: SELECT 1}":                          "field queries not found",
		"application: Catalog\nscopes: {Article: VisibleArticles}":                              "bindings.scopes requires sqlc: true",
		"application: Catalog\nproviders: [NewIndex]":                                           "field providers not found",
		"application: private":                                                                  "invalid application type",
		"application: Catalog\ncookie: sid":                                                     "requires bindings.middleware",
		"application: Catalog\nresponse_guard: Check":                                           "requires bindings.middleware",
		"application: Catalog\nmiddleware: Check\nresponse_guard: Check":                        "duplicate application method",
		"application: Catalog\ndownloads: /docs\ndownload_guard: Check":                         "requires bindings.download_auth",
		"application: Catalog\ndownloads: /docs\ndownload_auth: Verify\ndownload_guard: Verify": "duplicate application method",
		"application: Catalog\ndownload_auth: Check":                                            "requires bindings.downloads",
		"application: Catalog\ndownloads: /files\ndownload_auth: Download":                      "duplicate application method",
		"application: Catalog\nprincipal: principal":                                            "invalid application method",
		"application: Catalog\nprincipal: Authorize\nmiddleware: Authorize":                     "duplicate application method",
		"application: Catalog\noverrides: [GetArticle]":                                         "field overrides not found",
	} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "schema/bindings"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "schema/bindings/app.yaml"), []byte(config), 0644); err != nil {
			t.Fatal(err)
		}
		if err := Generate(root, Options{GoModule: "example.com/demo"}, syntheticArticleFDS()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("bindings %q: want %q, got %v", config, want, err)
		}
		if _, err := os.Stat(filepath.Join(root, "internal")); !os.IsNotExist(err) {
			t.Errorf("invalid bindings %q emitted files", config)
		}
	}
}

func TestResourceChoiceAndMap(t *testing.T) {
	files := syntheticArticleFDS()
	file := files.File[len(files.File)-1]
	var article *descriptorpb.DescriptorProto
	for _, msg := range file.MessageType {
		if msg.GetName() == "Article" {
			article = msg
		}
	}
	article.OneofDecl = []*descriptorpb.OneofDescriptorProto{{Name: proto.String("payload")}}
	article.NestedType = append(article.NestedType, &descriptorpb.DescriptorProto{Name: proto.String("ScoresEntry"), Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)}, Field: []*descriptorpb.FieldDescriptorProto{
		{Name: proto.String("key"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
		{Name: proto.String("value"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_DOUBLE.Enum()},
	}})
	article.Field = append(article.Field,
		&descriptorpb.FieldDescriptorProto{Name: proto.String("text"), Number: proto.Int32(30), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), OneofIndex: proto.Int32(0)},
		&descriptorpb.FieldDescriptorProto{Name: proto.String("binary"), Number: proto.Int32(31), Type: descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum(), OneofIndex: proto.Int32(0)},
		&descriptorpb.FieldDescriptorProto{Name: proto.String("scores"), Number: proto.Int32(32), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".article.v1.Article.ScoresEntry"), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()})
	root := t.TempDir()
	if err := Generate(root, Options{GoModule: "example.com/demo"}, files); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "internal/service/article.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"payloadWrapper.Payload", "scoresWrapper.Scores", "Payload: in.Payload", "Scores: in.Scores"} {
		if !strings.Contains(string(raw), expected) {
			t.Errorf("missing conversion %s", expected)
		}
	}
}

func TestHandlerMountBoundaries(t *testing.T) {
	for _, input := range []string{"/", "/v1/", "/rpc/feed/", "/downloads/", "/events/", "/events/nested/", "/../src/", "/v2", "/dynamic/{id}/"} {
		b := &Bindings{Downloads: "/downloads", HTTPHandlers: map[string]string{"Events": "/events/", "Updates": input}}
		if err := validateHTTPHandlers(b); err == nil {
			t.Errorf("accepted invalid prefix %q", input)
		}
	}
}

func TestSQLCBindings(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "schema", "bindings")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(extra string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("application: Catalog\nsqlc: true\n"+extra), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, invalid := range []string{"sqlc_alternative: mysql", "scopes: {Article: bad-name}", "scopes: {Article: private}"} {
		write(invalid)
		if _, err := ReadBindings(root); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
	write("scopes: {Article: VisibleArticles}\n")
	b, err := ReadBindings(root)
	if err != nil {
		t.Fatal(err)
	}
	if !b.SQLC {
		t.Fatalf("unexpected bindings %+v", b)
	}
	if err := (&ProjectModel{DB: "none", Bindings: b}).checkBindings(); err == nil {
		t.Fatal("sqlc without a database")
	}
	if err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite"}, syntheticArticleFDS()); err != nil {
		t.Fatal(err)
	}
	for path, fragments := range map[string][]string{
		"internal/biz/statements_gen.go": {"Transaction", "Q(context.Context) db.Querier", "example.com/demo/internal/queries"},
		"internal/biz/provider_gen.go":   {"Statements", "WithVisibleArticles"},
		"cmd/server/wire.go":             {"wire.Bind(new(biz.Statements), new(*data.Data))"},
		"internal/data/article.go":       {"example.com/demo/internal/queries", "id IN (", "db.VisibleArticles", "append(baseArgs, value)"},
	} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range fragments {
			if !strings.Contains(string(raw), fragment) {
				t.Errorf("%s missing %q", path, fragment)
			}
		}
	}
	write("sqlc_alternative: postgres\nscopes: {Article: VisibleArticles}\n")
	if err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite"}, syntheticArticleFDS()); err != nil {
		t.Fatal(err)
	}
	portPath := filepath.Join(root, "internal/biz/statements_gen.go")
	port, err := os.ReadFile(portPath)
	if err != nil || !strings.Contains(string(port), "Conn(context.Context) (db.Querier, func() error, error)") {
		t.Fatalf("missing dialect-specific connection: %s %v", port, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("application: Catalog\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite"}, syntheticArticleFDS()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(portPath); !os.IsNotExist(err) {
		t.Fatalf("statement port retained after disabling sqlc: %v", err)
	}
}

func TestSQLCScopeWithoutSoftDelete(t *testing.T) {
	project := &ProjectModel{GoModule: "example.org/catalog", DB: "postgres", Bindings: &Bindings{
		SQLC: true, Scopes: map[string]string{"Article": "VisibleArticles"},
	}}
	service := &ServiceModel{
		Resource: "Article", ResourcePlural: "Articles", TableName: "articles",
		ScopeField: "tenant_id", ResourceMsg: &MessageModel{},
	}
	repo, err := RenderTemplate("", "go/data.go.tmpl", serviceRenderCtx{project, service, project.DB})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"db.VisibleArticles", "scope.bind(options.ScopeValue)"} {
		if !strings.Contains(string(repo), want) {
			t.Errorf("missing %q", want)
		}
	}
}
