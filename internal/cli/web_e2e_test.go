package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// An actual generated TypeScript client crosses the process boundary. Mock
// transports would miss missing routes, protocol adapters and policy bypasses.
func TestBrowserSDKAgainstBothTargets(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("requires real toolchains and POSIX shutdown signals")
	}
	sf := buildTestSF(t)
	for _, target := range []string{"fullstack", "typescript"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "sample")
			mustRunSF(t, root, sf, "new", dir, "--target", target)
			mustRunSF(t, dir, sf, "verify")
			if target == "typescript" {
				for _, path := range []string{"go.mod", "cmd", "internal"} {
					if _, err := os.Stat(filepath.Join(dir, path)); !os.IsNotExist(err) {
						t.Fatalf("unexpected %s", path)
					}
				}
			} else if _, err := os.Stat(filepath.Join(dir, "web/server")); !os.IsNotExist(err) {
				t.Fatal("Go target includes a Node application")
			}
			runGeneratedClient(t, sf, dir, "client.mjs")
		})
	}
}

// Both applications materialize the same new domain from a clean project.
// Update just the schema metadata and repeat generation before testing the
// generated client, so accidental dependencies on the CLI flags are visible.
func TestResourceStarterAgainstBothTargets(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("requires real toolchains and POSIX shutdown signals")
	}
	sf := buildTestSF(t)
	for _, target := range []string{"fullstack", "typescript"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "inventory")
			mustRunSF(t, root, sf, "new", dir, "--target", target, "--resource", "stock_item", "--fields", "label:string,available:bool,count:int64,release_date:timestamp")
			mustRunSF(t, dir, sf, "generate")
			for _, rel := range []string{"api/todo", "web/src/use-todos.ts", "web/server/todo.ts", "web/src/gen/todo"} {
				if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
					t.Fatalf("unrelated file %s", rel)
				}
			}
			const spec = "proto/api/stock_item/v1/stock_item.proto"
			body, err := os.ReadFile(filepath.Join(dir, spec))
			if err != nil {
				t.Fatal(err)
			}
			updated := strings.Replace(string(body), `owner: "core"`, `owner: "core"
    meta: { key: "title" value: "库存" }`, 1)
			updated = strings.Replace(updated, "filterable: true", `meta: { key: "label" value: "名称" } filterable: true`, 1)
			updated = strings.Replace(updated, "string label = 2 [", `string label = 2 [
    (google.api.field_behavior) = REQUIRED,
    (buf.validate.field) = {string: {min_len: 1, max_len: 100}, ignore: IGNORE_IF_ZERO_VALUE}, `, 1)
			updated = strings.Replace(updated, "int64 count = 4 [", "int64 count = 4 [(buf.validate.field).int64.gte = 0, ", 1)
			writeEchoFile(t, dir, spec, updated)
			// Remove all optional metadata after the business files exist.
			// Both starters must retain the empty public default on regeneration.
			const reasons = "proto/api/stock_item/v1/error_reason.proto"
			raw, err := os.ReadFile(filepath.Join(dir, reasons))
			if err != nil {
				t.Fatal(err)
			}
			bare := strings.Replace(string(raw), `(errors.code) = 400, (sf.arch.v2.error_contract) = {
    message: "invalid stock_item argument"
    i18n_key: "err.stock_item.invalid_argument"
  }`, `(errors.code) = 400`, 1)
			if bare == string(raw) {
				t.Fatal("missing invalid argument contract")
			}
			writeEchoFile(t, dir, reasons, bare)
			const ui = "web/src/main.tsx"
			original, err := os.ReadFile(filepath.Join(dir, ui))
			if err != nil {
				t.Fatal(err)
			}
			custom := string(original) + "\n// Customized in the application.\n"
			writeEchoFile(t, dir, ui, custom)
			mustRunSF(t, dir, sf, "verify")
			if body, err := os.ReadFile(filepath.Join(dir, ui)); err != nil || string(body) != custom {
				t.Fatalf("sf verify replaced the UI: %v", err)
			}
			runGeneratedClient(t, sf, dir, "resource.mjs")
		})
	}
}

