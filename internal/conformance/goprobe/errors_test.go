package goprobe

import (
	"slices"
	"strings"
	"testing"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestErrorHelpersFromSourceAnnotations(t *testing.T) {
	mixed := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(mixed, kerrors.E_Code, int32(502))
	proto.SetExtension(mixed, v1.E_Error, &v1.ErrorOptions{Message: "old", I18NKey: "quota", Retryable: true, HttpStatus: 402})
	proto.SetExtension(mixed, v2.E_ErrorContract, &v2.ErrorContractOptions{Message: "quota 95% %s %%", StatusCode: 401, FaultClass: v2.FaultClass_FAULT_CLASS_TRANSIENT})
	official := new(descriptorpb.EnumOptions)
	proto.SetExtension(official, kerrors.E_DefaultCode, int32(418))
	legacy := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(legacy, v1.E_Error, &v1.ErrorOptions{Message: "gone"})
	fd := &descriptorpb.FileDescriptorProto{
		Name: proto.String("echo/v1/reason.proto"),
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{Name: proto.String("Reason"), Options: official, Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("REASON_UNSPECIFIED"), Number: proto.Int32(0)},
				{Name: proto.String("REASON_MIXED"), Number: proto.Int32(1), Options: mixed},
			}},
			{Name: proto.String("Legacy"), Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("LEGACY_UNSPECIFIED"), Number: proto.Int32(0), Options: legacy},
				{Name: proto.String("LEGACY_EMPTY"), Number: proto.Int32(1)},
				{Name: proto.String("LEGACY_NOT_FOUND"), Number: proto.Int32(2), Options: legacy},
			}},
		},
		SourceCodeInfo: &descriptorpb.SourceCodeInfo{Location: []*descriptorpb.SourceCodeInfo_Location{
			{Path: []int32{5, 1, 2, 2}, LeadingComments: proto.String(" @code=410")},
		}},
	}
	imported := proto.CloneOf(fd)
	imported.Name = proto.String("other.proto")
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fd, imported}}
	h := errorHelpers("example.org/echo", fds, map[string]bool{fd.GetName(): true})
	if len(h) != 3 || h[0].Name != "ReasonUnspecified" || !h[0].Official || h[0].HasDefault || h[0].Want.Code != 418 ||
		h[1].Name != "ReasonMixed" || h[1].Import != "example.org/echo/api/echo/v1" || !h[1].Official || !h[1].HasDefault ||
		h[2].Name != "LegacyNotFound" || h[2].Official || h[2].Want.Code != 410 {
		t.Fatalf("wrong helper selection: %+v", h)
	}
	want := errorStatus{502, "REASON_MIXED", "quota 95% %s %%", map[string]string{"i18n_key": "quota", "retryable": "true", "fault_class": "2"}}
	if h[1].Enum != "Reason" || !want.equal(&h[1].Want) {
		t.Fatalf("incorrect annotation precedence: %+v", h[1])
	}
}

