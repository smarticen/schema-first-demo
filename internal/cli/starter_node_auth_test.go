package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A service with the same name prefix and no grant requirements must never
// inherit the starter token or the local development identity.
func TestNodeStarterCredentials(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, npm and Node.js")
	}
	sf, root := buildTestSF(t), t.TempDir()
	app := filepath.Join(root, "app")
	mustRunSF(t, root, sf, "new", app, "--target", "typescript", "--resource", "record", "--fields", "title:string")
	writeEchoFile(t, app, "proto/api/record/v1/extra.proto", `syntax = "proto3";
package record.v1;
import "sf/arch/v2/arch.proto";
option (sf.arch.v2.file_arch) = {
  roles: [
    { name: "record-user", permissions: ["record:read"] },
    { name: "manager", inherits: ["reader", "editor"], permissions: ["accounts:read"] },
    { name: "director", inherits: ["manager", "reader"] },
    { name: "reader", permissions: ["records:read"] },
    { name: "editor" }, { name: "owner" },
    { name: "__proto__", permissions: ["special"] }
  ]
};
message Probe { string tenant_id = 1; }
service RecordServiceExtra {
  rpc Inspect(Probe) returns (Probe) {
    option (sf.arch.v2.port) = { policy: { auth: {} } };
  }
  rpc Unmarked(Probe) returns (Probe);
  rpc Open(Probe) returns (Probe) {
    option (sf.arch.v2.port) = { policy: { auth: { public: true } } };
  }
  rpc Derived(Probe) returns (Probe) {
    option (sf.arch.v2.port) = { policy: { auth: {
      permissions: ["records:read", "accounts:read"]
      roles: ["editor"]
    } } };
  }
  rpc Scoped(Probe) returns (Probe) {
    option (sf.arch.v2.port) = { policy: { auth: {
      permissions: ["records:read", "accounts:read"]
      roles: ["owner", "editor"]
      scope_field: "tenant_id"
    } } };
  }
}
`)
	// A production callback can bind only an id and roles. The generated
	// middleware fills in the permission lists from the same schema.
	writeEchoFile(t, app, "web/server/role-provider.ts", `import type { AuthOptions } from "./auth.js";
export const authenticate: AuthOptions["authenticate"] = async () => ({ id: "u", roles: ["director"] });
`)
	mustRunSF(t, app, sf, "generate")
	script, err := os.ReadFile("../../tests/web/credentials.mjs")
	if err != nil {
		t.Fatal(err)
	}
	client := exec.CommandContext(t.Context(), "node", "--input-type=module")
	client.Dir = filepath.Join(app, "web")
	client.Stdin = bytes.NewReader(script)
	if out, err := client.CombinedOutput(); err != nil {
		t.Fatalf("credential checks: %v\n%s", err, out)
	}
}
