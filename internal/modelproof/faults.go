package modelproof

import (
	"cmp"
	"fmt"
	"slices"

	"schema-first-demo/internal/semantics"
)

func faultDecl(d semantics.FaultDecl) string {
	metadata := func(present bool, status uint32, msg, key string, retry bool, class int32) string {
		if !present {
			return "none"
		}
		return fmt.Sprintf("some ⟨%d,%s,%s,%t,%d⟩", status, literal(msg), literal(key), retry, class)
	}
	old := metadata(d.V1 != nil, d.V1.GetHttpStatus(), d.V1.GetMessage(), d.V1.GetI18NKey(), d.V1.GetRetryable(), 0)
	current := metadata(d.V2 != nil, d.V2.GetStatusCode(), d.V2.GetMessage(), d.V2.GetI18NKey(), d.V2.GetRetryable(), int32(d.V2.GetFaultClass()))
	return fmt.Sprintf("⟨%s,%s,%d,%d,%d,%d,%s,%s⟩", literal(d.Enum), literal(d.Name), d.Number, d.Code, d.Default, d.Inferred, old, current)
}

func responseRows(xs []semantics.Response) string {
	rows := slices.Clone(xs)
	slices.SortFunc(rows, func(a, b semantics.Response) int {
		return cmp.Or(cmp.Compare(a.Enum, b.Enum), cmp.Compare(a.Name, b.Name))
	})
	return list(rows, func(r semantics.Response) string {
		return fmt.Sprintf("⟨%s,%s,%d,%s,%s,%s,%s,%s⟩", literal(r.Enum), literal(r.Name), r.Code, literal(r.Message),
			literal(r.Reason), literal(r.I18nKey), literal(r.Retryable), literal(r.FaultClass))
	})
}

// Backend and SDK probes supply their own enum identities, ordinals, codes
// and metadata. Reorder independent declarations only. Never deduplicate.
func faultRows(xs []semantics.Fault) string {
	rows := slices.Clone(xs)
	slices.SortFunc(rows, func(a, b semantics.Fault) int {
		return cmp.Or(cmp.Compare(a.Enum, b.Enum), cmp.Compare(a.Name, b.Name))
	})
	return list(rows, func(f semantics.Fault) string {
		return fmt.Sprintf("⟨%s,%s,%s,%d,%d,%d,%s,%s,%t,%d⟩", literal(f.Enum), literal(f.Name), literal(f.Reason), f.Number, f.Status, f.GRPCCode, literal(f.Message), literal(f.I18nKey), f.Retryable, f.FaultClass)
	})
}
