package codegen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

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

	slugOpts := new(descriptorpb.FieldOptions)
	proto.SetExtension(slugOpts, v2.E_FieldContract, &v2.FieldContractOptions{
		Filterable: true, Immutable: true, Column: "article_slug", Unique: true, Index: true,
	})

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
	auditSvcOpts := new(descriptorpb.ServiceOptions)
	proto.SetExtension(auditSvcOpts, v2.E_Cell, &v2.CellOptions{Internal: true})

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

	articleSvcOpts := new(descriptorpb.ServiceOptions)
	proto.SetExtension(articleSvcOpts, v2.E_Cell, &v2.CellOptions{
		DependsOn: []string{"audit.v1.AuditService"},
		State: &v2.StateSpec{
			StateMessage: "article.v1.Article",
			AccessMode:   v2.StateAccessMode_STATE_ACCESS_MODE_EXTERNAL_STORE,
			Durability:   &v2.DurabilitySpec{StorageRef: "db:articles"},
		},
	})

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
					{Name: proto.String("slug"), Number: proto.Int32(8), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: slugOpts},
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

func TestValidateGoRejectsInvalidResourceNames(t *testing.T) {
	for _, service := range []*ServiceModel{
		{Resource: "Bad-Name", Slug: "valid"},
		{Resource: "Valid", Slug: "../outside"},
	} {
		model := &ProjectModel{Services: []*ServiceModel{service}}
		if err := model.ValidateGo(); err == nil || !strings.Contains(err.Error(), "invalid Go resource") {
			t.Fatalf("resource %q, slug %q: %v", service.Resource, service.Slug, err)
		}
	}
}

func TestPortMetadataWithoutPolicy(t *testing.T) {
	fds := syntheticArticleFDS()
	article := fds.File[len(fds.File)-1]
	article.MessageType = append(article.MessageType, &descriptorpb.DescriptorProto{Name: proto.String("Changed")})
	for _, i := range []int{0, 3} {
		opts := new(descriptorpb.MethodOptions)
		proto.SetExtension(opts, v2.E_Port, &v2.PortOptions{
			EmitsEvents: []string{"article.v1.Changed"},
			Meta:        map[string]string{"owner": "catalog"},
		})
		article.Service[0].Method[i].Options = opts
	}
	model, err := ParseDescriptors(Options{}, fds)
	if err != nil {
		t.Fatal(err)
	}
	svc := model.PublicServices()[0]
	if svc.HasPolicy || !svc.NeedsEventBus || !slices.Equal(svc.EmitsEvents, []string{"article.v1.Changed"}) {
		t.Fatalf("policy=%v, event bus=%v, events=%v", svc.HasPolicy, svc.NeedsEventBus, svc.EmitsEvents)
	}
	for _, m := range []*MethodModel{svc.CreateMethod, svc.UpdateMethod} {
		if m.Meta["owner"] != "catalog" || !slices.Equal(m.EmitsEvents, svc.EmitsEvents) {
			t.Fatalf("missing port metadata for %s", m.GoName)
		}
	}
}

