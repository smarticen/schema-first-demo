package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"schema-first-demo/internal/cli"
)

// One clean input directory, including a pipeline. There is deliberately
// no sf new, sf.yaml, go_package, database, npm manifest or application code.
func TestProtoOnlyApplications(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and verifies all three generated applications")
	}
	sf := buildTestSF(t)
	root := t.TempDir()
	model := filepath.Join(root, "inventory")
	if err := os.CopyFS(model, os.DirFS("../../examples/inventory")); err != nil {
		t.Fatal(err)
	}
	before := listFilesRel(t, model)
	if len(before) != 3 {
		t.Fatalf("expected only the business, error and pipeline protos, got %v", before)
	}
	read := func(base, rel string) []byte {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(base, rel))
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	for _, f := range before {
		if !strings.HasSuffix(f, ".proto") || bytes.Contains(read(model, f), []byte("go_package")) {
			t.Fatalf("unexpected language-specific model input %s", f)
		}
	}
	for _, target := range []string{"go", "typescript", "fullstack"} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(root, target)
			mustRunSF(t, model, sf, "verify", "--target", target, "--out", out)
			cfg, err := cli.LoadConfig(out)
			if err != nil || cfg.Target != target {
				t.Fatalf("output target: %v %v", cfg, err)
			}
			for _, absent := range []string{"api/todo", "web/server/todo.ts", "web/src/use-todos.ts"} {
				if _, err := os.Stat(filepath.Join(out, absent)); !os.IsNotExist(err) {
					t.Fatalf("unrelated sample in %s", absent)
				}
			}
			if !bytes.Contains(read(out, "topology.json"), []byte("frames.v1.FramesDecodeService")) {
				t.Fatal("missing pipeline")
			}
			if target != "go" {
				read(out, "web/src/gen/resource.ts")
				read(out, "web/dist/index.html")
			}
			if target == "typescript" {
				read(out, "web/server/gen/registry.ts")
				if _, err := os.Stat(filepath.Join(out, "go.mod")); !os.IsNotExist(err) {
					t.Fatal("unexpected Go project")
				}
				return
			}
			if cfg.DB != "sqlite" || cfg.GoModule != "example.com/inventory" {
				t.Fatal(cfg)
			}
			read(out, "cmd/server/wire_gen.go")
			migration := "internal/data/sql/migrations/001_create_stock_items.sql"
			first := read(out, migration)
			if !bytes.Contains(first, []byte("display_name")) {
				t.Fatal("ignored column alias")
			}
			if target == "go" {
				// Use our executable as a real local Buf plugin and compare
				// it with the corresponding fresh CLI output, byte for byte.
				plan := "version: v2\nplugins:\n  - local: [" + strconv.Quote(filepath.ToSlash(sf)) + ", _plugin, go]\n    out: independent\n    strategy: all\n    opt: go_module=example.com/inventory\n"
				cmd := exec.Command("buf", "generate", "proto/api", "--template", plan)
				cmd.Dir = out
				if log, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("buf: %v\n%s", err, log)
				}
				independent := filepath.Join(out, "independent")
				files := listFilesRel(t, independent)
				if !slices.Contains(files, "internal/biz/stock_item.go") {
					t.Fatal(files)
				}
				for _, f := range files {
					if !bytes.Equal(read(independent, f), read(out, f)) {
						t.Errorf("standalone and in-process Go plugins differ for %s", f)
					}
				}
				if err := os.RemoveAll(independent); err != nil {
					t.Fatal(err)
				}
				const handler = "internal/service/stock_item.go"
				userCode := append(read(out, handler), []byte("\n// application-owned\n")...)
				writeEchoFile(t, out, handler, string(userCode))
				mustRunSF(t, model, sf, "generate", "--target", target, "--out", out)
				if !bytes.Equal(first, read(out, migration)) || !bytes.Equal(userCode, read(out, handler)) {
					t.Fatal("regeneration rewrote history or user code")
				}
			}
		})
	}
	if !slices.Equal(before, listFilesRel(t, model)) {
		t.Fatal("generated into the source directory")
	}
	for _, file := range before {
		if !bytes.Equal(read(model, file), read("../../examples/inventory", file)) {
			t.Fatalf("modified %s", file)
		}
	}
}
