package codegen

import (
	"go/format"
	"slices"
	"strings"
	"testing"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestModelUsesOnlyAvailableErrorConstructors(t *testing.T) {
	missing := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(missing, v2.E_ErrorContract, &v2.ErrorContractOptions{Message: "missing", StatusCode: 404})
	metadata := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(metadata, v2.E_ErrorContract, &v2.ErrorContractOptions{Message: "metadata alone cannot provide a constructor"})
	contract := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(contract, v2.E_ErrorContract, &v2.ErrorContractOptions{
		Message: "invalid", StatusCode: 400, I18NKey: "url", Retryable: true, FaultClass: v2.FaultClass_FAULT_CLASS_TRANSIENT,
	})
	proto.SetExtension(contract, kerrors.E_Code, int32(422))
	official := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(official, kerrors.E_Code, int32(403))

	file := &descriptorpb.FileDescriptorProto{
		Name: proto.String("article.proto"), Syntax: proto.String("proto3"), Package: proto.String("article.v1"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("ArticleService")}},
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{Name: proto.String("ErrorReason"), Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("NONE"), Number: proto.Int32(0)},
				{Name: proto.String("ARTICLE_INVALID_ARGUMENT"), Number: proto.Int32(1), Options: metadata},
			}},
			{Name: proto.String("Fault"), Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("UNSPECIFIED"), Number: proto.Int32(0)},
				{Name: proto.String("ARTICLE_NOT_FOUND"), Number: proto.Int32(1), Options: missing},
				{Name: proto.String("InvalidURL"), Number: proto.Int32(2), Options: contract},
				{Name: proto.String("USER_2FA_MessageID"), Number: proto.Int32(3), Options: official},
			}},
		},
	}
	model, err := ParseDescriptors(Options{}, &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file}})
	if err != nil {
		t.Fatal(err)
	}
	service := model.Services[0]
	want := []ErrorReasonModel{
		{RawName: "ARTICLE_NOT_FOUND", HelperFunc: "ErrorArticleNotFound", HTTPStatus: 404, GRPCCode: 5, Message: "missing"},
		{RawName: "InvalidURL", HelperFunc: "ErrorInvalidURL", HTTPStatus: 422, GRPCCode: 2, FaultClass: 2, Message: "invalid", I18nKey: "url", Retryable: true, Official: true},
		{RawName: "USER_2FA_MessageID", HelperFunc: "ErrorUser2FaMessageID", HTTPStatus: 403, GRPCCode: 7, Official: true},
	}
	if !slices.Equal(service.ErrorReasons, want) || !service.HasNotFoundReason() || service.HasInvalidArgReason() {
		t.Fatalf("unexpected template error helpers: %+v", service.ErrorReasons)
	}
}

func TestResourceBusinessErrors(t *testing.T) {
	svc := &ServiceModel{Resource: "Book", ResourcePlural: "Books", Slug: "book", PkgAlias: "bookv1", PkgImportPath: "example.org/book"}
	render := func() string {
		t.Helper()
		src, err := RenderTemplate("", "go/biz.go.tmpl", serviceRenderCtx{Service: svc})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = format.Source(src); err != nil {
			t.Fatal(err)
		}
		return string(src)
	}
	if src := render(); strings.Contains(src, svc.PkgImportPath) || !strings.Contains(src, "errors.NotFound(") || !strings.Contains(src, "errors.BadRequest(") {
		t.Fatal("an unannotated resource must use the built-in fallback without an unused API import")
	}
	svc.ErrorReasons = []ErrorReasonModel{
		{HelperFunc: "ErrorBookNotFound", Official: true, FaultClass: 1},
		{HelperFunc: "ErrorBookInvalidArgument", Official: true},
	}
	if src := render(); !strings.Contains(src, "bookv1.DefaultErrorBookNotFound()") ||
		!strings.Contains(src, `bookv1.DefaultErrorBookInvalidArgument()`) {
		t.Fatal("fault-only and status-only contracts need stable default constructors")
	}
	svc.ErrorReasons[1].I18nKey = "invalid.book"
	if src := render(); !strings.Contains(src, "bookv1.DefaultErrorBookInvalidArgument()") {
		t.Fatal("missing metadata-only default")
	}
}