func mustRunSF(t *testing.T, dir, sf string, args ...string) string {
	t.Helper()
	out, err := runBin(dir, sf, args...)
	if err != nil {
		t.Fatalf("sf %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func runGeneratedClient(t *testing.T, sf, dir, script string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	cmd := exec.CommandContext(ctx, sf, "dev")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), fmt.Sprintf("PORT=%d", port), "SF_HOST=127.0.0.1",
		"KRATOS_HTTP_ADDR="+addr, "KRATOS_GRPC_ADDR=127.0.0.1:0", "SF_DEV_LOCAL=1", "SF_TODO_TOKEN=",
		"SF_API_TOKEN=", "SF_DATABASE=../data/test.db", "SF_TODO_DB=../data/test.db", "KRATOS_DATABASE_SOURCE=./data/test.db")
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(20 * time.Second):
			cancel()
			<-done
			t.Error("sf dev did not stop")
		}
		if t.Failed() {
			t.Log(logs.String())
		}
	}()
	origin := "http://" + addr
	waitForDev(t, ctx, done, origin)
	runNodeScript(t, ctx, dir, script, "SF_TEST_ORIGIN="+origin)
}

func runNodeScript(t *testing.T, ctx context.Context, dir, name string, env ...string) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	client := exec.CommandContext(ctx, "node", "--input-type=module")
	client.Dir = filepath.Join(dir, "web")
	client.Stdin = bytes.NewReader(src)
	client.Env = append(os.Environ(), env...)
	if out, err := client.CombinedOutput(); err != nil {
		t.Fatalf("client: %v\n%s", err, out)
	}
}

func waitForDev(t *testing.T, ctx context.Context, done <-chan error, origin string) {
	t.Helper()
	client := &http.Client{Timeout: time.Second}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case err := <-done:
			t.Fatalf("sf dev stopped early: %v", err)
		case <-tick.C:
		}
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, origin, nil)
		if err != nil {
			t.Fatal(err)
		}
		if res, err := client.Do(r); err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
	}
}

