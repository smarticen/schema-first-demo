package sfpolicy

import (
	"fmt"
	"strings"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
)

// A sensitive descendant taints its whole enclosing field. This also covers
// repeated messages, maps (via the synthetic entry type), oneofs and cycles
// without traversing user-controlled message graphs at request time.
func messageHasPII(msg *protogen.Message) bool {
	seen := make(map[*protogen.Message]bool)
	var visit func(*protogen.Message) bool
	visit = func(m *protogen.Message) bool {
		if m == nil || seen[m] {
			return false
		}
		seen[m] = true
		for _, f := range m.Fields {
			if sfopts.IsFieldPII(f.Desc) || visit(f.Message) {
				return true
			}
		}
		return false
	}
	return visit(msg)
}

func piiMessages(messages []*protogen.Message) []*protogen.Message {
	var found []*protogen.Message
	for _, m := range messages {
		if m.Desc.IsMapEntry() {
			continue
		}
		if messageHasPII(m) {
			found = append(found, m)
		}
		found = append(found, piiMessages(m.Messages)...)
	}
	return found
}

// Emit only field names and fixed redaction markers. Partial masks disclose
// short values and can split UTF-8, and unclassified fields may contain secrets.
func redactionMap(m *protogen.Message) string {
	var b strings.Builder
	b.WriteString("map[string]any{")
	for _, f := range m.Fields {
		if sfopts.IsFieldPII(f.Desc) || (f.Message != nil && messageHasPII(f.Message)) {
			fmt.Fprintf(&b, "%q: \"[REDACTED]\",", f.Desc.Name())
		}
	}
	b.WriteString("}")
	return b.String()
}