func TestGenerateAllLayersFieldOptionsOverridesAndCustomTemplates(t *testing.T) {
	root := t.TempDir()
	fds := syntheticArticleFDS()

	// Template override for biz.go.tmpl
	overrideDir := filepath.Join(root, ".sf", "templates")
	if err := os.MkdirAll(filepath.Join(overrideDir, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(overrideDir, "go/biz.go.tmpl"), []byte("package biz\n// CUSTOM_BIZ_OVERRIDE={{.Service.Resource}}\n"), 0o644); err != nil {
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
	validatorSrc, err := os.ReadFile(filepath.Join(root, "internal/server/validator_gen.go"))
	if err != nil {
		t.Fatalf("expected generated internal/server/validator_gen.go: %v", err)
	}
	for _, want := range []string{
		"func NewProtoValidator() (protovalidate.Validator, error)",
		"&articlev1.CreateArticleRequest{}",
		"func validateRequest(protoValidator protovalidate.Validator) func(any) error",
		"fieldbehavior.ValidateRequiredFields(msg)",
	} {
		if !strings.Contains(string(validatorSrc), want) {
			t.Errorf("validator_gen.go missing %q:\n%s", want, string(validatorSrc))
		}
	}
	if strings.Contains(string(validatorSrc), "Audit") {
		t.Errorf("validator_gen.go must exclude internal service request messages:\n%s", string(validatorSrc))
	}

	// Verify default biz.go.tmpl injects depends_on *AuditUsecase into ArticleUsecase
	defaultBiz, err := RenderTemplate("", "go/biz.go.tmpl", serviceRenderCtx{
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

	// Verify PostgreSQL query dialect adaptation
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
	pgQ, err := RenderTemplate("", "sql/sql_queries.sql.tmpl", serviceRenderCtx{Project: model, Service: artSvc, Dialect: "postgres"})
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

func TestGenerateJSONOptionalScopeVersionTxEventsAndMeta(t *testing.T) {
	root := t.TempDir()

	svcOpts := new(descriptorpb.ServiceOptions)
	proto.SetExtension(svcOpts, v2.E_Cell, &v2.CellOptions{
		State: &v2.StateSpec{ScopeField: "space_id", VersionField: "version"},
		Meta:  map[string]string{"tier": "core"},
	})
	methOpts := new(descriptorpb.MethodOptions)
	proto.SetExtension(methOpts, v2.E_Port, &v2.PortOptions{
		Policy:      &v2.PolicySpec{Transaction: "tx"},
		EmitsEvents: []string{"doc.v1.Saved"},
		Meta:        map[string]string{"mcp_tool": "doc_create"},
	})
	fldOpts := new(descriptorpb.FieldOptions)
	proto.SetExtension(fldOpts, v2.E_FieldContract, &v2.FieldContractOptions{Meta: map[string]string{"ui": "chips"}})

	tsFile := &descriptorpb.FileDescriptorProto{
		Name:        proto.String("google/protobuf/timestamp.proto"),
		Package:     proto.String("google.protobuf"),
		Syntax:      proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("google.golang.org/protobuf/types/known/timestamppb")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Timestamp")}},
	}
	emptyFile := &descriptorpb.FileDescriptorProto{
		Name:        proto.String("google/protobuf/empty.proto"),
		Package:     proto.String("google.protobuf"),
		Syntax:      proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("google.golang.org/protobuf/types/known/emptypb")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Empty")}},
	}
	fmFile := &descriptorpb.FileDescriptorProto{
		Name:        proto.String("google/protobuf/field_mask.proto"),
		Package:     proto.String("google.protobuf"),
		Syntax:      proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("google.golang.org/protobuf/types/known/fieldmaskpb")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("FieldMask")}},
	}
	docFile := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("doc/v1/doc.proto"),
		Package:    proto.String("doc.v1"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"google/protobuf/timestamp.proto", "google/protobuf/empty.proto", "google/protobuf/field_mask.proto"},
		Options:    &descriptorpb.FileOptions{GoPackage: proto.String("example.com/wiki/api/doc/v1;docv1")},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("PropDef"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("key"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("MetaInfo"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("author"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("Doc"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("space_id"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("version"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum()},
					{Name: proto.String("summary"), Number: proto.Int32(4), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Proto3Optional: proto.Bool(true), OneofIndex: proto.Int32(0)},
					{Name: proto.String("tags"), Number: proto.Int32(5), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: fldOpts},
					{Name: proto.String("labels"), Number: proto.Int32(6), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".doc.v1.Doc.LabelsEntry")},
					{Name: proto.String("meta_info"), Number: proto.Int32(7), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".doc.v1.MetaInfo")},
					{Name: proto.String("props"), Number: proto.Int32(8), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".doc.v1.PropDef")},
					{Name: proto.String("created_at"), Number: proto.Int32(9), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.Timestamp")},
					{Name: proto.String("updated_at"), Number: proto.Int32(10), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.Timestamp")},
				},
				OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("_summary")}},
				NestedType: []*descriptorpb.DescriptorProto{
					{
						Name:    proto.String("LabelsEntry"),
						Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
						Field: []*descriptorpb.FieldDescriptorProto{
							{Name: proto.String("key"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
							{Name: proto.String("value"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
						},
					},
				},
			},
			{
				Name: proto.String("DocSet"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("docs"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".doc.v1.Doc")},
					{Name: proto.String("next_page_token"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name:  proto.String("CreateDocRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{{Name: proto.String("doc"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".doc.v1.Doc")}},
			},
			{
				Name:  proto.String("GetDocRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()}},
			},
			{
				Name: proto.String("ListDocsRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("space_id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("page_size"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()},
					{Name: proto.String("page_token"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("filter"), Number: proto.Int32(4), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("order_by"), Number: proto.Int32(5), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("UpdateDocRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("doc"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".doc.v1.Doc")},
					{Name: proto.String("update_mask"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.FieldMask")},
				},
			},
			{
				Name:  proto.String("DeleteDocRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()}},
			},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("DocService"),
				Options: svcOpts,
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("CreateDoc"), InputType: proto.String(".doc.v1.CreateDocRequest"), OutputType: proto.String(".doc.v1.Doc"), Options: methOpts},
					{Name: proto.String("GetDoc"), InputType: proto.String(".doc.v1.GetDocRequest"), OutputType: proto.String(".doc.v1.Doc")},
					{Name: proto.String("ListDocs"), InputType: proto.String(".doc.v1.ListDocsRequest"), OutputType: proto.String(".doc.v1.DocSet")},
					{Name: proto.String("UpdateDoc"), InputType: proto.String(".doc.v1.UpdateDocRequest"), OutputType: proto.String(".doc.v1.Doc")},
					{Name: proto.String("DeleteDoc"), InputType: proto.String(".doc.v1.DeleteDocRequest"), OutputType: proto.String(".google.protobuf.Empty")},
				},
			},
		},
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{tsFile, emptyFile, fmFile, docFile}}

	customDir := filepath.Join(root, "custom-meta")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tmpl := `{{- range .Services}}svc={{index .Meta "tier"}} {{range .Methods}}{{if index .Meta "mcp_tool"}}tool={{index .Meta "mcp_tool"}} {{end}}{{end}}{{range .DomainFields}}{{if index .Meta "ui"}}ui={{index .Meta "ui"}}{{end}}{{end}}{{end}}`
	if err := os.WriteFile(filepath.Join(customDir, "meta.txt.tmpl"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := Options{
		GoModule: "example.com/wiki",
		DB:       "sqlite",
		Custom:   []CustomTemplate{{Name: "meta", TemplateDir: "custom-meta", Out: "gen/meta"}},
	}
	if err := Generate(root, opts, fds); err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	mustContain := func(rel string, subs ...string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		got := string(b)
		for _, sub := range subs {
			if !strings.Contains(got, sub) {
				t.Errorf("%s missing %q:\n%s", rel, sub, got)
			}
		}
	}

	mustContain("internal/data/sql/queries/doc.sql", "version = version + 1", "AND version = ?")
	mustContain("internal/biz/doc.go", "type DocRepo interface {\n\tTransaction", "func NewDocUsecase(repo DocRepo, events *EventBus)", "return uc.repo.InTx(ctx, fn)", "events *EventBus", "[]string", "map[string]string", "json.RawMessage")
	mustContain("internal/data/doc.go", "r.data.Q(ctx)", "r.data.QueryContext(", "po.SpaceID", "SpaceID:   item.SpaceId", "decodeJSON(", "encodeJSONText(", "VERSION_CONFLICT", `"space_id = ?"`)
	mustContain("internal/data/aip_sql_gen.go", "func encodeJSONText(", "func encodeJSONBytes(", "func decodeJSON(")
	mustContain("internal/service/doc.go", "ptrDoc(", "biz.ListScope(\"space_id\"", "marshalDocProtoMsg(", "unmarshalDocProtoMsg(", "marshalDocProtoSlice(", "unmarshalDocProtoSlice[docv1.PropDef]", "current.Version = v")
	mustContain("internal/data/doc_test.go", "PRAGMA foreign_keys = OFF", "kratoserrors.IsConflict(err)", "biz.ListScope(\"space_id\"")
	mustContain("internal/service/doc_test.go", "func (r *fakeDocRepo) InTx(", "biz.NewDocUsecase(&fakeDocRepo{items: map[uuid.UUID]*biz.Doc{}}, nil)", "VERSION_CONFLICT")
	mustContain("gen/meta/meta.txt", "svc=core", "tool=doc_create", "ui=chips")

	// Also ensure postgres JSON helpers render $1 / encodeJSONBytes / $2 numbering cleanly.
	model, err := ParseDescriptors(Options{GoModule: "example.com/wiki", DB: "postgres"}, fds)
	if err != nil {
		t.Fatal(err)
	}
	pgData, err := RenderTemplate("", "go/data.go.tmpl", serviceRenderCtx{Project: model, Service: model.Services[0], Dialect: "postgres"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"return r.data.InTx(ctx, fn)", "encodeJSONBytes(item.Tags, \"[]\")", "encodeJSONBytes(item.MetaInfo, \"{}\")", "encodeJSONBytes(item.Props, \"[]\")", `"space_id = $1"`} {
		if !strings.Contains(string(pgData), want) {
			t.Errorf("postgres data.go.tmpl missing %q:\n%s", want, string(pgData))
		}
	}
}
