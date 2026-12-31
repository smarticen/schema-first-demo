package sftypescript

import (
	"encoding/json"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestSDKErrorAndClientHelpers(t *testing.T) {
	conflictOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(conflictOpts, v2.E_ErrorContract, &v2.ErrorContractOptions{
		StatusCode: 409,
		Message:    "version mismatch",
		I18NKey:    "acme.error.version_conflict",
		Retryable:  false,
	})
	unavailableOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(unavailableOpts, v2.E_ErrorContract, &v2.ErrorContractOptions{
		StatusCode: 503,
		Message:    "downstream busy",
		I18NKey:    "acme.error.downstream_busy",
		Retryable:  true,
	})
	plainOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(plainOpts, v2.E_ErrorContract, &v2.ErrorContractOptions{
		StatusCode: 400,
		Message:    "bad request",
	})

	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("acme/v1/widget.proto"),
		Package: proto.String("acme.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/acme/v1;acmev1"),
		},
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("WidgetError"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("WIDGET_ERROR_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("WIDGET_ERROR_CONFLICT"), Number: proto.Int32(1), Options: conflictOpts},
					{Name: proto.String("WIDGET_ERROR_BUSY"), Number: proto.Int32(2), Options: unavailableOpts},
					{Name: proto.String("WIDGET_ERROR_INVALID"), Number: proto.Int32(3), Options: plainOpts},
				},
			},
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("WidgetRequest")},
			{Name: proto.String("WidgetResponse")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name: proto.String("WidgetService"),
				Method: []*descriptorpb.MethodDescriptorProto{
					{
						Name:       proto.String("GetWidget"),
						InputType:  proto.String(".acme.v1.WidgetRequest"),
						OutputType: proto.String(".acme.v1.WidgetResponse"),
					},
				},
			},
		},
	}

	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen, ""); err != nil {
		t.Fatal(err)
	}

	var sdk string
	for _, out := range gen.Response().File {
		if out.GetName() == "sdk.ts" {
			sdk = out.GetContent()
			break
		}
	}
	if sdk == "" {
		t.Fatal("sdk.ts was not generated")
	}

	// Verify serialized errorContracts carry the custom i18nKey and retryable metadata.
	const marker = "export const errorContracts: readonly ErrorContract[] = "
	_, rest, ok := strings.Cut(sdk, marker)
	if !ok {
		t.Fatalf("missing errorContracts declaration in sdk.ts:\n%s", sdk)
	}
	rawJSON, _, ok := strings.Cut(rest, ";\n")
	if !ok {
		t.Fatalf("unterminated errorContracts declaration in sdk.ts")
	}
	var contracts []Fault
	if err := json.Unmarshal([]byte(rawJSON), &contracts); err != nil {
		t.Fatalf("invalid errorContracts JSON: %v\n%s", err, rawJSON)
	}
	if len(contracts) != 3 {
		t.Fatalf("got %d error contracts, want 3: %+v", len(contracts), contracts)
	}
	byReason := map[string]Fault{}
	for _, c := range contracts {
		byReason[c.Reason] = c
	}
	if got := byReason["WIDGET_ERROR_CONFLICT"]; got.I18nKey != "acme.error.version_conflict" || got.Retryable {
		t.Errorf("unexpected conflict contract: %+v", got)
	}
	if got := byReason["WIDGET_ERROR_BUSY"]; got.I18nKey != "acme.error.downstream_busy" || !got.Retryable {
		t.Errorf("unexpected busy contract: %+v", got)
	}
	if got := byReason["WIDGET_ERROR_INVALID"]; got.I18nKey != "" || got.Retryable {
		t.Errorf("unexpected invalid contract: %+v", got)
	}

	for _, want := range []string{
		"const i18nKeysByReason = new Map(errorContracts.filter((c) => c.i18nKey).map((c) => [c.reason, c.i18nKey]));",
		"const retryableByReason = new Map(errorContracts.filter((c) => c.retryable).map((c) => [c.reason, true]));",
		"export function errorReason(error: unknown): string",
		"export function errorI18nKey(error: unknown): string",
		"export function isRetryableError(error: unknown): boolean",
		"export function isAccessLostError(error: unknown): boolean",
		"export function formatContractError(",
		"labels?: ReadonlyMap<string, string> | Readonly<Record<string, string>>",
		"fallback?: (err: ConnectError) => string",
		"export function createAuthInterceptor(options: {",
		"onUnauthorized?: (error: ConnectError) => void;",
		"headers?: () => Record<string, string> | undefined;",
		"}): Interceptor",
		"export const activeReadOptions = {",
		"gcTime: 0,",
		"retry: false,",
		`refetchOnWindowFocus: "always",`,
		`refetchOnReconnect: "always",`,
		"} as const;",
		"export function visibleQueryData<T>(",
		"result: { data: T | undefined; isSuccess: boolean; isPlaceholderData?: boolean }",
		"export function buildFieldMask(input: object, ...fields: DescField[]): { paths: string[] }",
		"export async function collectPages<PageSet extends { nextPageToken: string }, Item>(",
		`if (seen.has(token)) throw new Error("repeated page token");`,
		"if (seen.size >= maxPages) {",
	} {
		if !strings.Contains(sdk, want) {
			t.Errorf("sdk.ts missing expected snippet: %q", want)
		}
	}
}
