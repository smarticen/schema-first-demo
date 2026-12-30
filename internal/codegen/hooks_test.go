package codegen

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"
)

func syntheticArticleFDSWithoutUpdateMask() *descriptorpb.FileDescriptorSet {
	files := syntheticArticleFDS()
	file := files.File[len(files.File)-1]
	for _, msg := range file.MessageType {
		if msg.GetName() != "UpdateArticleRequest" {
			continue
		}
		var kept []*descriptorpb.FieldDescriptorProto
		for _, field := range msg.Field {
			if field.GetName() == "update_mask" {
				continue
			}
			kept = append(kept, field)
		}
		msg.Field = kept
	}
	return files
}

func assertValidGo(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	if _, err := parser.ParseFile(fset, path, raw, parser.AllErrors); err != nil {
		t.Fatalf("%s is not valid Go: %v\n%s", path, err, raw)
	}
	return string(raw)
}

func assertOrder(t *testing.T, src, label string, seq ...string) {
	t.Helper()
	rest := src
	for _, want := range seq {
		idx := strings.Index(rest, want)
		if idx < 0 {
			t.Fatalf("%s missing %q in:\n%s", label, want, src)
		}
		rest = rest[idx+len(want):]
	}
}

func TestCRUDHooksGeneration(t *testing.T) {
	cases := []struct {
		name      string
		masked    bool
		hooks     []string
		wantPort  []string
		wantOrder []string
		forbid    []string
	}{
		{
			name:   "all hooks masked update",
			masked: true,
			hooks: []string{
				"BeforeCreateArticle",
				"AfterCreateArticle",
				"BeforeGetArticle",
				"AfterGetArticle",
				"BeforeListArticles",
				"AfterListArticles",
				"BeforeUpdateArticle",
				"AfterUpdateArticle",
				"BeforeDeleteArticle",
				"AfterDeleteArticle",
			},
			wantPort: []string{
				"BeforeCreateArticle(context.Context, *Article) error",
				"AfterCreateArticle(context.Context, *Article) error",
				"BeforeGetArticle(context.Context, uuid.UUID) (context.Context, error)",
				"AfterGetArticle(context.Context, *Article) error",
				"BeforeListArticles(context.Context, *ListOptions) (context.Context, error)",
				"AfterListArticles(context.Context, []*Article) error",
				"BeforeUpdateArticle(context.Context, *Article) error",
				"AfterUpdateArticle(context.Context, *Article) error",
				"BeforeDeleteArticle(context.Context, uuid.UUID) (context.Context, error)",
				"AfterDeleteArticle(context.Context, uuid.UUID) error",
			},
			wantOrder: []string{
				"in := convertArticle(",
				"err := inResourceTx(ctx, s.uc, func(ctx context.Context) error {",
				"if err := s.app.BeforeCreateArticle(ctx, in); err != nil",
				"item, err = s.uc.CreateArticle(ctx, in)",
				"if err := s.app.AfterCreateArticle(ctx, item); err != nil",
				"return convertArticleReply(item), nil",
				"err = inResourceTx(ctx, s.uc, func(ctx context.Context) error {",
				"ctx, err = s.app.BeforeGetArticle(ctx, id)",
				"item, err = s.uc.GetArticle(ctx, id)",
				"if err := s.app.AfterGetArticle(ctx, item); err != nil",
				"err = inResourceTx(ctx, s.uc, func(ctx context.Context) error {",
				"listOpts := biz.ListOptions{Limit: defaultArticlePageSize}",
				"ctx, err = s.app.BeforeListArticles(ctx, &listOpts)",
				"items, err = s.uc.ListArticles(ctx, callOpts...)",
				"if err := s.app.AfterListArticles(ctx, items); err != nil",
				"apply := func(ctx context.Context) error {",
				"next := convertArticle(current)",
				"if err := s.app.BeforeUpdateArticle(ctx, next); err != nil",
				"item, err = s.uc.UpdateArticle(ctx, next)",
				"if err := s.app.AfterUpdateArticle(ctx, item); err != nil",
				"tx.WithArticleUpdate(ctx, apply)",
				"err = inResourceTx(ctx, s.uc, func(ctx context.Context) error {",
				"ctx, err = s.app.BeforeDeleteArticle(ctx, id)",
				"if err := s.uc.DeleteArticle(ctx, id); err != nil",
				"if err := s.app.AfterDeleteArticle(ctx, id); err != nil",
			},
		},
		{
			name:   "all hooks non-masked update",
			masked: false,
			hooks: []string{
				"BeforeCreateArticle",
				"AfterCreateArticle",
				"BeforeUpdateArticle",
				"AfterUpdateArticle",
				"BeforeDeleteArticle",
				"AfterDeleteArticle",
			},
			wantPort: []string{
				"BeforeCreateArticle(context.Context, *Article) error",
				"AfterCreateArticle(context.Context, *Article) error",
				"BeforeUpdateArticle(context.Context, *Article) error",
				"AfterUpdateArticle(context.Context, *Article) error",
				"BeforeDeleteArticle(context.Context, uuid.UUID) (context.Context, error)",
				"AfterDeleteArticle(context.Context, uuid.UUID) error",
			},
			wantOrder: []string{
				"in := convertArticle(",
				"err := inResourceTx(ctx, s.uc, func(ctx context.Context) error {",
				"if err := s.app.BeforeCreateArticle(ctx, in); err != nil",
				"item, err = s.uc.CreateArticle(ctx, in)",
				"if err := s.app.AfterCreateArticle(ctx, item); err != nil",
				"in := convertArticle(",
				"err := inResourceTx(ctx, s.uc, func(ctx context.Context) error {",
				"if err := s.app.BeforeUpdateArticle(ctx, in); err != nil",
				"item, err = s.uc.UpdateArticle(ctx, in)",
				"if err := s.app.AfterUpdateArticle(ctx, item); err != nil",
				"err = inResourceTx(ctx, s.uc, func(ctx context.Context) error {",
				"ctx, err = s.app.BeforeDeleteArticle(ctx, id)",
				"if err := s.uc.DeleteArticle(ctx, id); err != nil",
				"if err := s.app.AfterDeleteArticle(ctx, id); err != nil",
			},
			forbid: []string{"apply := func"},
		},
		{
			name:   "partial hooks masked update",
			masked: true,
			hooks:  []string{"AfterCreateArticle", "AfterGetArticle", "BeforeListArticles", "BeforeUpdateArticle", "AfterDeleteArticle"},
			wantPort: []string{
				"AfterCreateArticle(context.Context, *Article) error",
				"AfterGetArticle(context.Context, *Article) error",
				"BeforeListArticles(context.Context, *ListOptions) (context.Context, error)",
				"BeforeUpdateArticle(context.Context, *Article) error",
				"AfterDeleteArticle(context.Context, uuid.UUID) error",
			},
			wantOrder: []string{
				"in := convertArticle(",
				"item, err = s.uc.CreateArticle(ctx, in)",
				"if err := s.app.AfterCreateArticle(ctx, item); err != nil",
				"item, err = s.uc.GetArticle(ctx, id)",
				"if err := s.app.AfterGetArticle(ctx, item); err != nil",
				"ctx, err = s.app.BeforeListArticles(ctx, &listOpts)",
				"items, err = s.uc.ListArticles(ctx, callOpts...)",
				"next := convertArticle(current)",
				"if err := s.app.BeforeUpdateArticle(ctx, next); err != nil",
				"item, err = s.uc.UpdateArticle(ctx, next)",
				"if err := s.uc.DeleteArticle(ctx, id); err != nil",
				"if err := s.app.AfterDeleteArticle(ctx, id); err != nil",
			},
			forbid: []string{"BeforeCreateArticle", "BeforeGetArticle", "AfterListArticles", "AfterUpdateArticle", "BeforeDeleteArticle"},
		},
		{
			name:   "partial hooks non-masked update",
			masked: false,
			hooks:  []string{"BeforeCreateArticle", "AfterUpdateArticle", "BeforeDeleteArticle"},
			wantPort: []string{
				"BeforeCreateArticle(context.Context, *Article) error",
				"AfterUpdateArticle(context.Context, *Article) error",
				"BeforeDeleteArticle(context.Context, uuid.UUID) (context.Context, error)",
			},
			wantOrder: []string{
				"in := convertArticle(",
				"if err := s.app.BeforeCreateArticle(ctx, in); err != nil",
				"item, err = s.uc.CreateArticle(ctx, in)",
				"in := convertArticle(",
				"item, err = s.uc.UpdateArticle(ctx, in)",
				"if err := s.app.AfterUpdateArticle(ctx, item); err != nil",
				"ctx, err = s.app.BeforeDeleteArticle(ctx, id)",
				"if err := s.uc.DeleteArticle(ctx, id); err != nil",
			},
			forbid: []string{"AfterCreateArticle", "BeforeUpdateArticle", "AfterDeleteArticle"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "schema", "bindings")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			cfg := "application: Catalog\nhooks: [" + strings.Join(tc.hooks, ", ") + "]\n"
			if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			fds := syntheticArticleFDS()
			if !tc.masked {
				fds = syntheticArticleFDSWithoutUpdateMask()
			}
			if err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite"}, fds); err != nil {
				t.Fatal(err)
			}
			port := assertValidGo(t, filepath.Join(root, "internal/biz/application_gen.go"))
			for _, want := range tc.wantPort {
				if !strings.Contains(port, want) {
					t.Errorf("application_gen.go missing %q\n%s", want, port)
				}
			}
			bizSrc := assertValidGo(t, filepath.Join(root, "internal/biz/article.go"))
			if !strings.Contains(bizSrc, "func (uc *ArticleUsecase) InTx(ctx context.Context, fn func(context.Context) error) error") {
				t.Errorf("internal/biz/article.go missing InTx method\n%s", bizSrc)
			}
			adapterSrc := assertValidGo(t, filepath.Join(root, "internal/service/adapter_gen.go"))
			if !strings.Contains(adapterSrc, "func inResourceTx(ctx context.Context, uc any, fn func(context.Context) error) error") {
				t.Errorf("internal/service/adapter_gen.go missing inResourceTx helper\n%s", adapterSrc)
			}
			svc := assertValidGo(t, filepath.Join(root, "internal/service/article.go"))
			assertOrder(t, svc, "service/article.go", tc.wantOrder...)
			for _, bad := range tc.forbid {
				if strings.Contains(svc, bad) || strings.Contains(port, bad) {
					t.Errorf("unexpected %q in generated code", bad)
				}
			}
			if strings.Count(svc, "if s.app != nil") != len(tc.hooks) {
				t.Errorf("expected %d s.app != nil guards, got %d\n%s", len(tc.hooks), strings.Count(svc, "if s.app != nil"), svc)
			}
		})
	}
}

