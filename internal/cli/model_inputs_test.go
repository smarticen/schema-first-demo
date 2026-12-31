package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sftopology"
)

func TestModelInputClosure(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	root := t.TempDir()
	putFixture(t, root, "sf.yaml", "name: inventory\ntarget: typescript\n")
	putFixture(t, root, "proto/third_party/common/v1/row.proto", `syntax = "proto3";
package common.v1;
option go_package = "example.org/common/v1;v1";
message Row { string id = 1; }
service LookupService { rpc Get(Row) returns (Row); }
service UnusedService { rpc List(Row) returns (Row); }
`)
	putFixture(t, root, "proto/api/local/v1/local.proto", `syntax = "proto3";
package local.v1;
import "common/v1/row.proto";
import "sf/arch/v2/arch.proto";
option (sf.arch.v2.file_arch) = {
  manifest: { topology: { channels: [{
    id: "lookup"
    src: { cell: "local.v1.ExportService" port: "lookup_call" }
    dst: { cell: "common.v1.LookupService" port: "Get" }
    interaction: INTERACTION_KIND_SYNC_RPC
    transport: WIRE_TRANSPORT_GRPC
    message_type: "common.v1.Row"
  }] } }
};
message Result { common.v1.Row row = 1; }
service ExportService {
  option (sf.arch.v2.cell) = { depends_on: ["common.v1.LookupService"] };
  rpc Get(common.v1.Row) returns (Result) {
    option (sf.arch.v2.port) = { policy: { auth: {} } };
  }
}
`)
	if err := lintProject(root, false, true); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	if err := materializeSchemaDir(root, work, cfg); err != nil {
		t.Fatal(err)
	}
	fds, err := buildAPIDescriptors(work, buildToolEnv())
	if err != nil {
		t.Fatal(err)
	}
	lang := v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	include := apiInputs(root)
	model, err := codegen.ParseDescriptors(codegen.Options{GoModule: "example.org/inventory", IncludeFile: include, DefaultLanguage: lang}, fds)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Services) != 1 || model.Services[0].FullName != "local.v1.ExportService" || len(model.Arch.Cells) != 2 || !model.Arch.AllMessages["common.v1.Row"] {
		t.Fatal("confused the files to generate with the descriptors needed for resolution")
	}
	gen, err := (codegen.Options{IncludeFile: include, DefaultLanguage: lang}).NewPlugin(fds)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := sftopology.ProjectReference(gen, model.Arch)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs.Services) != 2 || len(docs.Models["common.v1.Row"]) != 1 {
		t.Fatalf("unexpected docs scope %+v", docs.Services)
	}
}

func TestModelInputsOnlyOwnSyncedContracts(t *testing.T) {
	source, app := t.TempDir(), t.TempDir()
	putFixture(t, source, "proto/api/v1/app.proto", "message A {}")
	putFixture(t, source, "proto/api/README.md", "source")
	hand := putFixture(t, app, "proto/api/README.md", "do not replace")
	putFixture(t, source, "proto/third_party/shared/v1/row.proto", "message Row {}")
	path := filepath.Join(app, "proto/third_party/shared/v1/row.proto")
	if err := syncModelInputs(source, app); err != nil {
		t.Fatal(err)
	}
	if fixtureContent(t, hand) != "do not replace" || fixtureContent(t, path) != "message Row {}" {
		t.Fatal("copied unrelated files")
	}
	if err := os.RemoveAll(filepath.Join(source, "proto/third_party")); err != nil {
		t.Fatal(err)
	}
	if err := syncModelInputs(source, app); err != nil {
		t.Fatal(err)
	}
	if fileExists(path) {
		t.Fatal("stale imported descriptor")
	}
	putFixture(t, source, "proto/third_party/sf/arch/v2/arch.proto", "message Shadow {}")
	if err := syncModelInputs(source, app); err == nil || !strings.Contains(err.Error(), "duplicate built-in") {
		t.Fatalf("conflicting option schema accepted: %v", err)
	}
}

func TestConfigurationSourceOwnership(t *testing.T) {
	cfg := &ProjectConfig{GoModule: "example.com/fixture", DB: dbNone}
	source, out := t.TempDir(), t.TempDir()
	const path = "proto/conf/conf.proto"
	putFixture(t, source, "proto/api/v1/app.proto", "message A {}")
	if err := syncConfigProtos(source, out, cfg); err != nil {
		t.Fatal(err)
	}
	defaults := fixtureContent(t, filepath.Join(out, path))
	putFixture(t, source, path, "message Custom {}")
	putFixture(t, source, "proto/conf/manual.go", "schema-owned code")
	hand := putFixture(t, out, "proto/conf/manual.go", "application code")
	if err := syncConfigProtos(source, out, cfg); err != nil {
		t.Fatal(err)
	}
	if fixtureContent(t, hand) != "application code" || fixtureContent(t, filepath.Join(out, path)) != "message Custom {}" {
		t.Fatal("incorrect synchronization of configuration contracts")
	}
	if err := os.RemoveAll(filepath.Join(source, "proto/conf")); err != nil {
		t.Fatal(err)
	}
	if err := syncConfigProtos(source, out, cfg); err != nil || fixtureContent(t, filepath.Join(out, path)) != defaults {
		t.Fatalf("default configuration not restored: %v", err)
	}
	manual := putFixture(t, out, path, "message Edited {}")
	if err := syncConfigProtos(source, out, cfg); err == nil || fixtureContent(t, manual) != "message Edited {}" {
		t.Fatal("default configuration overwrote local changes")
	}
	unowned := t.TempDir()
	previous := putFixture(t, unowned, path, "message Local {}")
	if err := syncConfigProtos(source, unowned, cfg); err != nil || fixtureContent(t, previous) != "message Local {}" {
		t.Fatal("unowned configuration changed")
	}
}

func TestApplicationSQLInputs(t *testing.T) {
	source, out := t.TempDir(), t.TempDir()
	putFixture(t, source, "sf.yaml", "name: echo\ngo_module: example.org/echo\ndb: sqlite\n")
	putFixture(t, source, "proto/api/echo/v1/echo.proto", rawService)
	base := filepath.Join(source, "schema/sql")
	files := map[string]string{
		"migrations/001_notes.sql": "CREATE TABLE notes (id integer PRIMARY KEY);\n",
		"queries/notes.sql":        "-- name: ListNotes :many\nSELECT id FROM notes;\n",
		"sqlc_schema.sql":          "-- sqlc declarations\n",
		"crud-model.json":          "{}\n",
	}
	for name, contents := range files {
		putFixture(t, base, name, contents)
	}
	putFixture(t, base, "drafts/private.sql", "scratch")
	if _, err := atlas(source, "migrate", "hash", "--dir", migrationURL(filepath.Join(base, "migrations"))); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := materializeSchemaDir(source, out, cfg); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(out, "internal/data/sql")
	for name, contents := range files {
		if fixtureContent(t, filepath.Join(target, name)) != contents {
			t.Errorf("changed SQL input %s", name)
		}
	}
	if dirExists(filepath.Join(target, "drafts")) {
		t.Fatal("copied unrelated SQL files")
	}
}
