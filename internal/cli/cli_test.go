package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/cli"
	"schema-first-demo/internal/deploygen"
	"schema-first-demo/internal/ir"
)

func TestNewStandaloneAPIOnly_LintGenerateTest(t *testing.T) {
	// Build sf binary into temp dir so multicall `sf _plugin` works identically to production install.
	sfBin := filepath.Join(t.TempDir(), "sf.exe")
	build := exec.Command("go", "build", "-o", sfBin, "../../cmd/sf")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build sf binary: %v\n%s", err, string(out))
	}

	projDir := filepath.Join(t.TempDir(), "billing")
	if err := cli.New(projDir, "billing", "example.com/billing", "api-only", "sqlite"); err != nil {
		t.Fatalf("cli.New failed: %v", err)
	}

	// Assert ZERO runtime lock-in!
	goModBytes, err := os.ReadFile(filepath.Join(projDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := string(goModBytes)
	if strings.Contains(goMod, "replace ") || strings.Contains(goMod, "schema-first-demo") {
		t.Fatalf("standalone go.mod must have zero platform lock-in:\n%s", goMod)
	}

	// Add a second domain via `sf add domain`
	if out, err := runBin(projDir, sfBin, "add", "domain", "invoice"); err != nil {
		t.Fatalf("sf add domain failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(projDir, "schema", "proto", "invoice", "v1", "invoice.proto")); err != nil {
		t.Fatalf("missing added invoice.proto: %v", err)
	}

	// The SQL domain uses application-owned DDL. Keep the added domain through
	// generation and compilation, alongside a dependency on a private Go port.
	ddl, err := os.OpenFile(filepath.Join(projDir, "schema/db/schema.sql"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ddl.WriteString("\nCREATE TABLE invoices(id TEXT PRIMARY KEY,title TEXT NOT NULL,created_at TEXT NOT NULL);\n"); err != nil {
		t.Fatal(err)
	}
	if err := ddl.Close(); err != nil {
		t.Fatal(err)
	}
	if out, err := runBin(projDir, sfBin, "add", "module", "price"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	contract := filepath.Join(projDir, "schema/proto/invoice/v1/invoice.proto")
	raw, err := os.ReadFile(contract)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(raw), `"db:invoices"`, `"db:invoices","internal.modules.price.v1.PriceService"`, 1)
	if err := os.WriteFile(contract, []byte(changed), 0644); err != nil {
		t.Fatal(err)
	}

	// Run full standalone lint + generate + go mod tidy + go test!
	if out, err := runBin(projDir, sfBin, "lint"); err != nil {
		t.Fatalf("sf lint failed: %v\n%s", err, out)
	}
	if out, err := runBin(projDir, sfBin, "generate"); err != nil {
		t.Fatalf("sf generate failed: %v\n%s", err, out)
	}

	for _, file := range []string{"gen/openapi/openapi.yaml", "gen/go/proto/invoice/v1/invoice.pb.go", ".sf/public.binpb"} {
		b, err := os.ReadFile(filepath.Join(projDir, file))
		if err != nil || strings.Contains(string(b), "PriceService") || !strings.Contains(string(b), "InvoiceService") {
			t.Fatalf("public projection %s: %v", file, err)
		}
	}
	if _, err := os.Stat(filepath.Join(projDir, "gen/go/proto/internal")); !os.IsNotExist(err) {
		t.Fatal("private package in public API")
	}
	wiring, err := os.ReadFile(filepath.Join(projDir, "backend/cmd/server/wiring.sf.go"))
	if err != nil || !strings.Contains(string(wiring), "RegisterInvoiceService") || !strings.Contains(string(wiring), "PriceService: useprice") {
		t.Fatalf("missing wiring: %v\n%s", err, wiring)
	}
	// Assert Schema IR + Docker/Compose/K8s + Deploy docs were generated and validated.
	for _, rel := range []string{
		"gen/ir/schema-ir.json",
		"gen/deploy/docker/Dockerfile.backend",
		"gen/deploy/docker-compose.yml",
		"gen/deploy/k8s/base/kustomization.yaml",
		"gen/deploy/k8s/overlays/dev/kustomization.yaml",
		"gen/deploy/k8s/overlays/prod/kustomization.yaml",
		"gen/docs/deploy/index.md",
	} {
		if _, err := os.Stat(filepath.Join(projDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected generated artifact %s: %v", rel, err)
		}
	}
	rawIR, err := os.ReadFile(filepath.Join(projDir, "gen", "ir", "schema-ir.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schemaIR ir.SchemaIR
	if err := json.Unmarshal(rawIR, &schemaIR); err != nil {
		t.Fatalf("parse schema-ir.json: %v", err)
	}
	if err := deploygen.Validate(projDir, &schemaIR); err != nil {
		t.Fatalf("deploygen.Validate failed: %v", err)
	}

	if out, err := runBin(projDir, "go", "mod", "tidy"); err != nil {
		t.Fatalf("go mod tidy failed: %v\n%s", err, out)
	}
	if out, err := runBin(projDir, "go", "test", "-v", "./backend/..."); err != nil {
		t.Fatalf("standalone go test failed: %v\n%s", err, out)
	}
}

func TestNewStandaloneFullstack_DocsTemplates(t *testing.T) {
	projDir := filepath.Join(t.TempDir(), "portalapp")
	if err := cli.New(projDir, "portalapp", "example.com/portalapp", "fullstack", "sqlite"); err != nil {
		t.Fatalf("cli.New fullstack failed: %v", err)
	}
	required := []string{
		"apps/docs/astro.config.mjs",
		"apps/docs/package.json",
		"apps/docs/src/styles/custom.css",
		"apps/docs/src/content/docs/index.mdx",
		"apps/docs/src/content/docs/architecture.mdx",
	}
	for _, rel := range required {
		p := filepath.Join(projDir, filepath.FromSlash(rel))
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("missing rendered template %s: %v", rel, err)
		}
		if strings.Contains(string(data), "{{.Name}}") {
			t.Fatalf("unrendered template token in %s", rel)
		}
	}
	astroCfg, _ := os.ReadFile(filepath.Join(projDir, "apps", "docs", "astro.config.mjs"))
	for _, want := range []string{"starlight-openapi", "openAPISidebarGroups", "astro-mermaid", "generated/deploy"} {
		if !strings.Contains(string(astroCfg), want) {
			t.Fatalf("expected %q in astro.config.mjs:\n%s", want, string(astroCfg))
		}
	}
	pkgJSON, _ := os.ReadFile(filepath.Join(projDir, "apps", "docs", "package.json"))
	if strings.Contains(string(pkgJSON), "@scalar/astro") {
		t.Fatalf("default fullstack docs must be pure Starlight without @scalar/astro:\n%s", string(pkgJSON))
	}
	if !strings.Contains(string(pkgJSON), "astro-mermaid") || !strings.Contains(string(pkgJSON), "starlight-openapi") {
		t.Fatalf("expected astro-mermaid and starlight-openapi in package.json:\n%s", string(pkgJSON))
	}
}

func TestTemplateExtensibility_CustomPackModulesAndOverrides(t *testing.T) {
	sfBin := filepath.Join(t.TempDir(), "sf.exe")
	build := exec.Command("go", "build", "-o", sfBin, "../../cmd/sf")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build sf binary: %v\n%s", err, string(out))
	}

	tmp := t.TempDir()

	// 1. sf template list
	out, err := runBin(tmp, sfBin, "template", "list")
	if err != nil {
		t.Fatalf("sf template list failed: %v\n%s", err, out)
	}
	for _, name := range []string{"api-only", "fullstack", "docs-starlight", "docs-scalar"} {
		if !strings.Contains(out, name) {
			t.Fatalf("expected %q in template list output:\n%s", name, out)
		}
	}

	// 2. Composable modules: base + backend-go + docs-starlight + docs-scalar
	composedDir := filepath.Join(tmp, "composed")
	if out, err := runBin(tmp, sfBin, "new", composedDir, "--modules", "base,backend-go,docs-starlight,docs-scalar"); err != nil {
		t.Fatalf("sf new --modules failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(composedDir, "apps", "docs", "src", "pages", "api-playground.astro")); err != nil {
		t.Fatalf("expected opt-in docs-scalar playground page: %v", err)
	}
	composedCfg, err := cli.LoadConfig(composedDir)
	if err != nil {
		t.Fatal(err)
	}
	if composedCfg.TSEnabled() || !composedCfg.PortalEnabled() {
		t.Fatalf("expected ts=false, portal=true for composed modules, got ts=%t portal=%t",
			composedCfg.TSEnabled(), composedCfg.PortalEnabled())
	}

	// 3. sf template init + custom --template local dir + --var
	customPackDir := filepath.Join(tmp, "my-pack")
	if out, err := runBin(tmp, sfBin, "template", "init", customPackDir, "--name", "corp-api"); err != nil {
		t.Fatalf("sf template init failed: %v\n%s", err, out)
	}
	customProjDir := filepath.Join(tmp, "corp-svc")
	if out, err := runBin(tmp, sfBin, "new", customProjDir, "--template", customPackDir, "--var", "owner=core-infra"); err != nil {
		t.Fatalf("sf new --template local failed: %v\n%s", err, out)
	}
	owners, err := os.ReadFile(filepath.Join(customProjDir, "OWNERS.md"))
	if err != nil {
		t.Fatalf("missing rendered OWNERS.md from custom pack: %v", err)
	}
	if !strings.Contains(string(owners), "Owner: core-infra") {
		t.Fatalf("expected --var substitution in OWNERS.md:\n%s", string(owners))
	}

	// 4. sf template export deploy + .sf/templates/deploy override + custom sf.yaml generator
	exportedDeploy := filepath.Join(customProjDir, ".sf", "templates", "deploy")
	if out, err := runBin(customProjDir, sfBin, "template", "export", "deploy", exportedDeploy); err != nil {
		t.Fatalf("sf template export deploy failed: %v\n%s", err, out)
	}
	customDockerfile := "FROM alpine:3.21\nWORKDIR /custom\nEXPOSE {{.Deploy.BackendPort}}\n# OVERRIDE_MARKER={{.Project.Name}}\nENTRYPOINT [\"/app/server\"]\n"
	if err := os.WriteFile(filepath.Join(exportedDeploy, "docker", "Dockerfile.backend.tmpl"), []byte(customDockerfile), 0o644); err != nil {
		t.Fatal(err)
	}
	customGenTmplDir := filepath.Join(customProjDir, ".sf", "custom-gen")
	if err := os.MkdirAll(customGenTmplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customGenTmplDir, "SUMMARY.md.tmpl"), []byte("Project: {{.Project.Name}} Services: {{len .Services}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sfYAMLPath := filepath.Join(customProjDir, "sf.yaml")
	sfYAMLRaw, err := os.ReadFile(sfYAMLPath)
	if err != nil {
		t.Fatal(err)
	}
	extraGen := "\ngenerators:\n  - name: summary\n    template_dir: .sf/custom-gen\n    out: gen/custom\n"
	if err := os.WriteFile(sfYAMLPath, append(sfYAMLRaw, []byte(extraGen)...), 0o644); err != nil {
		t.Fatal(err)
	}

	if out, err := runBin(customProjDir, sfBin, "lint"); err != nil {
		t.Fatalf("custom proj sf lint failed: %v\n%s", err, out)
	}
	if out, err := runBin(customProjDir, sfBin, "generate"); err != nil {
		t.Fatalf("custom proj sf generate failed: %v\n%s", err, out)
	}
	gotDF, err := os.ReadFile(filepath.Join(customProjDir, "gen", "deploy", "docker", "Dockerfile.backend"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotDF), "OVERRIDE_MARKER=corp-svc") {
		t.Fatalf("expected deploy override marker in Dockerfile.backend:\n%s", string(gotDF))
	}
	gotSummary, err := os.ReadFile(filepath.Join(customProjDir, "gen", "custom", "SUMMARY.md"))
	if err != nil {
		t.Fatalf("missing custom generator output: %v", err)
	}
	if !strings.Contains(string(gotSummary), "Project: corp-svc Services: 1") {
		t.Fatalf("unexpected custom generator SUMMARY.md:\n%s", string(gotSummary))
	}
}

func runBin(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestReviewWorkerStandalone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "worker")
	if err := cli.New(dir, "worker", "example.org/acme", "review-worker", "sqlite"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "buf.gen.yaml", "cmd/emit/main.go", "cmd/docs/main.go"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "example.org/acme") || strings.Contains(string(raw), "schema-first-demo") {
			t.Errorf("%s: unexpected module binding", name)
		}
	}
	for _, name := range []string{"schema/.sf-proto", "schema/db", "backend", "apps"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("unexpected dependency %s: %v", name, err)
		}
	}
}
