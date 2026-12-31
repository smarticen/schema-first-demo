package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

func goTemplateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "go"), 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEmbeddingEffectTemplate(t *testing.T) {
	for _, http := range []bool{true, false} {
		root := t.TempDir()
		override, fixture := "", "embedding_test.go"
		if !http {
			override, fixture = goTemplateDir(t), "custom_test.go"
			if err := os.WriteFile(filepath.Join(override, "go/embedding_effect.go.partial"), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		model := &ProjectModel{Services: []*ServiceModel{{Resource: "Search", Cell: &archir.Cell{
			Needs: &v2.EffectRequirements{Embeddings: true},
		}}}}
		if err := model.generateArchitecture(GoOutput{Root: root}, override); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, "internal/biz")
		src := assertValidGo(t, filepath.Join(dir, "embedding_effect_gen.go"))
		if !http {
			for _, term := range []string{"net/http", "image/png", "litert-lm", "task: search", "NewEmbeddingHandler"} {
				if strings.Contains(src, term) {
					t.Errorf("provider leaked into the contract: %s", term)
				}
			}
		}
		tests, err := os.ReadFile(filepath.Join("testdata/embedding", fixture))
		if err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string][]byte{
			"go.mod": []byte("module example.org/inference\n\ngo 1.24\n"),
			fixture:  tests,
		} {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated embedding handler (%s): %v\n%s", fixture, err, out)
		}
	}
}

func TestEmbeddingTemplateOverrides(t *testing.T) {
	dir := goTemplateDir(t)
	const name = "go/embedding_effect.go.tmpl"
	write := func(file, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := struct{ Package string }{"inference"}
	write("go/embedding_effect.go.partial", "const Adapter = {{quote .Package}}")
	if out, err := RenderTemplate(dir, name, data); err != nil || !strings.Contains(string(out), `const Adapter = "inference"`) {
		t.Fatalf("override missing: %v", err)
	}
	write("go/embedding_effect.go.partial", "{{")
	if _, err := RenderTemplate(dir, name, data); err == nil {
		t.Fatal("accepted a malformed adapter")
	}
	write(name, "package {{.Package}}")
	if out, err := RenderTemplate(dir, name, data); err != nil || string(out) != "package inference" {
		t.Fatalf("whole-file override read an unrelated partial: %s %v", out, err)
	}
}

func TestTemplatesStayInOverrideDirectory(t *testing.T) {
	external := filepath.Join(t.TempDir(), "adapter")
	if err := os.WriteFile(external, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"go/embedding_effect.go.tmpl", "go/embedding_effect.go.partial"} {
		dir := goTemplateDir(t)
		if err := os.Symlink(external, filepath.Join(dir, key)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if _, err := RenderTemplate(dir, "go/embedding_effect.go.tmpl", struct{ Package string }{"inference"}); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("expected override error for %s, got %v", key, err)
		}
	}
}

func TestEmbeddingGemmaDeploymentPreset(t *testing.T) {
	name, raw, err := RenderPreset("embeddinggemma2", &ProjectModel{})
	if err != nil || name != "Taskfile.yml" {
		t.Fatalf("bad preset %q: %v", name, err)
	}
	for _, need := range []string{"--host 127.0.0.1", "litert-lm==0.21.0", "sha256sum -c -", "verify \"$artifact\"", ">/dev/null 2>&1", "embeddinggemma-2-text-vision-440m.litertlm"} {
		if !strings.Contains(string(raw), need) {
			t.Errorf("missing %s", need)
		}
	}
}
