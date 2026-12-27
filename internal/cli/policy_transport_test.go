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
	dir := filepath.Join(root, "fixture")
	mustRunSF(t, root, sf, "new", dir, "--module", "example.com/fixture", "--target", "fullstack")
	for _, f := range []struct{ src, dst string }{
		{"../../proto/testdata/shared/v1/shared.proto", "proto/api/shared/v1/shared.proto"},
		{"../../proto/testdata/gateway/v1/gateway.proto", "proto/api/gateway/v1/gateway.proto"},
		{"testdata/policy/service.go", "internal/service/gateway.go"},
		{"testdata/policy/transport_test.go", "internal/server/policy_transport_test.go"},
	} {
		raw, err := os.ReadFile(filepath.FromSlash(f.src))
		if err != nil {
			t.Fatal(err)
		}
		writeEchoFile(t, dir, f.dst, string(raw))
	}
	mustRunSF(t, dir, sf, "generate")
	if out, err := runBin(dir, "go", "test", "-race", "-count=3", "-timeout=1m", "./internal/server"); err != nil {
		t.Fatalf("generated middleware failed under -race: %v\n%s", err, out)
	}
}
