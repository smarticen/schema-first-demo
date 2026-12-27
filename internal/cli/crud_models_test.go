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
)

const studioFile = "proto/model/studio/v1/studio.proto"

func studioSource(t *testing.T) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "studio")
	data, err := os.ReadFile(filepath.Join("../../examples/studio", studioFile))
	if err != nil {
		t.Fatal(err)
	}
	writeEchoFile(t, dir, studioFile, string(data))
	return dir, string(data)
}

func TestCRUDModelBreaking(t *testing.T) {
	sf := buildTestSF(t)
	src, input := studioSource(t)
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
	writeEchoFile(t, src, studioFile, strings.Replace(input, "string contact = 2", "string contact = 32", 1))
	if out, err := runBin(src, sf, args...); err == nil || !strings.Contains(out, "contact") {
		t.Fatalf("breaking check did not detect loss of contact#2: %v %s", err, out)
	}
}

func TestStudioModelApplications(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and verifies all three generated applications")
	}
	sf := buildTestSF(t)
	src, input := studioSource(t)
	read := func(root, rel string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, target := range []string{"go", "typescript", "fullstack"} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "app")
			mustRunSF(t, src, sf, "verify", "--target", target, "--out", out)
			if got := listFilesRel(t, filepath.Join(out, "proto/api")); len(got) != 10 {
				t.Fatalf("expected five independent CRUD and error contracts, got %v", got)
			}
			customer := "proto/api/customer/v1/customer.proto"
			raw := read(out, customer)
			for _, want := range []string{"string id = 10001", "max_len: 80", "客户名称", "string contact = 2"} {
				if !bytes.Contains(raw, []byte(want)) {
					t.Errorf("missing %q", want)
				}
			}
			if target != "typescript" {
				migration := read(out, "internal/data/sql/migrations/001_create_resources.sql")
				for _, want := range []string{"project_members", "client_key", "person_id", "tasks", "projects", "customers"} {
					if !bytes.Contains(migration, []byte(want)) {
						t.Errorf("missing %q in migration", want)
					}
				}
				read(out, "internal/service/crud_helpers_gen.go")
			}
			if target != "go" {
				r := read(out, "web/src/gen/resource.ts")
				if n := bytes.Count(r, []byte("reference: {")); n != 6 {
					t.Fatalf("web expected six relationships, got %d", n)
				}
				read(out, "web/dist/index.html")
				read(out, ".gitignore")
			}
			if target != "go" {
				return
			}
			// Direct Buf and the CLI must expand the same model identically.
			plan := "version: v2\nplugins:\n  - local: [" + strconv.Quote(filepath.ToSlash(sf)) + ", _plugin, crud]\n    out: independent\n    strategy: all\n"
			cmd := exec.Command("buf", "generate", "proto/model", "--config", "buf.model.yaml", "--template", plan)
			cmd.Dir = out
			if log, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("buf: %v %s", err, log)
			}
			tree := filepath.Join(out, "independent")
			files := listFilesRel(t, tree)
			if len(files) != 10 {
				t.Fatal(files)
			}
			for _, f := range files {
				if !bytes.Equal(read(tree, f), read(out, filepath.Join("proto/api", f))) {
					t.Errorf("standalone CRUD plugin differs: %s", f)
				}
			}
			if err := os.RemoveAll(tree); err != nil {
				t.Fatal(err)
			}
			handler := "internal/service/project.go"
			modified := string(read(out, handler)) + "\n// Handwritten hook\n"
			writeEchoFile(t, out, handler, modified)
			mustRunSF(t, src, sf, "generate", "--target", target, "--out", out)
			if string(read(out, handler)) != modified {
				t.Fatal("regeneration replaced handwritten code")
			}
			manual := string(raw) + "\n// Local edit\n"
			writeEchoFile(t, out, customer, manual)
			if log, err := runBin(src, sf, "generate", "--target", target, "--out", out); err == nil || !strings.Contains(log, "local edits") || string(read(out, customer)) != manual {
				t.Fatalf("local edit not protected: %v %s", err, log)
			}
		})
	}
	if got := listFilesRel(t, src); !slices.Equal(got, []string{studioFile}) || string(read(src, studioFile)) != input {
		t.Fatalf("modified proto-only source: %v", got)
	}
}