// No Todo, SQL, go_package or Vite entry point. Validate both the first
// generation and the next one after the developer adds a service and edits code.
func TestTypeScriptFromSchema(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, Node.js and npm")
	}
	sf := buildTestSF(t)
	root, dir := t.TempDir(), t.TempDir()
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	writeEchoFile(t, root, "sf.yaml", "name: inventory\ntarget: typescript\ncodegen:\n  custom:\n    - name: view\n      template_dir: schema/custom_templates/view\n      out: web/src/catalog\n")
	writeEchoFile(t, root, "schema/custom_templates/view/__service__.ts.tmpl", "export const language = \"{{.Service.Cell.Deployment.Language}}\";\n")
	writeEchoFile(t, root, "schema/api/stock/v1/stock.proto", read("../../proto/testdata/stock/v1/stock.proto"))
	mustRunSF(t, root, sf, "verify", "--out", dir)
	for _, file := range []string{"web", "api", "third_party", "buf.lock", ".sf"} {
		if _, err := os.Stat(filepath.Join(root, file)); !os.IsNotExist(err) {
			t.Fatalf("schema directory polluted by %s", file)
		}
	}
	for _, file := range []string{"go.mod", "web/server/handlers/stock.v1.SecretService.ts", "web/src/gen/stock/v1/stock-SecretService_connectquery.ts"} {
		if _, err := os.Stat(filepath.Join(dir, file)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s", file)
		}
	}
	for _, file := range []string{"web/src/gen/sdk.ts", "web/src/gen/stock/v1/stock_pb.ts", "web/server/gen/registry.ts"} {
		if strings.Contains(read(filepath.Join(dir, file)), "SecretService") {
			t.Errorf("internal service appeared in %s", file)
		}
	}
	if !strings.Contains(read(filepath.Join(dir, "web/.build/src/catalog/stock.js")), "TARGET_LANGUAGE_TYPESCRIPT") {
		t.Fatal("custom templates must see the same deployment defaults and compile on the first run")
	}
	topology := read(filepath.Join(dir, "topology.json"))
	if !strings.Contains(topology, "stock.v1.SecretService") || !strings.Contains(topology, "TARGET_LANGUAGE_TYPESCRIPT") {
		t.Fatal(topology)
	}
	// A user-supplied plugin must keep its declared output and default language,
	// including when invoked by an executable with a different name than sf.
	const plan = "buf.gen.typescript.yaml"
	writeEchoFile(t, dir, plan, read(filepath.Join(dir, plan))+`
  - local: [sf, _plugin, template]
    out: generated/catalog
    strategy: all
    opt: dir=schema/custom_templates/view
`)
	const handler = "web/server/handlers/stock.v1.StockService.ts"
	source := read(filepath.Join(dir, handler))
	impl := strings.Replace(source, "throw new ConnectError(\"/stock.v1.StockService/GetStock\", Code.Unimplemented);", "return { id: _request.id, quantity: 42n };", 1)
	if impl == source {
		t.Fatal("missing typed stub")
	}
	writeEchoFile(t, dir, handler, impl)
	// Imported messages are needed by Protobuf-ES. An RPC merely sharing
	// their file is neither an application endpoint nor an SDK export.
	writeEchoFile(t, dir, "proto/third_party/shared/v1/row.proto", `syntax = "proto3";
package shared.v1;
message Row { string id = 1; }
service UnrelatedService { rpc Reset(Row) returns (Row); }
`)
	writeEchoFile(t, dir, "proto/api/catalog/v1/catalog.proto", `syntax = "proto3";
package catalog.v1;
import "shared/v1/row.proto";
service CatalogService { rpc Read(shared.v1.Row) returns (shared.v1.Row); }
`)
	mustRunSF(t, dir, sf, "add", "resource", "item", "--fields", "title:string")
	mustRunSF(t, dir, sf, "add", "cell", "mailbox")
	mustRunSF(t, dir, sf, "add", "cell", "buckets", "--paradigm", "sharded", "--shards", "4")
	mustRunSF(t, dir, sf, "add", "cell", "pricing", "--paradigm", "pipeline", "--workers", "3")
	mustRunSF(t, dir, sf, "verify")
	if !strings.Contains(read(filepath.Join(dir, "generated/catalog/stock.ts")), "TARGET_LANGUAGE_TYPESCRIPT") {
		t.Fatal("custom Buf plugin did not receive the Node application target")
	}
	if _, err := os.Stat(filepath.Join(dir, "web/src/gen/stock.ts")); !os.IsNotExist(err) {
		t.Fatal("custom Buf plugin was redirected into the browser SDK")
	}
	const imported = "web/src/gen/shared/v1/row_pb.ts"
	if !strings.Contains(read(filepath.Join(dir, imported)), "export const RowSchema") ||
		!strings.Contains(read(filepath.Join(dir, "web/src/gen/catalog/v1/catalog_pb.ts")), "RowSchema") {
		t.Fatal("missing imported request and response type")
	}
	for _, file := range []string{imported, "web/src/gen/sdk.ts", "web/server/gen/registry.ts", "topology.json"} {
		if strings.Contains(read(filepath.Join(dir, file)), "UnrelatedService") {
			t.Fatalf("unrelated imported service in %s", file)
		}
	}
	if read(filepath.Join(dir, handler)) != impl || !strings.Contains(read(filepath.Join(dir, "web/server/gen/registry.ts")), "item.v1.ItemService") {
		t.Fatal("regeneration did not preserve the implementation and register the new service")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	runNodeScript(t, ctx, dir, "stock.mjs", "SF_API_TOKEN=")
	// Removing a service must remove generated references but keep application
	// code available for the owner to migrate. Registry imports decide what
	// enters the server build.
	const kernel = "web/server/cells/mailbox.v1.MailboxService.ts"
	original := read(filepath.Join(dir, kernel))
	for _, name := range []string{"stock", "mailbox", "buckets", "pricing", "catalog"} {
		if err := os.Remove(filepath.Join(dir, "proto/api", name, "v1", name+".proto")); err != nil {
			t.Fatal(err)
		}
	}
	mustRunSF(t, dir, sf, "verify")
	for _, file := range []string{imported, "web/src/gen/stock/v1/stock_pb.ts", "web/server/gen/cells.ts", "web/server/gen/cell_runtime.ts"} {
		if _, err := os.Stat(filepath.Join(dir, file)); !os.IsNotExist(err) {
			t.Fatalf("deleted schema still present in %s", file)
		}
	}
	if read(filepath.Join(dir, kernel)) != original {
		t.Fatal("removed cell's kernel overwritten")
	}
	if read(filepath.Join(dir, handler)) != impl || strings.Contains(read(filepath.Join(dir, "web/server/gen/registry.ts")), "stock.v1.StockService") {
		t.Fatal("removed service still registered or user handler overwritten")
	}
}

