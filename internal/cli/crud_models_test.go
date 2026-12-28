package cli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"schema-first-demo/internal/cli"
)

const modelFile = "proto/model/fixture/v1/fixture.proto"
const compactModel = `syntax = "proto3";
package fixture.v1;
import "google/api/resource.proto";
import "sf/arch/v2/arch.proto";
message Entry {
  option (google.api.resource).type = "test.example.com/Entry";
  string title = 7;
  string parent_id = 8 [(google.api.resource_reference).type = "test.example.com/Parent", (sf.arch.v2.field_contract).column = "parent_key"];
}
message Parent {
  option (google.api.resource).type = "test.example.com/Parent";
  string name = 1;
}
`

func TestCRUDModelBreaking(t *testing.T) {
	sf := buildTestSF(t)
	src := t.TempDir()
	writeEchoFile(t, src, modelFile, compactModel)
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "proto/model"},
		{"-c", "user.name=Schema Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "model"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		if log, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git: %v %s", err, log)
		}
	}
	args := []string{"lint", "--target", "typescript", "--breaking"}
	mustRunSF(t, src, sf, args...)
	writeEchoFile(t, src, modelFile, strings.Replace(compactModel, "title = 7", "title = 9", 1))
	if out, err := runBin(src, sf, args...); err == nil || !strings.Contains(out, "title") {
		t.Fatalf("breaking check did not detect loss of title#7: %v %s", err, out)
	}
}

// The same two declarations cover inferred layouts, cross-resource references
// and the equivalence between local Buf plugins and the CLI.
func TestProtoOnlyApplications(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and verifies all three generated targets")
	}
	sf := buildTestSF(t)
	src := filepath.Join(t.TempDir(), "fixture")
	writeEchoFile(t, src, modelFile, compactModel)
	read := func(dir, file string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, target := range []string{"go", "typescript", "fullstack"} {
		t.Run(target, func(t *testing.T) {
			out := t.TempDir()
			mustRunSF(t, src, sf, "verify", "--target", target, "--out", out)
			cfg, err := cli.LoadConfig(out)
			if err != nil || cfg.Target != target {
				t.Fatalf("output target: %v %v", cfg, err)
			}
			const contract = "proto/api/entry/v1/entry.proto"
			api := read(out, contract)
			if !strings.Contains(api, "string title = 7") || !strings.Contains(api, "string id = 10001") {
				t.Fatal("expanded API changed field numbers")
			}
			if target != "go" {
				if !strings.Contains(read(out, "web/src/gen/resource.ts"), `reference: { name: "parent", table: "parents"`) {
					t.Fatal("missing relationship in the browser SDK")
				}
				read(out, "web/dist/index.html")
			}
			if target == "typescript" {
				read(out, "web/server/gen/registry.ts")
				if _, err := os.Stat(filepath.Join(out, "go.mod")); !os.IsNotExist(err) {
					t.Fatal("unexpected Go project")
				}
				edited := map[string]string{}
				for _, file := range []string{"web/src/main.tsx", "web/server/config.ts"} {
					edited[file] = read(out, file) + "\n// Application customization\n"
					writeEchoFile(t, out, file, edited[file])
				}
				mustRunSF(t, src, sf, "generate", "--target", target, "--out", out)
				for file, want := range edited {
					if read(out, file) != want {
						t.Errorf("regeneration replaced %s", file)
					}
				}
				return
			}
			if cfg.DB != "sqlite" || cfg.GoModule != "example.com/fixture" {
				t.Fatal(cfg)
			}
			read(out, "cmd/server/wire_gen.go")
			const migration = "internal/data/sql/migrations/001_create_resources.sql"
			sql := read(out, migration)
			if !strings.Contains(sql, "parent_key") || !strings.Contains(sql, "parents") {
				t.Fatal("missing column or target table")
			}
			if target == "fullstack" {
				if _, err := os.Stat(filepath.Join(out, "web/server")); !os.IsNotExist(err) {
					t.Fatal("Go target includes a Node server")
				}
				return
			}
			for _, plugin := range []struct{ name, input, expected, required, opt string }{
				{"crud", "proto/model", "proto/api", "entry/v1/entry.proto", ""},
				{"go", "proto/api", ".", "internal/biz/entry.go", "    opt: go_module=" + cfg.GoModule},
			} {
				plan := fmt.Sprintf("version: v2\nplugins:\n  - local: [%q, _plugin, %s]\n    out: .\n    strategy: all\n%s\n", filepath.ToSlash(sf), plugin.name, plugin.opt)
				dest := t.TempDir()
				args := []string{"generate", plugin.input, "--template", plan, "--output", dest}
				if plugin.name == "crud" {
					args = append(args, "--config", "buf.model.yaml")
				}
				if log, err := runBin(out, "buf", args...); err != nil {
					t.Fatalf("buf %s: %v %s", plugin.name, err, log)
				}
				files := listFilesRel(t, dest)
				if !slices.Contains(files, plugin.required) {
					t.Fatal(files)
				}
				for _, file := range files {
					if read(dest, file) != read(out, filepath.Join(plugin.expected, file)) {
						t.Errorf("standalone %s plugin differs for %s", plugin.name, file)
					}
				}
			}
			const handler = "internal/service/entry.go"
			edited := read(out, handler) + "\n// Handwritten hook\n"
			writeEchoFile(t, out, handler, edited)
			mustRunSF(t, src, sf, "generate", "--target", target, "--out", out)
			if read(out, handler) != edited || read(out, migration) != sql {
				t.Fatal("regeneration rewrote user code or migration history")
			}
			manual := api + "\n// Local edit\n"
			writeEchoFile(t, out, contract, manual)
			if log, err := runBin(src, sf, "generate", "--target", target, "--out", out); err == nil || !strings.Contains(log, "local edits") || read(out, contract) != manual {
				t.Fatalf("local edit not protected: %v %s", err, log)
			}
		})
	}
	if got := listFilesRel(t, src); !slices.Equal(got, []string{modelFile}) || read(src, modelFile) != compactModel {
		t.Fatalf("modified proto-only source: %v", got)
	}
}
