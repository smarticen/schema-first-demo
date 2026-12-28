package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise user templates and extensions through successive service changes.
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
	writeEchoFile(t, root, "sf.yaml", "name: fixture\ntarget: typescript\ncodegen:\n  custom:\n    - name: view\n      template_dir: schema/custom_templates/view\n      out: web/src/catalog\n")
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