// Introducing a primary CRUD contract into an existing Node application
// must not overwrite its UI, identity configuration or existing SQL store.
func TestAddPrimaryContractToNode(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("requires installed Node, Buf and a real HTTP server")
	}
	sf, root := buildTestSF(t), t.TempDir()
	app, src := filepath.Join(root, "app"), filepath.Join(root, "warehouse")
	mustRunSF(t, root, sf, "new", app, "--target", "typescript")
	mustRunSF(t, root, sf, "new", src, "--target", "typescript", "--schema-only", "--resource", "warehouse", "--fields", "title:string")
	if err := os.CopyFS(filepath.Join(app, "proto", "api"), os.DirFS(filepath.Join(src, "proto", "api"))); err != nil {
		t.Fatal(err)
	}
	web := filepath.Join(app, "web")
	read := func(file string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(web, file))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	keep := map[string]string{}
	for _, path := range []string{"server/config.ts", "src/main.tsx", "server/query.ts", "server/store.ts"} {
		keep[path] = read(path)
	}
	mustRunSF(t, app, sf, "generate")
	for path, before := range keep {
		if read(path) != before {
			t.Errorf("changed existing %s", path)
		}
	}
	writeEchoFile(t, web, "multiple.mjs", `
import assert from "node:assert/strict";
import { startServer } from "./.build/server/app.js";
import { createBrowserClients } from "./.build/src/gen/sdk.js";
import { resourceClient } from "./.build/src/gen/resource.js";
import { createConnectTransport } from "@connectrpc/connect-web";
const app = await startServer({ database: "mixed.db", port: 0, local: true,
  permissions: ["todo:read", "warehouse:read", "warehouse:write"] });
try {
  const baseUrl = "http://127.0.0.1:" + app.port + "/rpc";
  const opts = { headers: { "X-SF-Local": "1" } };
  const api = resourceClient(createConnectTransport({ baseUrl }));
  const item = await api.create({ title: "A" }, opts);
  assert.equal((await api.get(item.id, opts)).title, "A");
  const tasks = createBrowserClients({ baseUrl })["todo.v1.TodoService"];
  assert.equal((await tasks.listTodos({}, opts)).todos.length, 0);
  await api.remove(item.id, opts);
  assert.equal((await api.list("", opts)).items.length, 0);
} finally {
  await app.close();
}
`)
	if log, err := runBin(web, "node", "multiple.mjs"); err != nil {
		t.Fatalf("coexisting stores: %v\n%s", err, log)
	}
}
