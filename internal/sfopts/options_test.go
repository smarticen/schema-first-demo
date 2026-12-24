package sfopts

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

func wrapExt(extNum protowire.Number, body []byte) []byte {
	var b []byte
	b = protowire.AppendTag(b, extNum, protowire.BytesType)
	b = protowire.AppendBytes(b, body)
	return b
}

func appendStr(b []byte, num protowire.Number, s string) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendString(b, s)
}

func appendBool(b []byte, num protowire.Number, v bool) []byte {
	b = protowire.AppendTag(b, num, protowire.VarintType)
	if v {
		return protowire.AppendVarint(b, 1)
	}
	return protowire.AppendVarint(b, 0)
}

func appendUint(b []byte, num protowire.Number, v uint64) []byte {
	b = protowire.AppendTag(b, num, protowire.VarintType)
	return protowire.AppendVarint(b, v)
}

func appendMsg(b []byte, num protowire.Number, inner []byte) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendBytes(b, inner)
}

func TestDecodeAllExtensions(t *testing.T) {
	// ServiceOptions
	var resRaw []byte
	resRaw = appendStr(resRaw, 1, "Article")
	resRaw = appendStr(resRaw, 2, "cms_articles")
	resRaw = appendBool(resRaw, 3, true)
	resRaw = appendBool(resRaw, 4, true)
	resRaw = appendStr(resRaw, 5, "space_id")
	resRaw = appendStr(resRaw, 6, "version")
	var svcRaw []byte
	svcRaw = appendStr(svcRaw, 1, "cms")
	svcRaw = appendStr(svcRaw, 2, "team-cms")
	svcRaw = appendStr(svcRaw, 3, "Article management")
	svcRaw = appendMsg(svcRaw, 4, resRaw)
	svcRaw = appendStr(svcRaw, 5, "audit.v1.AuditService")
	svcRaw = appendStr(svcRaw, 5, "db:cms_articles")
	svcRaw = appendStr(svcRaw, 6, "cms-api")
	svcRaw = appendBool(svcRaw, 7, true)
	svcRaw = appendStr(svcRaw, 8, "cms.v1.ArticlePublished")
	var svcMeta []byte
	svcMeta = appendStr(svcMeta, 1, "tier")
	svcMeta = appendStr(svcMeta, 2, "core")
	svcRaw = appendMsg(svcRaw, 9, svcMeta)
	svcOpts := &descriptorpb.ServiceOptions{}
	if err := proto.Unmarshal(wrapExt(ExtService, svcRaw), svcOpts); err != nil {
		t.Fatal(err)
	}

	// MethodOptions
	var authRaw []byte
	authRaw = appendBool(authRaw, 1, false)
	authRaw = appendStr(authRaw, 2, "article:write")
	authRaw = appendStr(authRaw, 3, "editor")
	authRaw = appendStr(authRaw, 4, "space_id")
	var rlRaw []byte
	rlRaw = appendUint(rlRaw, 1, 120)
	rlRaw = appendStr(rlRaw, 2, "user")
	var cacheRaw []byte
	cacheRaw = appendUint(cacheRaw, 1, 30)
	cacheRaw = appendStr(cacheRaw, 2, "id")
	var mtdMeta []byte
	mtdMeta = appendStr(mtdMeta, 1, "mcp_tool")
	mtdMeta = appendStr(mtdMeta, 2, "cms_create")
	var mtdRaw []byte
	mtdRaw = appendMsg(mtdRaw, 1, authRaw)
	mtdRaw = appendMsg(mtdRaw, 2, rlRaw)
	mtdRaw = appendMsg(mtdRaw, 3, cacheRaw)
	mtdRaw = appendBool(mtdRaw, 4, true)
	mtdRaw = appendBool(mtdRaw, 5, true)
	mtdRaw = appendUint(mtdRaw, 6, 2500)
	mtdRaw = appendStr(mtdRaw, 7, "required")
	mtdRaw = appendStr(mtdRaw, 8, "cms.v1.ArticleCreated")
	mtdRaw = appendMsg(mtdRaw, 9, mtdMeta)
	mtdOpts := &descriptorpb.MethodOptions{}
	if err := proto.Unmarshal(wrapExt(ExtMethod, mtdRaw), mtdOpts); err != nil {
		t.Fatal(err)
	}

	// FieldOptions
	var fldMeta []byte
	fldMeta = appendStr(fldMeta, 1, "ui")
	fldMeta = appendStr(fldMeta, 2, "email")
	var fldRaw []byte
	fldRaw = appendBool(fldRaw, 1, true)
	fldRaw = appendBool(fldRaw, 2, true)
	fldRaw = appendBool(fldRaw, 3, true)
	fldRaw = appendBool(fldRaw, 4, true)
	fldRaw = appendStr(fldRaw, 5, "author_email")
	fldRaw = appendStr(fldRaw, 6, "VARCHAR(128)")
	fldRaw = appendBool(fldRaw, 7, true)
	fldRaw = appendBool(fldRaw, 8, true)
	fldRaw = appendBool(fldRaw, 9, true)
	fldRaw = appendMsg(fldRaw, 10, fldMeta)
	fldOpts := &descriptorpb.FieldOptions{}
	if err := proto.Unmarshal(wrapExt(ExtField, fldRaw), fldOpts); err != nil {
		t.Fatal(err)
	}

	// ErrorOptions
	var errRaw []byte
	errRaw = appendUint(errRaw, 1, 409)
	errRaw = appendStr(errRaw, 2, "already exists")
	errRaw = appendBool(errRaw, 3, true)
	errRaw = appendStr(errRaw, 4, "err.article.exists")
	errOpts := &descriptorpb.EnumValueOptions{}
	if err := proto.Unmarshal(wrapExt(ExtError, errRaw), errOpts); err != nil {
		t.Fatal(err)
	}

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
		mo.RateLimit.RequestsPerMinute != 120 || mo.Cache.TTLSeconds != 30 || !mo.Idempotent || !mo.AuditLog || mo.TimeoutMS != 2500 || mo.Transaction != "required" ||
		len(mo.EmitsEvents) != 1 || mo.EmitsEvents[0] != "cms.v1.ArticleCreated" ||
		mo.Meta["mcp_tool"] != "cms_create" {
		t.Fatalf("unexpected method options: ok=%t %+v", ok, mo)
	}
	fo, ok := GetFieldOptions(fd.Messages().Get(0).Fields().Get(0))
	if !ok || !fo.PII || !fo.Filterable || !fo.Sortable || !fo.Immutable || fo.Column != "author_email" || fo.SQLType != "VARCHAR(128)" || !fo.Unique || !fo.Index || !fo.JSON || fo.Meta["ui"] != "email" {
		t.Fatalf("unexpected field options: ok=%t %+v", ok, fo)
	}
	eo, ok := GetErrorOptions(fd.Enums().Get(0).Values().Get(1))
	if !ok || eo.HTTPStatus != 409 || eo.Message != "already exists" || !eo.Retryable || eo.I18nKey != "err.article.exists" {
		t.Fatalf("unexpected error options: ok=%t %+v", ok, eo)
	}
}
