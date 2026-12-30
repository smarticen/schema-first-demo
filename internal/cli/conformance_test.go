package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This test deliberately edits generated files after the last generation.
// Running verify again would overwrite the very evidence we need to reject.
func TestFullstackTranslationValidation(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Go, Node and Lean")
	}
	if _, err := exec.LookPath("lake"); err != nil {
		t.Skip("requires Lean")
	}
	sf, root := buildTestSF(t), t.TempDir()
	src, app, certificate := filepath.Join(root, "source"), filepath.Join(root, "app"), filepath.Join(root, "Application.lean")
	run := func(args ...string) string {
		t.Helper()
		log, err := runBin(root, sf, args...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, log)
		}
		return log
	}
	run("new", src, "--target", "fullstack", "--schema-only", "--resource", "book", "--fields", "title:string", "--module", "example.org/fleet")
	run("add", "pipeline", "frames", "--stages", "decode:2,gray:4,collect:1", "--capacity", "32", "--dir", src)
	source := filepath.Join(src, "proto/api/book/v1/book.proto")
	body, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	body = bytes.Replace(body, []byte("idempotent: true"), []byte(`idempotent: true
        transaction: "tx"
        retry: {max_attempts: 3 initial_backoff_ms: 25 max_backoff_ms: 250}
        compensation_method: "DeleteBook"`), 1)
	if err := os.WriteFile(source, body, 0644); err != nil {
		t.Fatal(err)
	}
	faultFile := filepath.Join(src, "proto/api/book/v1/error_reason.proto")
	faultBody, err := os.ReadFile(faultFile)
	if err != nil {
		t.Fatal(err)
	}
	faultBody = bytes.Replace(faultBody, []byte(`i18n_key: "err.book.not_found"`), []byte(`i18n_key: "err.book.not_found"
    retryable: true
    fault_class: FAULT_CLASS_TRANSIENT`), 1)
	if err = os.WriteFile(faultFile, faultBody, 0644); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(root, "evidence")
	run("verify", "--no-quality", "--dir", src, "--out", app)
	log := run("prove", "--dir", src, "--generated", app, "--require-pipeline", "--require-bindings", "--out", certificate, "--evidence-out", bundle)
	if !strings.Contains(log, "registered RPCs=5, SDK=5, browser=5, wired pipelines=1") {
		t.Fatal(log)
	}
	check := []string{"prove", "--dir", src, "--generated", app, "--require-pipeline", "--check", certificate}
	if !strings.Contains(run(append(check, "--check-evidence", bundle)...), "Saved evidence matches") {
		t.Fatal("did not compare the archived reports against a fresh observation")
	}
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("raw report and verifier replacement", func(t *testing.T) {
		args := append(check, "--check-evidence", bundle)
		for _, file := range []string{"go.json", "client-wire.json", "Obligations.lean"} {
			path := filepath.Join(bundle, file)
			data := read(path)
			write(path, []byte("def main : IO Unit := IO.println \"SfCore checked 0\"\n"))
			out, err := runBin(root, sf, args...)
			write(path, data)
			if err == nil || !strings.Contains(out, "evidence differs from fresh check: "+file) {
				t.Fatalf("unverified %s: %v\n%s", file, err, out)
			}
		}
	})
	good := read(certificate)
	for _, term := range []string{"theorem routed", "Proof sources SHA-256", `⟨"tx",3,25,250,"DeleteBook"⟩`, "chain0Emitted", "chain0Corresponds", "serverMatches", "sdkMatches", "browserMatches", "theorem callable", "schemaValid", "backendMatches", "clientMatches", "theorem interoperable", "theorem serverTyped", "theorem wiring", "theorem realized", "theorem coverage", "theorem errorsAgree", "theorem connectAgree", "theorem redacted", `"err.book.not_found","true","2"⟩`, `"err.book.not_found",true,2⟩`} {
		if !bytes.Contains(good, []byte(term)) {
			t.Fatalf("missing %s", term)
		}
	}
	t.Run("SDK message changed without descriptor drift", func(t *testing.T) {
		web := filepath.Join(app, "web")
		path := filepath.Join(web, "src/gen/sdk.ts")
		before := read(path)
		after := bytes.Replace(before, []byte("book not found"), []byte("book missing"), 1)
		if bytes.Equal(before, after) {
			t.Fatal("missing SDK error contract")
		}
		build := func() {
			if out, err := runBin(web, "node", "node_modules/typescript/bin/tsc", "--project", "tsconfig.json"); err != nil {
				t.Fatalf("recompile: %v\n%s", err, out)
			}
		}
		t.Cleanup(func() { write(path, before); build() })
		write(path, after)
		build()
		if out, err := runBin(root, sf, check...); err == nil || !strings.Contains(out, "does not match the current application proof") {
			t.Fatalf("accepted changed SDK error table: %v\n%s", err, out)
		}
	})
	const runtime = "app/internal/biz/arch_runtime_gen.go"
	for _, tc := range []struct{ name, path, from, to, reason string }{
		{"stale model", "source/proto/api/book/v1/book.proto", "string title = 2", "string caption = 2", "materialized model"},
		{"changed persisted status", "source/proto/api/book/v1/book.proto", "BOOK_STATUS_ACTIVE = 1", "BOOK_STATUS_ACTIVE = 3", "BOOK_STATUS_ACTIVE = 1"},
		{"topology", "app/topology.json", `"parallelism": 2`, `"parallelism": 3`, "topology.json"},
		{"source port", "app/topology.json", `"source_port": "out"`, `"source_port": "off"`, "topology.json"},
		{"state access", "app/topology.json", "STATE_ACCESS_MODE_EXTERNAL_STORE", "STATE_ACCESS_MODE_STATELESS", "execution contract"},
		{"wrong callback", runtime, `"frames.v1.FramesDecodeService", step0`, `"frames.v1.FramesDecodeService", step1`, "wrong callback"},
		{"different workers", runtime, "pipelineNext(link0, 2, 32", "pipelineNext(link0, 3, 32", "stage 0"},
		{"wrong next capacity", runtime, "pipelineNext(link0, 2, 32", "pipelineNext(link0, 2, 33", "stage 1"},
		{"off by one in queue", runtime, "make(chan any, capacity-1)", "make(chan any, capacity)", "checked built-in Go runtime"},
		{"queue admission", "app/internal/biz/arch_lifecycle_gen.go", "case q.data <- value:", "case q.data <- value: return ErrArchClosed", "checked built-in Go runtime"},
		{"grpc service removed", "app/internal/server/register_gen.go", "bookv1.RegisterBookServiceServer(srv, r.book)", "", "not registered"},
		{"removed middleware", "app/internal/server/register_gen.go", "r.bookMiddleware(),", "", "missing policy middleware"},
		{"lost compensation", "app/api/book/v1/book_policy.pb.go", `"DeleteBook"`, `"GetBook"`, "policy differs"},
		{"auth drift", "app/api/book/v1/book_policy.pb.go", "book:write", "book:admin", "policy differs"},
		{"auth bypass", "app/api/book/v1/book_policy.pb.go", "if !policy.Public {", "if false && !policy.Public {", "policy execution"},
		{"RBAC bypass", "app/api/book/v1/book_policy.pb.go", "if !slices.Contains(p.Permissions, perm) {", "if false && !slices.Contains(p.Permissions, perm) {", "policy execution"},
		{"validation before auth", "app/internal/server/register_gen.go", "append(chain, validateAfterAuth(v))", "append(chain, v)", "policy execution"},
		{"early extra validator", "app/internal/server/grpc.go", "registrar.requestChain(", "registrar.requestChain(validate.Validator(validateRequest(protoValidator)), ", "input validation"},
		{"policy skipped validation", "app/api/book/v1/book_policy.pb.go", "if cfg.Validate != nil {", "if false && cfg.Validate != nil {", "policy execution"},
		{"detached validator", "app/internal/server/http.go", "validate.Validator(validateRequest(protoValidator))", "validate.Validator(func(any) error { return nil })", "input validation"},
		{"empty validator", "app/internal/server/validator_gen.go", "return protoValidator.Validate(msg)", "return nil", "built-in Go adapter"},
		{"lost errors metadata", "app/api/book/v1/error_reason_error_helpers.pb.go", "err.book.not_found", "err.book.unknown", "DefaultErrorBookNotFound"},
		{"getter hides field", "app/api/book/v1/book.pb.go", "return x.Title", `return ""`, "generated Go binding"},
		{"connect wrong handler", "app/internal/server/connect_gen.go", "r.book.GetBook)", "r.book.ListBooks)", "Connect binding"},
		{"rest operation", "app/api/book/v1/book_http.pb.go", "http.SetOperation(ctx, OperationBookServiceCreateBook)", "http.SetOperation(ctx, OperationBookServiceListBooks)", "REST binding"},
		{"compiled Go field", "app/api/book/v1/book.pb.go", `title\x18`, `tible\x18`, "message Book differs"},
		{"certificate weakened", "Application.lean", "theorem chain0Emitted", "theorem ignoredObservation", "does not match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(root, tc.path)
			before := read(path)
			if !bytes.Contains(before, []byte(tc.from)) {
				t.Fatalf("missing mutation site %s in %s", tc.from, path)
			}
			after := bytes.Replace(before, []byte(tc.from), []byte(tc.to), 1)
			write(path, after)
			t.Cleanup(func() { write(path, before) })
			output, err := runBin(root, sf, check...)
			if err == nil || !strings.Contains(output, tc.reason) {
				t.Errorf("expected %s: %v\n%s", tc.reason, err, output)
			}
			if !bytes.Equal(read(path), after) {
				t.Error("probe modified inspected input")
			}
			if path != certificate && !bytes.Equal(read(certificate), good) {
				t.Error("probe published a failed certificate")
			}
		})
	}
}
