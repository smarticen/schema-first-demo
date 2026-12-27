package cli_test

import (
	"fmt"
	"path/filepath"
	"testing"
)

// A service with the same name prefix and no grant requirements must never
// inherit the starter token or the local development identity.
func TestNodeStarterCredentials(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, npm and Node.js")
	}
	sf := buildTestSF(t)
	for _, s := range []struct{ domain, name, token string }{
		{"todo", "Todo", "SF_TODO_TOKEN"},
		{"stock_item", "StockItem", "SF_API_TOKEN"},
	} {
		t.Run(s.domain, func(t *testing.T) {
			root := t.TempDir()
			app := filepath.Join(root, "app")
			args := []string{"new", app, "--target", "typescript"}
			if s.domain != "todo" {
				args = append(args, "--resource", s.domain, "--fields", "title:string")
			}
			mustRunSF(t, root, sf, args...)
			writeEchoFile(t, app, "proto/api/"+s.domain+"/v1/extra.proto", fmt.Sprintf(`syntax = "proto3";
package %s.v1;
import "sf/arch/v2/arch.proto";
message Probe {}
service %sServiceExtra {
  rpc Inspect(Probe) returns (Probe) {
    option (sf.arch.v2.port) = { policy: { auth: {} } };
  }
}
`, s.domain, s.name))
			mustRunSF(t, app, sf, "generate")
			web := filepath.Join(app, "web")
			if s.domain == "todo" {
				if out, err := runBin(web, "node", "--test", "test/server.auth.test.mjs"); err != nil {
					t.Fatalf("credential checks: %v\n%s", err, out)
				}
			}
			out, err := runBin(web, "node", "--input-type=module", "-e", `
import assert from "node:assert/strict";
import { Code } from "@connectrpc/connect";
import { startServer } from "./.build/server/app.js";
import { createBrowserClients } from "./.build/src/gen/sdk.js";
const [, service, method, token] = process.argv;
process.env[token] = "probe";
process.env.SF_DEV_LOCAL = "1";
const { config } = await import("./.build/server/config.js");
const app = await startServer({ ...config, port: 0, database: ":memory:", audit() {} });
try {
  const clients = createBrowserClients({ baseUrl: "http://127.0.0.1:" + app.port + "/rpc" });
  const local = { "X-SF-Local": "1" };
  for (const headers of [local, { Authorization: "Bearer probe" }]) {
    await assert.rejects(clients[service][method]({}, { headers }), { code: Code.InvalidArgument });
    await assert.rejects(clients[service + "Extra"].inspect({}, { headers }), { code: Code.Unauthenticated });
  }
  for (const Authorization of ["", "Bearer wrong"]) {
    const headers = { ...local, Authorization };
    await assert.rejects(clients[service][method]({}, { headers }), { code: Code.Unauthenticated });
  }
} finally {
  await app.close();
}
`, s.domain+".v1."+s.name+"Service", "get"+s.name, s.token)
			if err != nil {
				t.Fatalf("generated credentials: %v\n%s", err, out)
			}
		})
	}
}
