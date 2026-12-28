package cli_test

import (
	"os"
	"path/filepath"
	"testing"
)

// A single generated middleware instance must protect the same operation on
// REST, gRPC and Connect, even when the input belongs to another package.
func TestGeneratedPolicyAcrossTransports(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, Go, Node.js and npm")
	}
	sf := buildTestSF(t)
	root := t.TempDir()
	model, dir := filepath.Join(root, "model"), filepath.Join(root, "app")
	for _, f := range []struct{ src, root, dst string }{
		{"../../proto/testdata/shared/v1/shared.proto", model, "proto/api/shared/v1/shared.proto"},
		{"../../proto/testdata/gateway/v1/gateway.proto", model, "proto/api/gateway/v1/gateway.proto"},
		{"testdata/policy/service.go", dir, "internal/service/gateway.go"},
		{"testdata/policy/transport_test.go", dir, "internal/server/policy_transport_test.go"},
	} {
		raw, err := os.ReadFile(filepath.FromSlash(f.src))
		if err != nil {
			t.Fatal(err)
		}
		writeEchoFile(t, f.root, f.dst, string(raw))
	}
	mustRunSF(t, model, sf, "generate", "--target", "fullstack", "--out", dir)
	if out, err := runBin(dir, "go", "test", "-race", "-count=3", "-timeout=1m", "./internal/server"); err != nil {
		t.Fatalf("generated middleware failed under -race: %v\n%s", err, out)
	}
}
