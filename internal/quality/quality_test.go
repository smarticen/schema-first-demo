package quality

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/lint"
	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
)

func TestJSCPDBaselineDiffOnlyFlagsNewClones(t *testing.T) {
	rawReport := []byte(`{
  "duplicates": [
    {
      "format": "go",
      "lines": 8,
      "tokens": 60,
      "fragment": "func a() { x := 1; _ = x }",
      "firstFile": {"name": "a.go", "start": 10, "end": 18},
      "secondFile": {"name": "b.go", "start": 20, "end": 28}
    },
    {
      "format": "go",
      "lines": 10,
      "tokens": 75,
      "fragment": "func c() { y := 2; _ = y }",
      "firstFile": {"name": "c.go", "start": 5, "end": 15},
      "secondFile": {"name": "d.go", "start": 30, "end": 40}
    }
  ]
}`)
	clones, err := ParseJSCPDReport(rawReport)
	if err != nil {
		t.Fatal(err)
	}
	if len(clones) != 2 {
		t.Fatalf("expected 2 clones, got %d", len(clones))
	}
	// Baseline accepts only the first clone.
	added := DiffClones(clones, clones[:1])
	if len(added) != 1 || added[0].Key != clones[1].Key {
		t.Fatalf("expected only second clone to be flagged as new, got %+v", added)
	}
	// Full baseline yields zero new clones.
	if rem := DiffClones(clones, clones); len(rem) != 0 {
		t.Fatalf("expected 0 new clones when all are baselined, got %+v", rem)
	}
}

// Run the test binary under each tool name so even a PATH containing
// only the fixture directory can execute it without a shell.
func TestMain(m *testing.M) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	args := os.Args[1:]
	switch name {
	case "semgrep":
		f, err := os.OpenFile(os.Args[0]+".calls", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			panic(err)
		}
		_, writeErr := fmt.Fprintln(f, args[0])
		if err := errors.Join(writeErr, f.Close()); err != nil {
			panic(err)
		}
		fmt.Println("semgrep 1")
	case "sg":
		data, err := os.ReadFile(os.Args[0] + ".version")
		if err != nil {
			panic(err)
		}
		fmt.Println(string(data))
	case "ast-grep":
		if args[0] == "--version" {
			return
		}
		if args[0] != "scan" {
			os.Exit(2)
		}
		if fileExists("sgconfig.yml") {
			if len(args) != 1 {
				os.Exit(1)
			}
		} else if len(args) != 3 || args[1] != "--inline-rules" || args[2] != string(RenderASTRulesYAML()) {
			os.Exit(1)
		}
	case "deadcode":
		switch strings.Join(args, " ") {
		case "./...":
			fmt.Fprintln(os.Stderr, "deadcode:", os.Getenv("RESULT"))
			os.Exit(1)
		case "-test ./...":
			fmt.Println("unused.go:1:1: unreachable func")
		default:
			os.Exit(2)
		}
	default:
		os.Exit(m.Run())
	}
}

func fixtureTool(t *testing.T, dir, name string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".exe")
	src, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(dst, src)
	if closeErr := dst.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestQualityRunsConfiguredToolsWithoutVersionProbes(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	log := fixtureTool(t, bin, "semgrep") + ".calls"
	env := []string{"PATH=" + bin}
	opts := CheckOptions{Root: root, Spec: Spec{TypeScriptOnly: true}, Env: env}
	if _, err := Check(opts); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("unconfigured tool should not be started")
	}
	if err := os.WriteFile(filepath.Join(root, ".semgrep.yml"), []byte("rules: []\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(opts); err != nil {
		t.Fatal(err)
	}
	DetectTools(env)
	if got, err := os.ReadFile(log); err != nil || string(got) != "scan\n--version\n" {
		t.Fatalf("check should scan once and doctor should query its version: %q, %v", got, err)
	}
}

