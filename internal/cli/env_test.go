package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
)

const bufProtovalidateDep = "buf.build/bufbuild/protovalidate"

func TestBufTemplateDependencies(t *testing.T) {
	for _, name := range []string{"kratos-layout/buf.yaml", "typescript/buf.yaml", "codegen/proto/buf.model.yaml.tmpl"} {
		raw, err := templates.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct{ Deps []string }
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, dep := range []string{"buf.build/googleapis/googleapis", bufProtovalidateDep} {
			if !slices.Contains(cfg.Deps, dep) {
				t.Errorf("%s missing %s", name, dep)
			}
		}
	}
}

func TestPreserveProjectBufConfig(t *testing.T) {
	for _, tc := range []struct{ name, config string }{
		{"custom", "version: v2\n# Local validation schemas\ndeps: [buf.build/googleapis/googleapis]\n"},
		{"absent", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "buf.yaml")
			if tc.config != "" {
				if err := os.WriteFile(path, []byte(tc.config), 0644); err != nil {
					t.Fatal(err)
				}
			}
			files := []resourceFile{{path: filepath.Join(dir, "proto/api/item.proto")}}
			if err := createResourceFiles(dir, files); err != nil {
				t.Fatal(err)
			}
			updated := false
			run := modelRunner(func(_ string, _ []string, name string, args ...string) error {
				if name != "buf" || !slices.Equal(args, []string{"dep", "update"}) {
					t.Fatalf("unexpected command %s %v", name, args)
				}
				updated = true
				return nil
			})
			if err := run.prepareModelWorkspace(dir, &ProjectConfig{GoModule: "example.com/demo"}, nil); err != nil {
				t.Fatal(err)
			}
			if updated != (tc.config != "") {
				t.Errorf("unexpected buf dep update status: %v", updated)
			}
			raw, err := os.ReadFile(path)
			if tc.config == "" && os.IsNotExist(err) {
				return
			}
			if err != nil || tc.config == "" || string(raw) != tc.config {
				t.Fatalf("unexpected buf.yaml: %q, err=%v", raw, err)
			}
		})
	}
}

func TestBufLockNeedsUpdate(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("buf.yaml", "version: v2\ndeps:\n  - buf.build/googleapis/googleapis\n  - "+bufProtovalidateDep+"\n")
	if !bufLockNeedsUpdate(dir) {
		t.Fatal("missing buf.lock must require an update")
	}
	write("buf.lock", "version: v2\ndeps:\n  - name: buf.build/googleapis/googleapis\n")
	if !bufLockNeedsUpdate(dir) {
		t.Fatal("buf.lock lacking a declared dependency must require an update")
	}
	write("buf.lock", "version: v2\ndeps:\n  - name: buf.build/googleapis/googleapis\n  - name: "+bufProtovalidateDep+"\n")
	if bufLockNeedsUpdate(dir) {
		t.Fatal("up-to-date buf.lock must not require an update")
	}
}

func TestSyncCompileTimeProtosWritesSourcesOnly(t *testing.T) {
	dir := t.TempDir()
	if err := SyncCompileTimeProtos(dir, "example.com/demo"); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(dir, "proto/third_party"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if strings.HasSuffix(path, ".go") {
			t.Errorf("sync must not write generated Go under third_party: %s", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		found[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("unexpected set of synced imports: %v", found)
	}
	for _, want := range []string{"proto/third_party/sf/arch/v2/arch.proto", "proto/third_party/errors/errors.proto"} {
		if !found[want] {
			t.Errorf("missing synced source %s", want)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "proto/third_party/sf/arch/v2/arch.proto"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `option go_package = "example.com/demo/api/sf/arch/v2;sfarchv2";`) {
		t.Fatalf("generated project go_package was not rewritten:\n%s", raw)
	}
}