func TestCheckErrorHelpers(t *testing.T) {
	h := errorHelper{Import: "api", Name: "Quota", Enum: "echo.v1.Reason", Value: "QUOTA", Number: 5, Official: true, HasDefault: true,
		Want: errorStatus{429, "QUOTA", "95% %s", map[string]string{"i18n_key": "limit", "retryable": "true", "fault_class": "3"}},
	}
	if _, err := checkErrors([]errorHelper{h}, nil); err == nil {
		t.Fatal("missing error helper was ignored")
	}
	for _, tc := range []struct {
		name   string
		change func(*compiledError)
		symbol string
	}{
		{"correct", nil, ""},
		{"enum", func(e *compiledError) { e.Enum = "other.v1.Reason" }, ".ErrorQuota"},
		{"value", func(e *compiledError) { e.Name = "OTHER" }, ".ErrorQuota"},
		{"number", func(e *compiledError) { e.Number++ }, ".ErrorQuota"},
		{"canonical", func(e *compiledError) { e.Reason = "OTHER" }, ".ErrorQuota"},
		{"missing gRPC status", func(e *compiledError) { e.GRPCCode = nil }, ".ErrorQuota"},
		{"Connect details", func(e *compiledError) { e.ConnectDetails = 1 }, "unexpected Connect error details"},
		{"code", func(e *compiledError) { e.Custom.Code = 401 }, ".ErrorQuota"},
		{"reason", func(e *compiledError) { e.Custom.Reason = "OTHER" }, ".ErrorQuota"},
		{"format", func(e *compiledError) { e.Default.Message = "95%!s(MISSING)" }, ".DefaultErrorQuota"},
		{"missing", func(e *compiledError) { e.Default = nil }, ".DefaultErrorQuota"},
		{"i18n", func(e *compiledError) { delete(e.Default.Metadata, "i18n_key") }, ".DefaultErrorQuota"},
		{"retry", func(e *compiledError) { e.Default.Metadata["retryable"] = "false" }, ".DefaultErrorQuota"},
		{"class", func(e *compiledError) { e.Default.Metadata["fault_class"] = "03" }, ".DefaultErrorQuota"},
		{"predicate", func(e *compiledError) { e.Matches = false }, ".IsQuota"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := compiledError{
				Enum: "echo.v1.Reason", Name: "QUOTA", Number: 5, Reason: "QUOTA", GRPCCode: proto.Uint32(8),
				Custom: &errorStatus{429, "QUOTA", "quota 95% % 7", nil}, Matches: true,
				Default: &errorStatus{429, "QUOTA", "95% %s", map[string]string{"i18n_key": "limit", "retryable": "true", "fault_class": "3"}},
			}
			if tc.change != nil {
				tc.change(&e)
			}
			got, err := checkErrors([]errorHelper{h}, []compiledError{e})
			if (err == nil) != (tc.symbol == "") || err != nil && !strings.Contains(err.Error(), tc.symbol) {
				t.Fatalf("expected symbol %q, got %v", tc.symbol, err)
			}
			if err != nil && got != nil {
				t.Fatalf("published failed observations: %v", got)
			}
			want := semantics.Fault{Enum: "echo.v1.Reason", Name: "QUOTA", Number: 5, Reason: "QUOTA", Status: 429,
				GRPCCode: 8, Message: "95% %s", I18nKey: "limit", Retryable: true, FaultClass: 3}
			if err == nil && !slices.Equal(got, []semantics.Fault{want}) {
				t.Fatalf("wrong observations: %v", got)
			}
		})
	}
}

func TestObservedAliasesAndSentinels(t *testing.T) {
	options := &descriptorpb.EnumOptions{AllowAlias: proto.Bool(true)}
	proto.SetExtension(options, kerrors.E_DefaultCode, int32(404))
	class := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(class, v2.E_ErrorContract, &v2.ErrorContractOptions{FaultClass: v2.FaultClass_FAULT_CLASS_DOMAIN})
	fd := &descriptorpb.FileDescriptorProto{
		Name: proto.String("echo/v1/reason.proto"), Package: proto.String("echo.v1"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: proto.String("Reason"), Options: options, Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("ZERO"), Number: proto.Int32(0)},
				{Name: proto.String("GONE"), Number: proto.Int32(1)},
				{Name: proto.String("REMOVED"), Number: proto.Int32(1), Options: class},
				{Name: proto.String("OTHER_UNSPECIFIED"), Number: proto.Int32(2)},
			},
		}},
	}
	helpers := errorHelpers("example.org/echo", &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fd}}, map[string]bool{fd.GetName(): true})
	if len(helpers) != 4 || !helpers[1].HasDefault || !helpers[2].HasDefault || helpers[3].HasDefault {
		t.Fatalf("missing helpers: %+v", helpers)
	}
	observation := func(name, reason string, number int32) compiledError {
		return compiledError{Enum: "echo.v1.Reason", Name: name, Reason: reason, Number: number,
			Custom: &errorStatus{404, reason, "quota 95% % 7", nil}, Matches: true, GRPCCode: proto.Uint32(5)}
	}
	seen := []compiledError{
		observation("ZERO", "ZERO", 0),
		observation("GONE", "GONE", 1),
		observation("REMOVED", "GONE", 1),
		observation("OTHER_UNSPECIFIED", "OTHER_UNSPECIFIED", 2),
	}
	seen[1].Default = &errorStatus{404, "GONE", "", nil}
	seen[2].Default = &errorStatus{404, "GONE", "", map[string]string{"fault_class": "1"}}
	// Preserve an unexpected observed code for the independent model check.
	seen[1].GRPCCode = proto.Uint32(13)
	got, err := checkErrors(helpers, seen)
	want := []semantics.Fault{
		{Enum: "echo.v1.Reason", Name: "GONE", Reason: "GONE", Number: 1, Status: 404, GRPCCode: 13},
		{Enum: "echo.v1.Reason", Name: "REMOVED", Reason: "GONE", Number: 1, Status: 404, GRPCCode: 5, FaultClass: 1},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("observed %+v, want %+v: %v", got, want, err)
	}
	seen[3].Matches = false
	if partial, err := checkErrors(helpers, seen); err == nil || partial != nil {
		t.Fatalf("accepted a broken sentinel, returned %+v: %v", partial, err)
	}
}
