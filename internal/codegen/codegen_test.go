package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func wrapFieldOpt(body []byte) *descriptorpb.FieldOptions {
	var b []byte
	b = protowire.AppendTag(b, sfopts.ExtField, protowire.BytesType)
	b = protowire.AppendBytes(b, body)
	opts := &descriptorpb.FieldOptions{}
	_ = proto.Unmarshal(b, opts)
	return opts
}

func syntheticArticleFDS() *descriptorpb.FileDescriptorSet {
	tsFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("google/protobuf/timestamp.proto"),
		Package: proto.String("google.protobuf"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("google.golang.org/protobuf/types/known/timestamppb"),
		},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Timestamp")}},
	}
	emptyFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("google/protobuf/empty.proto"),
		Package: proto.String("google.protobuf"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("google.golang.org/protobuf/types/known/emptypb"),
		},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Empty")}},
	}
	fmFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("google/protobuf/field_mask.proto"),
		Package: proto.String("google.protobuf"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("google.golang.org/protobuf/types/known/fieldmaskpb"),
		},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("FieldMask")}},
	}

	// slug: unique, immutable, column="article_slug", index=true, filterable=true
	var slugRaw []byte
	slugRaw = protowire.AppendTag(slugRaw, 2, protowire.VarintType)
	slugRaw = protowire.AppendVarint(slugRaw, 1) // filterable
	slugRaw = protowire.AppendTag(slugRaw, 4, protowire.VarintType)
	slugRaw = protowire.AppendVarint(slugRaw, 1) // immutable
	slugRaw = protowire.AppendTag(slugRaw, 5, protowire.BytesType)
	slugRaw = protowire.AppendString(slugRaw, "article_slug") // column
	slugRaw = protowire.AppendTag(slugRaw, 7, protowire.VarintType)
	slugRaw = protowire.AppendVarint(slugRaw, 1) // unique
	slugRaw = protowire.AppendTag(slugRaw, 8, protowire.VarintType)
	slugRaw = protowire.AppendVarint(slugRaw, 1) // index

	errFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("article/v1/error_reason.proto"),
		Package: proto.String("article.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/demo/api/article/v1;v1"),
		},
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("ErrorReason"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("ARTICLE_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("ARTICLE_NOT_FOUND"), Number: proto.Int32(1)},
					{Name: proto.String("ARTICLE_INVALID_ARGUMENT"), Number: proto.Int32(2)},
				},
			},
		},
	}
	// AuditService (internal: true)
	var auditSvcRaw []byte
	auditSvcRaw = protowire.AppendTag(auditSvcRaw, 7, protowire.VarintType)
	auditSvcRaw = protowire.AppendVarint(auditSvcRaw, 1) // internal = true
	var auditSvcWrap []byte
	auditSvcWrap = protowire.AppendTag(auditSvcWrap, sfopts.ExtService, protowire.BytesType)
	auditSvcWrap = protowire.AppendBytes(auditSvcWrap, auditSvcRaw)
	auditSvcOpts := &descriptorpb.ServiceOptions{}
	_ = proto.Unmarshal(auditSvcWrap, auditSvcOpts)

	auditFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("audit/v1/audit.proto"),
		Package: proto.String("audit.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/demo/api/audit/v1;v1"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("RecordRequest")},
			{Name: proto.String("RecordResponse")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("AuditService"),
				Options: auditSvcOpts,
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("Record"), InputType: proto.String(".audit.v1.RecordRequest"), OutputType: proto.String(".audit.v1.RecordResponse")},
				},
			},
		},
	}

	// ArticleService depends_on: ["audit.v1.AuditService", "db:articles"]
	var articleSvcRaw []byte
	articleSvcRaw = protowire.AppendTag(articleSvcRaw, 5, protowire.BytesType)
	articleSvcRaw = protowire.AppendString(articleSvcRaw, "audit.v1.AuditService")
	articleSvcRaw = protowire.AppendTag(articleSvcRaw, 5, protowire.BytesType)
	articleSvcRaw = protowire.AppendString(articleSvcRaw, "db:articles")
	var articleSvcWrap []byte
	articleSvcWrap = protowire.AppendTag(articleSvcWrap, sfopts.ExtService, protowire.BytesType)
	articleSvcWrap = protowire.AppendBytes(articleSvcWrap, articleSvcRaw)
	articleSvcOpts := &descriptorpb.ServiceOptions{}
	_ = proto.Unmarshal(articleSvcWrap, articleSvcOpts)

	articleFile := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("article/v1/article.proto"),
		Package:    proto.String("article.v1"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"google/protobuf/timestamp.proto", "google/protobuf/empty.proto", "google/protobuf/field_mask.proto"},
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/demo/api/article/v1;v1"),
		},
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("ArticleStatus"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("ARTICLE_STATUS_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("ARTICLE_STATUS_ACTIVE"), Number: proto.Int32(1)},
					{Name: proto.String("ARTICLE_STATUS_DELETED"), Number: proto.Int32(2)},
				},
			},
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("Article"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("title"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("slug"), Number: proto.Int32(8), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: wrapFieldOpt(slugRaw)},
					{Name: proto.String("published"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum()},
					{Name: proto.String("views"), Number: proto.Int32(4), Type: descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum()},
					{Name: proto.String("created_at"), Number: proto.Int32(5), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.Timestamp")},
					{Name: proto.String("updated_at"), Number: proto.Int32(6), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.Timestamp")},
					{Name: proto.String("status"), Number: proto.Int32(7), Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".article.v1.ArticleStatus")},
				},
			},
			{
				Name: proto.String("ArticleSet"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("articles"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".article.v1.Article")},
					{Name: proto.String("next_page_token"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("CreateArticleRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("article"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".article.v1.Article")},
				},
			},
			{
				Name: proto.String("GetArticleRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("ListArticlesRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("page_size"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
					{Name: proto.String("page_token"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("filter"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("order_by"), Number: proto.Int32(4), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("UpdateArticleRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("article"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".article.v1.Article")},
					{Name: proto.String("update_mask"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.FieldMask")},
				},
			},
			{
				Name: proto.String("DeleteArticleRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{Name: proto.String("PingRequest")},
			{Name: proto.String("PingResponse")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("ArticleService"),
				Options: articleSvcOpts,
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("CreateArticle"), InputType: proto.String(".article.v1.CreateArticleRequest"), OutputType: proto.String(".article.v1.Article")},
					{Name: proto.String("GetArticle"), InputType: proto.String(".article.v1.GetArticleRequest"), OutputType: proto.String(".article.v1.Article")},
					{Name: proto.String("ListArticles"), InputType: proto.String(".article.v1.ListArticlesRequest"), OutputType: proto.String(".article.v1.ArticleSet")},
					{Name: proto.String("UpdateArticle"), InputType: proto.String(".article.v1.UpdateArticleRequest"), OutputType: proto.String(".article.v1.Article")},
					{Name: proto.String("DeleteArticle"), InputType: proto.String(".article.v1.DeleteArticleRequest"), OutputType: proto.String(".google.protobuf.Empty")},
				},
			},
		},
	}

	return &descriptorpb.FileDescriptorSet{
		File: []*descriptorpb.FileDescriptorProto{tsFile, emptyFile, fmFile, errFile, auditFile, articleFile},
	}
}

func TestGenerateAllLayersFieldOptionsOverridesAndCustomTemplates(t *testing.T) {
	root := t.TempDir()
	fds := syntheticArticleFDS()

	// Template override for biz.go.tmpl
	overrideDir := filepath.Join(root, ".sf", "templates")
	if err := os.MkdirAll(overrideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(overrideDir, "biz.go.tmpl"), []byte("package biz\n// CUSTOM_BIZ_OVERRIDE={{.Service.Resource}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Custom template dir with both project-level & __service__ template
	customDir := filepath.Join(root, "custom-tmpl")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customDir, "MATRIX.md.tmpl"), []byte("Module: {{.GoModule}} Services: {{len .Services}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customDir, "__service___doc.md.tmpl"), []byte("Service: {{.Service.GoName}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := Options{
		GoModule:    "example.com/demo",
		DB:          "sqlite",
		TemplateDir: overrideDir,
		Custom: []CustomTemplate{
			{Name: "docs", TemplateDir: "custom-tmpl", Out: "gen/docs"},
		},
	}

	if err := Generate(root, opts, fds); err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "internal/data/sql/schema")); !os.IsNotExist(err) {
		t.Fatal("codegen must not generate DDL")
	}
	queries, _ := os.ReadFile(filepath.Join(root, "internal/data/sql/queries/article.sql"))
	if strings.Contains(string(queries), "article_slug =") {
		t.Errorf("immutable field article_slug must be excluded from UPDATE query:\n%s", string(queries))
	}

	// Verify override worked
	bizSrc, _ := os.ReadFile(filepath.Join(root, "internal/biz/article.go"))
	if !strings.Contains(string(bizSrc), "CUSTOM_BIZ_OVERRIDE=Article") {
		t.Errorf("expected local template override marker in biz/article.go:\n%s", string(bizSrc))
	}

	// Verify internal module exclusion from service/server while keeping biz Wire DI
	if _, err := os.Stat(filepath.Join(root, "internal/service/audit.go")); !os.IsNotExist(err) {
		t.Errorf("internal module AuditService must not generate internal/service/audit.go")
	}
	bizProv, _ := os.ReadFile(filepath.Join(root, "internal/biz/provider_gen.go"))
	if !strings.Contains(string(bizProv), "NewAuditUsecase") || !strings.Contains(string(bizProv), "NewArticleUsecase") {
		t.Errorf("biz/provider_gen.go must include both AuditUsecase and ArticleUsecase:\n%s", string(bizProv))
	}
	svcProv, _ := os.ReadFile(filepath.Join(root, "internal/service/provider_gen.go"))
	if strings.Contains(string(svcProv), "AuditService") {
		t.Errorf("service/provider_gen.go must exclude internal AuditService:\n%s", string(svcProv))
	}
	regSrc, _ := os.ReadFile(filepath.Join(root, "internal/server/register_gen.go"))
	if strings.Contains(string(regSrc), "AuditService") {
		t.Errorf("server/register_gen.go must exclude internal AuditService:\n%s", string(regSrc))
	}

	// Verify default biz.go.tmpl injects depends_on *AuditUsecase into ArticleUsecase
	defaultBiz, err := RenderTemplate("", "biz.go.tmpl", serviceRenderCtx{
		Project: &ProjectModel{GoModule: "example.com/demo"},
		Service: func() *ServiceModel {
			m, _ := ParseDescriptors(Options{GoModule: "example.com/demo", DB: "sqlite"}, fds)
			for _, s := range m.Services {
				if s.Resource == "Article" {
					return s
				}
			}
			return nil
		}(),
		Dialect: "sqlite",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(defaultBiz), "audit *AuditUsecase") {
		t.Errorf("expected ArticleUsecase to inject audit *AuditUsecase:\n%s", string(defaultBiz))
	}

	// Verify custom template outputs
	matrix, err := os.ReadFile(filepath.Join(root, "gen/docs/MATRIX.md"))
	if err != nil || !strings.Contains(string(matrix), "Module: example.com/demo Services: 2") {
		t.Errorf("unexpected MATRIX.md: err=%v body=%s", err, string(matrix))
	}
	svcDoc, err := os.ReadFile(filepath.Join(root, "gen/docs/article_doc.md"))
	if err != nil || !strings.Contains(string(svcDoc), "Service: ArticleService") {
		t.Errorf("unexpected article_doc.md: err=%v body=%s", err, string(svcDoc))
	}

	// Verify PostgreSQL DDL dialect adaptation
	model, err := ParseDescriptors(Options{GoModule: "example.com/demo", DB: "postgres"}, fds)
	if err != nil {
		t.Fatal(err)
	}
	var artSvc *ServiceModel
	for _, s := range model.Services {
		if s.Resource == "Article" {
			artSvc = s
		}
	}
	pgDDL, err := RenderTemplate("", "sql_schema.sql.tmpl", serviceRenderCtx{Project: model, Service: artSvc, Dialect: "postgres"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pgDDL), "published BOOLEAN NOT NULL DEFAULT FALSE") {
		t.Errorf("expected postgres BOOLEAN column:\n%s", string(pgDDL))
	}
	pgQ, err := RenderTemplate("", "sql_queries.sql.tmpl", serviceRenderCtx{Project: model, Service: artSvc, Dialect: "postgres"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pgQ), "$1") {
		t.Errorf("expected postgres $1 placeholders:\n%s", string(pgQ))
	}

	// Verify incremental RPC sync preserves handwritten service/article.go
	articleFile := filepath.Join(root, "internal/service/article.go")
	origSvc, _ := os.ReadFile(articleFile)
	if err := os.WriteFile(articleFile, append(origSvc, []byte("\n// HANDWRITTEN_MARKER\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	fds.File[5].Service[0].Method = append(fds.File[5].Service[0].Method, &descriptorpb.MethodDescriptorProto{
		Name:       proto.String("Ping"),
		InputType:  proto.String(".article.v1.PingRequest"),
		OutputType: proto.String(".article.v1.PingResponse"),
	})
	if err := Generate(root, opts, fds); err != nil {
		t.Fatalf("incremental Generate failed: %v", err)
	}
	afterSvc, _ := os.ReadFile(articleFile)
	if !strings.Contains(string(afterSvc), "HANDWRITTEN_MARKER") {
		t.Fatal("incremental Generate must preserve existing service/article.go")
	}
	for _, stub := range []string{"internal/service/article_ping.go", "internal/biz/article_ping.go"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(stub))); err != nil {
			t.Errorf("expected incremental stub %s: %v", stub, err)
		}
	}
}