func TestCRUDHooksEmptyLeavesServiceClean(t *testing.T) {
	render := func(config string) string {
		t.Helper()
		root := t.TempDir()
		dir := filepath.Join(root, "schema", "bindings")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite"}, syntheticArticleFDS()); err != nil {
			t.Fatal(err)
		}
		return assertValidGo(t, filepath.Join(root, "internal/service/article.go"))
	}
	omitted := render("application: Catalog\n")
	empty := render("application: Catalog\nhooks: []\n")
	if omitted != empty {
		t.Fatalf("empty hooks changed generated service output")
	}
	for _, bad := range []string{"BeforeCreate", "AfterCreate", "BeforeUpdate", "AfterUpdate", "BeforeDelete", "AfterDelete", "s.app != nil"} {
		if strings.Contains(empty, bad) {
			t.Errorf("empty hooks emitted %q in service/article.go", bad)
		}
	}
}

func TestInvalidCRUDHooks(t *testing.T) {
	cases := []struct {
		name   string
		config string
		want   string
	}{
		{
			name:   "duplicate hook",
			config: "application: Catalog\nhooks: [BeforeCreateArticle, BeforeCreateArticle]\n",
			want:   "duplicate CRUD hook",
		},
		{
			name:   "unknown hook",
			config: "application: Catalog\nhooks: [BeforeCreateMissing]\n",
			want:   "unknown CRUD hook",
		},
		{
			name:   "hook collides with principal",
			config: "application: Catalog\nhooks: [BeforeCreateArticle]\nprincipal: BeforeCreateArticle\n",
			want:   `duplicate application method "BeforeCreateArticle"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "schema", "bindings"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "schema", "bindings/app.yaml"), []byte(tc.config), 0o644); err != nil {
				t.Fatal(err)
			}
			err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite"}, syntheticArticleFDS())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
			if _, statErr := os.Stat(filepath.Join(root, "internal")); !os.IsNotExist(statErr) {
				t.Fatalf("invalid hooks emitted files under internal/")
			}
		})
	}
}

func TestRenderCustomPresets(t *testing.T) {
	model := &ProjectModel{
		GoModule: "example.com/catalog",
		Services: []*ServiceModel{{
			FullName: "catalog.v1.CatalogService",
			GoName:   "CatalogService",
			Slug:     "catalog",
			Methods: []*MethodModel{{
				GoName:     "GetItem",
				HTTPMethod: "GET",
				HTTPPath:   "/v1/items/{id}",
				Meta:       map[string]string{"mcp_tool": "catalog_get_item"},
			}},
		}},
	}
	root := t.TempDir()
	err := model.RenderCustom(root, []CustomTemplate{
		{Name: "mcp", Preset: "mcp", Out: "internal/server"},
		{Name: "skill", Preset: "agent-skill", Out: "gen/agent"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mcpBytes, err := os.ReadFile(filepath.Join(root, "internal/server/mcp_tools_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mcpBytes), `"catalog_get_item"`) || !strings.Contains(string(mcpBytes), "func MCPTools()") {
		t.Fatalf("unexpected mcp preset output:\n%s", mcpBytes)
	}
	skillBytes, err := os.ReadFile(filepath.Join(root, "gen/agent/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(skillBytes), "`catalog_get_item`") {
		t.Fatalf("unexpected agent-skill preset output:\n%s", skillBytes)
	}
	if err := model.RenderCustom(root, []CustomTemplate{{Name: "both", TemplateDir: "x", Preset: "mcp", Out: "y"}}); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("expected conflict error, got %v", err)
	}
}