func TestFindAstGrepIgnoresShadowUtilsSG(t *testing.T) {
	binDir := t.TempDir()
	fakeSG := fixtureTool(t, binDir, "sg")
	if err := os.WriteFile(fakeSG+".version", []byte("sg (shadow-utils) 4.13"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := findAstGrep([]string{"PATH=" + binDir}); got != "" {
		t.Fatalf("expected shadow-utils sg to be ignored, got %s", got)
	}

	if err := os.WriteFile(fakeSG+".version", []byte("ast-grep 0.30.0"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := findAstGrep([]string{"PATH=" + binDir}); got != fakeSG {
		t.Fatalf("expected real ast-grep sg to be detected, got %q", got)
	}
}

func TestAstGrepChecksSeparateModuleWithoutWritingConfigs(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "go.mod"), "module example.com/domain\n")
	check := func(want string) {
		t.Helper()
		report, err := Check(CheckOptions{Root: root, Env: []string{"PATH=" + bin}, StrictTools: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, step := range report.Steps {
			if step.Tool == "ast-grep" && step.Status == want {
				return
			}
		}
		t.Fatalf("expected ast-grep %s: %+v", want, report.Steps)
	}
	check("fail")
	fixtureTool(t, bin, "ast-grep")
	check("pass")
	cfg := filepath.Join(root, "sgconfig.yml")
	if fileExists(cfg) {
		t.Fatal("quality check generated configuration in the source module")
	}
	write(cfg, "ruleDirs: [custom]\n")
	check("pass")
}

func TestDepguardRulesMatchCanonicalLayerBoundaries(t *testing.T) {
	const mod = "example.com/demo"
	rendered := RenderGolangCILintYAML(Spec{GoModule: mod, Preset: "standard", ExcludeGenerated: true})
	if !strings.Contains(string(rendered), RenderDepguardRules(mod)) {
		t.Fatalf("rendered golangci config is missing canonical depguard rules:\n%s", rendered)
	}
	if !strings.Contains(string(rendered), "max-complexity: 12") || !strings.Contains(string(rendered), "lines: 80") {
		t.Fatalf("rendered golangci config is missing complexity thresholds:\n%s", rendered)
	}
	for _, boundary := range lint.LayerBoundaries(mod) {
		if !strings.Contains(string(rendered), boundary.Name+":") {
			t.Errorf("rendered golangci config is missing depguard rule %q", boundary.Name)
		}
	}

	raw, err := templates.FS.ReadFile("kratos-layout/.golangci.yml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	tmpl := strings.ReplaceAll(string(raw), "{{.GoModule}}", mod)
	if !strings.Contains(tmpl, RenderDepguardRules(mod)) {
		t.Fatalf(".golangci.yml.tmpl depguard rules drifted from internal/lint.LayerBoundaries:\n%s", tmpl)
	}
}

func TestEffectiveGolangCIConfigInjectsSFThresholds(t *testing.T) {
	root := t.TempDir()
	original := `version: "2"
linters:
  default: none
  enable:
    - govet
  disable:
    - cyclop
  settings:
    govet:
      enable-all: true
`
	if err := os.WriteFile(filepath.Join(root, ".golangci.yml"), []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgPath, cleanup, err := effectiveGolangCIConfig(root, Spec{
		Preset:       "strict",
		GoModule:     "example.com/demo",
		MaxCCN:       10,
		MaxFuncLines: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	linters := yamlMap(doc, "linters")
	enabled := yamlList(linters, "enable")
	for _, want := range []string{"govet", "cyclop", "funlen"} {
		if !yamlListContains(enabled, want) {
			t.Fatalf("effective config missing enabled linter %q:\n%s", want, raw)
		}
	}
	if yamlListContains(yamlList(linters, "disable"), "cyclop") {
		t.Fatalf("effective config must override disabled cyclop:\n%s", raw)
	}
	settings := yamlMap(linters, "settings")
	cyclop := yamlMap(settings, "cyclop")
	funlen := yamlMap(settings, "funlen")
	govet := yamlMap(settings, "govet")
	if fmt.Sprint(cyclop["max-complexity"]) != "10" || fmt.Sprint(funlen["lines"]) != "60" || fmt.Sprint(funlen["statements"]) != "60" {
		t.Fatalf("effective config did not inject sf.yaml thresholds:\n%s", raw)
	}
	if fmt.Sprint(govet["enable-all"]) != "true" {
		t.Fatalf("effective config dropped project settings:\n%s", raw)
	}
	cleanup()
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("temporary config was not removed: %v", err)
	}
}

func TestNodeQualityDoesNotRequireGoTools(t *testing.T) {
	root := t.TempDir()
	spec := Spec{TypeScriptOnly: true, WebDir: "client", ExcludeGenerated: true}
	env := []string{"PATH=" + t.TempDir()}
	if _, err := Init(root, spec, false, env); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".golangci.yml", "sgconfig.yml", ".sf/rules/go-quality.yml"} {
		if fileExists(filepath.Join(root, name)) {
			t.Errorf("unexpected Go configuration %s", name)
		}
	}
	report, err := Check(CheckOptions{Root: root, Spec: spec, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range report.Steps {
		if s.Tool == "golangci-lint" || s.Tool == "deadcode" {
			t.Errorf("unexpected Go tool %s", s.Tool)
		}
	}
	for _, path := range []string{"client/src/gen/sdk.ts", "client/server/gen/cells.ts", "client/.build/app.js", "client/node_modules/lib/index.js", "internal/server/webdist/assets/chunk.js"} {
		if !MatchesIgnore(path, spec) {
			t.Errorf("generated file counted as handwritten: %s", path)
		}
	}
	if MatchesIgnore("client/server/handlers/app.ts", spec) {
		t.Fatal("business handler excluded from quality checks")
	}
}

func TestDeadcodeOnlyUsesTestsForLibraries(t *testing.T) {
	root := t.TempDir()
	bin := fixtureTool(t, root, "deadcode")
	issues, err := checkDeadcode(root, Spec{}, []string{"RESULT=no main packages"}, bin)
	if err != nil || len(issues) != 1 || issues[0].File != "unused.go" {
		t.Fatalf("library results: %v, %v", issues, err)
	}
	if _, err := checkDeadcode(root, Spec{}, []string{"RESULT=packages contain errors"}, bin); err == nil {
		t.Fatal("failed analysis must not fall back to test roots")
	}
}

func TestQualityFailsWhenConfiguredToolCannotRun(t *testing.T) {
	root := t.TempDir()
	rep := &Report{Passed: true}
	runDeadcode(rep, root, Spec{}, nil, filepath.Join(root, "missing-deadcode"))
	if rep.Passed || len(rep.Steps) != 1 || rep.Steps[0].Status != "fail" {
		t.Fatalf("failed deadcode execution must fail the report: %+v", rep)
	}
	for _, file := range []string{"tsconfig.json", "biome.json"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, strict := range []bool{true, false} {
		rep = &Report{Passed: true}
		checkWebTools(rep, root, "full", nil, strict)
		if rep.Passed == strict || len(rep.Steps) != 2 {
			t.Fatalf("strict=%v: %+v", strict, rep)
		}
	}
}
