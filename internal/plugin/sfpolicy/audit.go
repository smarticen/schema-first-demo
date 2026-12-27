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

func emitRedactor(g *protogen.GeneratedFile, m *protogen.Message) {
	g.P("// Redact", m.GoIdent.GoName, " returns a log-safe summary without raw request values.")
	g.P("func Redact", m.GoIdent.GoName, "(msg *", m.GoIdent, ") map[string]any {")
	g.P("if msg == nil { return nil }")
	g.P("return ", redactionMap(m))
	g.P("}")
	g.P()
}

func emitAudit(g *protogen.GeneratedFile, f *protogen.File, sp servicePolicy) {
	timePkg := protogen.GoImportPath("time")
	g.P("if policy.AuditLog && cfg.Logger != nil {")
	g.P("start := ", timePkg.Ident("Now"), "()")
	g.P("var reqRedacted any")
	seen := map[protogen.GoIdent]bool{}
	for _, mp := range sp.methods {
		if !mp.opts.AuditLog || !mp.inputPII || seen[mp.input.GoIdent] {
			continue
		}
		if len(seen) == 0 {
			g.P("switch r := req.(type) {")
		}
		seen[mp.input.GoIdent] = true
		g.P("case *", mp.input.GoIdent, ":")
		if mp.input.Desc.ParentFile().Path() == f.Desc.Path() {
			g.P("reqRedacted = Redact", mp.input.GoIdent.GoName, "(r)")
		} else {
			// Imported .proto files may have only protoc-gen-go output.
			g.P("if r != nil { reqRedacted = ", redactionMap(mp.input), " }")
		}
	}
	if len(seen) > 0 {
		g.P("}")
	}
	// Install before authentication and response caching, so denied requests,
	// cache hits and cancellations cannot bypass a method's audit policy.
	g.P("defer func() {")
	g.P("failure := recover()")
	g.P("cfg.Logger.Info(\"audit\", \"operation\", tr.Operation(), \"actor\", principal.ID, \"duration_ms\", ",
		timePkg.Ident("Since"), "(start).Milliseconds(), \"ok\", failure == nil && policyErr == nil, \"request\", reqRedacted)")
	g.P("if failure != nil { panic(failure) }")
	g.P("}()")
	g.P("}")
}
