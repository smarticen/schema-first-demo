package sfopts

import (
	"testing"

	sfv1 "schema-first-demo/internal/sfopts/sfv1"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestDecodeAllExtensions(t *testing.T) {
	svcOpts := &descriptorpb.ServiceOptions{}
	proto.SetExtension(svcOpts, sfv1.E_Service, &sfv1.ServiceOptions{
		Domain:  "cms",
		Owner:   "team-cms",
		Summary: "Article management",
		Resource: &sfv1.ResourceSpec{
			Name:         "Article",
			Table:        "cms_articles",
			SoftDelete:   true,
			GenerateCrud: true,
			ScopeField:   "space_id",
			VersionField: "version",
		},
		DependsOn:      []string{"audit.v1.AuditService", "db:cms_articles"},
		DeploymentUnit: "cms-api",
		Internal:       true,
		ConsumesEvents: []string{"cms.v1.ArticlePublished"},
		Meta:           map[string]string{"tier": "core"},
	})

	mtdOpts := &descriptorpb.MethodOptions{}
	proto.SetExtension(mtdOpts, sfv1.E_Method, &sfv1.MethodOptions{
		Auth: &sfv1.AuthPolicy{
			Permissions: []string{"article:write"},
			Roles:       []string{"editor"},
			ScopeField:  "space_id",
		},
		RateLimit:   &sfv1.RateLimitPolicy{RequestsPerMinute: 120, Scope: "user"},
		Cache:       &sfv1.CachePolicy{TtlSeconds: 30, KeyFields: []string{"id"}},
		Idempotent:  true,
		AuditLog:    true,
		TimeoutMs:   2500,
		Transaction: "required",
		EmitsEvents: []string{"cms.v1.ArticleCreated"},
		Meta:        map[string]string{"mcp_tool": "cms_create"},
	})
	proto.SetExtension(mtdOpts, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Post{Post: "/v1/articles"},
		Body:    "article",
	})

	fldOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(fldOpts, sfv1.E_Field, &sfv1.FieldOptions{
		Pii:        true,
		Filterable: true,
		Sortable:   true,
		Immutable:  true,
		Column:     "author_email",
		SqlType:    "VARCHAR(128)",
		Unique:     true,
		Index:      true,
		Json:       true,
		Meta:       map[string]string{"ui": "email"},
	})

	errOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(errOpts, sfv1.E_Error, &sfv1.ErrorOptions{
		HttpStatus: 409,
		Message:    "already exists",
		Retryable:  true,
		I18NKey:    "err.article.exists",
	})

	fdp := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("cms/v1/article.proto"),
		Package: proto.String("cms.v1"),
		Syntax:  proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("ErrorReason"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("EXISTS"), Number: proto.Int32(1), Options: errOpts},
				},
			},
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("Article"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("email"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: fldOpts},
				},
			},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name:    proto.String("ArticleService"),
				Options: svcOpts,
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("Create"), InputType: proto.String(".cms.v1.Article"), OutputType: proto.String(".cms.v1.Article"), Options: mtdOpts},
				},
			},
		},
	}

	fd, err := protodesc.NewFile(fdp, nil)
	if err != nil {
		t.Fatal(err)
	}

	so, ok := GetServiceOptions(fd.Services().Get(0))
	if !ok || so.Domain != "cms" || so.Owner != "team-cms" || so.Resource == nil || so.Resource.Table != "cms_articles" || !so.Resource.SoftDelete ||
		so.Resource.ScopeField != "space_id" || so.Resource.VersionField != "version" ||
		len(so.DependsOn) != 2 || so.DependsOn[0] != "audit.v1.AuditService" || so.DependsOn[1] != "db:cms_articles" ||
		so.DeploymentUnit != "cms-api" || !so.Internal ||
		len(so.ConsumesEvents) != 1 || so.ConsumesEvents[0] != "cms.v1.ArticlePublished" ||
		so.Meta["tier"] != "core" {
		t.Fatalf("unexpected service options: ok=%t %+v", ok, so)
	}
	mo, ok := GetMethodOptions(fd.Services().Get(0).Methods().Get(0))
	if !ok || mo.Auth == nil || len(mo.Auth.Permissions) != 1 || mo.Auth.Roles[0] != "editor" || mo.Auth.ScopeField != "space_id" ||
		mo.RateLimit.RequestsPerMinute != 120 || mo.Cache.TtlSeconds != 30 || !mo.Idempotent || !mo.AuditLog || mo.TimeoutMs != 2500 || mo.Transaction != "required" ||
		len(mo.EmitsEvents) != 1 || mo.EmitsEvents[0] != "cms.v1.ArticleCreated" ||
		mo.Meta["mcp_tool"] != "cms_create" {
		t.Fatalf("unexpected method options: ok=%t %+v", ok, mo)
	}
	hr, ok := GetHTTPRule(fd.Services().Get(0).Methods().Get(0))
	if !ok || hr.Method != "POST" || hr.Path != "/v1/articles" || hr.Body != "article" {
		t.Fatalf("unexpected HTTP rule: ok=%t %+v", ok, hr)
	}
	fo, ok := GetFieldOptions(fd.Messages().Get(0).Fields().Get(0))
	if !ok || !fo.Pii || !fo.Filterable || !fo.Sortable || !fo.Immutable || fo.Column != "author_email" || fo.SqlType != "VARCHAR(128)" || !fo.Unique || !fo.Index || !fo.Json || fo.Meta["ui"] != "email" {
		t.Fatalf("unexpected field options: ok=%t %+v", ok, fo)
	}
	eo, ok := GetErrorOptions(fd.Enums().Get(0).Values().Get(1))
	if !ok || eo.HttpStatus != 409 || eo.Message != "already exists" || !eo.Retryable || eo.I18NKey != "err.article.exists" {
		t.Fatalf("unexpected error options: ok=%t %+v", ok, eo)
	}
}
