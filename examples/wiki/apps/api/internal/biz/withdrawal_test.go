package biz

import (
	"encoding/json"
	"testing"

	"example.com/wiki/internal/domain"
)

func TestWithdrawalUsesStructuredEvidence(t *testing.T) {
	w := &withdrawal{publicationPlan: planFor("test", &evolution{}), lost: map[string]bool{"doc": true}}
	for _, test := range []struct {
		name    string
		entries string
		fields  string
		touches bool
	}{
		{"ordinary quoted Markdown", `[{"text":"\u003e doc@1#p1"}]`, "[]", false},
		{"escaped reference", `[{"evidence":["doc\u00401#p1"]}]`, "[]", true},
		{"joint evidence", `[{"support":[{"required":["doc@1#p1"]}]}]`, "[]", true},
		{"scope", `[{"scopes":[{"context_evidence":["doc@1#field/f"]}]}]`, "[]", true},
		{"field", "[]", `[{"evidence":["doc@1#field/f"]}]`, true},
		{"other source", `[{"evidence":["anotherdoc@1#p1"]}]`, "[]", false},
		{"unreadable entry", "[", "[]", true},
	} {
		w.old["page"] = &domain.WikiPage{Archived: true, Entries: json.RawMessage(test.entries), AttributeFacts: json.RawMessage(test.fields)}
		if got := w.touchesPages(); got != test.touches {
			t.Errorf("%s: got %v", test.name, got)
		}
	}
}
