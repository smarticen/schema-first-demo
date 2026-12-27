package codegen

import (
	"strings"

	"schema-first-demo/internal/sfopts"

	httpstatus "github.com/go-kratos/kratos/v3/transport/http/status"
	"google.golang.org/protobuf/compiler/protogen"
)

// ProjectErrorReason keeps template references and the errors plugin in sync.
// An enum name alone never causes either constructor generator to run.
func ProjectErrorReason(e *protogen.Enum, v *protogen.EnumValue) (ErrorReasonModel, bool) {
	name := string(v.Desc.Name())
	if e.Desc.Parent() != e.Desc.ParentFile() || v.Desc.Number() == 0 || strings.HasSuffix(name, "_UNSPECIFIED") {
		return ErrorReasonModel{}, false
	}
	options, metadata := sfopts.EffectiveErrorOptions(v.Desc)
	status, official := sfopts.OfficialErrorStatus(e.Desc, v.Desc)
	if !official && !metadata {
		return ErrorReasonModel{}, false
	}
	if !official {
		status = options.GetHttpStatus()
		if status < 400 || status >= 600 {
			status = LegacyErrorStatus(name, string(v.Comments.Leading))
		}
	}
	contract, _ := sfopts.GetErrorContractOptions(v.Desc)
	return ErrorReasonModel{
		RawName: name, HelperFunc: "Error" + KratosReasonName(name),
		HTTPStatus: status, GRPCCode: uint32(httpstatus.ToGRPCCode(int(status))),
		FaultClass: int32(contract.GetFaultClass()), Official: official, Message: options.GetMessage(),
		Retryable: options.GetRetryable(), I18nKey: options.GetI18NKey(),
	}, true
}

// LegacyErrorStatus retains the fallback used by code-generation templates.
func LegacyErrorStatus(reason, comment string) uint32 {
	return sfopts.LegacyErrorStatus(reason, comment)
}

// KratosReasonName follows case2Camel, which title-cases each word without
// lowercasing mixed-case names. Protobuf identifiers use ASCII only.
func KratosReasonName(s string) string {
	parts := strings.Split(s, "_")
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		if p == strings.ToUpper(p) {
			p = strings.ToLower(p)
		}
		head := len(p) - len(strings.TrimLeft(p, "0123456789"))
		b.WriteString(p[:head])
		if head < len(p) {
			b.WriteString(strings.ToUpper(p[head : head+1]))
			b.WriteString(p[head+1:])
		}
	}
	return b.String()
}
