package quality

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// ToolStatus describes availability of an optional quality shift-left CLI tool.
type ToolStatus struct {
	Name        string
	Available   bool
	Path        string
	Version     string
	InstallHint string
	Category    string
}

// Issue describes one quality finding emitted by a built-in or external checker.
type Issue struct {
	Tool     string
	Severity string // "error" | "warning"
	File     string
	Line     int
	Message  string
}

// String formats an issue concisely.
func (i Issue) String() string {
	loc := i.File
	if i.Line > 0 {
		loc = fmt.Sprintf("%s:%d", i.File, i.Line)
	}
	if loc != "" {
		return fmt.Sprintf("[%s] %s: %s", i.Tool, loc, i.Message)
	}
	return fmt.Sprintf("[%s] %s", i.Tool, i.Message)
}

// StepResult records execution status for one check step.
type StepResult struct {
	Tool     string
	Status   string // "pass" | "fail" | "skip"
	Duration time.Duration
	Issues   []Issue
	Note     string
}

// Report aggregates results of a quality check run.
type Report struct {
	Mode   string
	Steps  []StepResult
	Passed bool
}

// CheckOptions configures a quality check execution.
type CheckOptions struct {
	Root        string
	Spec        Spec
	Mode        string // "staged" | "full"
	StrictTools bool
	Env         []string
	Files       []string
}

func lookPathInEnv(name string, env []string) string {
	pathVal := os.Getenv("PATH")
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			pathVal = strings.TrimPrefix(kv, "PATH=")
			break
		}
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, name)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
		if st, err := os.Stat(cand + ".exe"); err == nil && !st.IsDir() {
			return cand + ".exe"
		}
	}
	return ""
}

// findAstGrep avoids mistaking Linux shadow-utils /usr/bin/sg for ast-grep.
func findAstGrep(env []string) string {
	if p := lookPathInEnv("ast-grep", env); p != "" {
		return p
	}
	if p := lookPathInEnv("sg", env); p != "" {
		if strings.Contains(strings.ToLower(toolVersion(p, "--version")), "ast-grep") {
			return p
		}
	}
	return ""
}

func toolVersion(bin string, args ...string) string {
	if bin == "" {
		return ""
	}
	// An optional tool can check for updates even for --version. Limit
	// diagnostics only. Actual checks must finish and report their own result.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Split(string(out), "\n")[0])
}

// DetectTools probes optional quality shift-left tools using env's PATH.
func DetectTools(env []string) []ToolStatus {
	return detectTools(env, true)
}

// Only doctor displays versions. A quality run needs the executable paths.
func detectTools(env []string, versions bool) []ToolStatus {
	specs := []struct {
		name string
		args []string
		hint string
		cat  string
	}{
		{"golangci-lint", []string{"--version"}, "sf tools install --quality", "go"},
		{"deadcode", []string{"-help"}, "sf tools install --quality", "go"},
		{"lefthook", []string{"version"}, "sf tools install --quality", "hooks"},
		{"gitleaks", []string{"version"}, "https://github.com/gitleaks/gitleaks#installing", "security"},
		{"ast-grep", []string{"--version"}, "npm i -g @ast-grep/cli (or cargo install ast-grep)", "static"},
		{"jscpd", []string{"--version"}, "npm i -g jscpd", "duplication"},
		{"lizard", []string{"--version"}, "pip install lizard", "complexity"},
		{"semgrep", []string{"--version"}, "pip install semgrep", "security"},
	}
	out := make([]ToolStatus, 0, len(specs))
	for _, s := range specs {
		var path string
		if s.name == "ast-grep" {
			path = findAstGrep(env)
		} else {
			path = lookPathInEnv(s.name, env)
		}
		ver := ""
		if versions && path != "" && s.name != "deadcode" {
			ver = toolVersion(path, s.args...)
		}
		out = append(out, ToolStatus{
			Name:        s.name,
			Available:   path != "",
			Path:        path,
			Version:     ver,
			InstallHint: s.hint,
			Category:    s.cat,
		})
	}
	return out
}

// Init writes missing quality configuration files (or overwrites when force is true),
// seeds an empty .jscpd-baseline.json, and installs lefthook hooks when available.
func Init(root string, spec Spec, force bool, env []string) ([]string, error) {
	spec = NormalizeSpec(spec)
	if _, err := os.Stat(filepath.Join(root, spec.WebDir, "package.json")); err == nil {
		spec.HasWebPackage = true
	}
	files := map[string][]byte{
		".jscpd.json":    RenderJSCPDJSON(spec),
		".gitleaks.toml": RenderGitleaksTOML(),
		"lefthook.yml":   RenderLefthookYAML(spec),
	}
	if !spec.TypeScriptOnly {
		files[".golangci.yml"] = RenderGolangCILintYAML(spec)
		files["sgconfig.yml"] = RenderSGConfigYAML()
		files[".sf/rules/go-quality.yml"] = RenderASTRulesYAML()
	}
	if spec.HasWebPackage {
		files[filepath.ToSlash(filepath.Join(spec.WebDir, "biome.json"))] = RenderBiomeJSON()
		files[filepath.ToSlash(filepath.Join(spec.WebDir, "knip.json"))] = RenderKnipJSON()
	}
	var written []string
	for rel, content := range files {
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if !force {
			if _, err := os.Stat(dst); err == nil {
				continue
			}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(dst, content, 0o644); err != nil {
			return written, err
		}
		written = append(written, rel)
	}
	baselinePath := filepath.Join(root, BaselineFile)
	if _, err := os.Stat(baselinePath); os.IsNotExist(err) {
		if err := SaveBaseline(baselinePath, []CloneFingerprint{}); err != nil {
			return written, err
		}
		written = append(written, BaselineFile)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		if lh := lookPathInEnv("lefthook", env); lh != "" {
			cmd := exec.Command(lh, "install")
			cmd.Dir = root
			cmd.Env = env
			_ = cmd.Run()
		}
	}
	return written, nil
}

// Check runs built-in and installed external quality checks according to opts.
func Check(opts CheckOptions) (*Report, error) {
	spec := NormalizeSpec(opts.Spec)
	mode := opts.Mode
	if mode == "" {
		mode = "full"
	}
	rep := &Report{Mode: mode, Passed: true}

	files := opts.Files
	isGit := dirExists(filepath.Join(opts.Root, ".git"))
	hasHead := isGit && gitHasHead(opts.Root)
	if mode == "staged" && len(files) == 0 && isGit {
		files = gitStagedFiles(opts.Root)
	}

	tools := map[string]ToolStatus{}
	for _, ts := range detectTools(opts.Env, false) {
		tools[ts.Name] = ts
	}

	// 1. golangci-lint (incremental in staged mode when HEAD exists). Its effective
	// config injects the sf.yaml cyclomatic/function-length thresholds.
	if !spec.TypeScriptOnly {
		if ts := tools["golangci-lint"]; !ts.Available {
			recordMissing(rep, ts, opts.StrictTools)
			runBuiltin("go-complexity", rep, func() ([]Issue, error) {
				return CheckGoComplexity(opts.Root, spec, files)
			})
		} else if dirExists(filepath.Join(opts.Root, "internal")) || fileExists(filepath.Join(opts.Root, "go.mod")) {
			runGolangCI(rep, opts, spec, mode, hasHead, ts)
		}
	}

	// 2. gitleaks, with the built-in pattern scan only when gitleaks is unavailable.
	if ts := tools["gitleaks"]; !ts.Available {
		recordMissing(rep, ts, opts.StrictTools)
		runBuiltin("builtin-secrets", rep, func() ([]Issue, error) {
			return CheckSecrets(opts.Root, spec, files)
		})
	} else {
		var args []string
		if mode == "staged" && isGit {
			args = []string{"protect", "--staged", "--redact"}
		} else {
			args = []string{"detect", "--no-git", "--redact"}
		}
		if fileExists(filepath.Join(opts.Root, ".gitleaks.toml")) {
			args = append(args, "--config", ".gitleaks.toml")
		}
		runGitleaks(rep, opts, ts.Path, args...)
	}

	// A separate business module may have no generated project files. Apply
	// the same Go rules in memory there, without overriding project rules.
	hasRules := fileExists(filepath.Join(opts.Root, "sgconfig.yml"))
	if hasRules || (!spec.TypeScriptOnly && fileExists(filepath.Join(opts.Root, "go.mod"))) {
		if ts := tools["ast-grep"]; !ts.Available {
			recordMissing(rep, ts, opts.StrictTools)
		} else {
			args := []string{"scan"}
			if !hasRules {
				args = append(args, "--inline-rules", string(RenderASTRulesYAML()))
			}
			runExternal(rep, "ast-grep", opts.Root, opts.Env, ts.Path, args...)
		}
	}

	// 5b. lizard (staged non-generated files when installed)
	if mode == "staged" {
		if ts := tools["lizard"]; !ts.Available {
			recordMissing(rep, ts, opts.StrictTools)
		} else if len(files) > 0 {
			var filtered []string
			for _, f := range files {
				if !MatchesIgnore(f, spec) {
					ext := strings.ToLower(filepath.Ext(f))
					if ext == ".go" || ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" || ext == ".py" {
						if fileExists(filepath.Join(opts.Root, filepath.FromSlash(f))) {
							filtered = append(filtered, f)
						}
					}
				}
			}
			if len(filtered) > 0 {
				args := append([]string{"-C", fmt.Sprint(spec.MaxCCN), "-L", fmt.Sprint(spec.MaxFuncLines)}, filtered...)
				runExternal(rep, "lizard", opts.Root, opts.Env, ts.Path, args...)
			}
		}
	}

	if mode == "full" {
		// 6. deadcode (Go call-graph unreachable functions, filtering generated files)
		if !spec.TypeScriptOnly {
			if ts := tools["deadcode"]; !ts.Available {
				recordMissing(rep, ts, opts.StrictTools)
			} else if fileExists(filepath.Join(opts.Root, "go.mod")) {
				runDeadcode(rep, opts.Root, spec, opts.Env, ts.Path)
			}
		}

		// 7. jscpd incremental baseline check
		if ts := tools["jscpd"]; !ts.Available {
			recordMissing(rep, ts, opts.StrictTools)
		} else {
			runBuiltin("jscpd", rep, func() ([]Issue, error) {
				return CheckJSCPD(opts.Root, opts.Env, spec)
			})
		}

		// 8. semgrep (only when repo has .semgrep.yml)
		if fileExists(filepath.Join(opts.Root, ".semgrep.yml")) {
			if ts := tools["semgrep"]; !ts.Available {
				recordMissing(rep, ts, opts.StrictTools)
			} else {
				runExternal(rep, "semgrep", opts.Root, opts.Env, ts.Path, "scan", "--config", ".semgrep.yml", "--error", "--quiet")
			}
		}
	}

	// 9. Optional web checks when web/package.json exists
	webDir := filepath.Join(opts.Root, spec.WebDir)
	if fileExists(filepath.Join(webDir, "package.json")) {
		checkWebTools(rep, webDir, mode, opts.Env, opts.StrictTools)
	}

	return rep, nil
}

func runGolangCI(rep *Report, opts CheckOptions, spec Spec, mode string, hasHead bool, ts ToolStatus) {
	cfgPath, cleanup, err := effectiveGolangCIConfig(opts.Root, spec)
	if err != nil {
		rep.Passed = false
		rep.Steps = append(rep.Steps, StepResult{
			Tool:   "golangci-lint",
			Status: "fail",
			Issues: []Issue{{Tool: "golangci-lint", Severity: "error", Message: err.Error()}},
		})
		return
	}
	defer cleanup()
	args := []string{"run", "--allow-serial-runners", "--config", cfgPath}
	if mode == "staged" && hasHead {
		args = append(args, "--new-from-rev=HEAD")
	}
	args = append(args, "./...")
	runExternal(rep, "golangci-lint", opts.Root, opts.Env, ts.Path, args...)
}

// effectiveGolangCIConfig keeps the project's own golangci-lint configuration
// while injecting canonical cyclop/funlen thresholds from sf.yaml.
func effectiveGolangCIConfig(root string, spec Spec) (string, func(), error) {
	spec = NormalizeSpec(spec)
	projectCfg := filepath.Join(root, ".golangci.yml")
	raw, err := os.ReadFile(projectCfg)
	if os.IsNotExist(err) {
		return writeTempGolangCIConfig(root, RenderGolangCILintYAML(spec))
	}
	if err != nil {
		return "", func() {}, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return projectCfg, func() {}, nil
	}
	if doc == nil {
		doc = map[string]any{}
	}
	version, _ := doc["version"].(string)
	if version != "2" {
		return projectCfg, func() {}, nil
	}
	linters := yamlMap(doc, "linters")
	enable := yamlList(linters, "enable")
	for _, name := range []string{"cyclop", "funlen"} {
		if !yamlListContains(enable, name) {
			enable = append(enable, name)
		}
	}
	linters["enable"] = enable
	if disabled := yamlList(linters, "disable"); len(disabled) > 0 {
		filtered := disabled[:0]
		for _, item := range disabled {
			if name, ok := item.(string); ok && (name == "cyclop" || name == "funlen") {
				continue
			}
			filtered = append(filtered, item)
		}
		linters["disable"] = filtered
	}
	settings := yamlMap(linters, "settings")
	cyclop := yamlMap(settings, "cyclop")
	cyclop["max-complexity"] = spec.MaxCCN
	funlen := yamlMap(settings, "funlen")
	funlen["lines"] = spec.MaxFuncLines
	funlen["statements"] = spec.MaxFuncLines
	exclusions := yamlMap(linters, "exclusions")
	rules := yamlList(exclusions, "rules")
	var testRule map[string]any
	for _, item := range rules {
		rule, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if path, _ := rule["path"].(string); path == `_test\.go$` || path == `_test.go$` {
			testRule = rule
			break
		}
	}
	if testRule == nil {
		testRule = map[string]any{"path": `_test\.go$`}
		rules = append(rules, testRule)
	}
	testLinters := yamlList(testRule, "linters")
	for _, name := range []string{"cyclop", "funlen"} {
		if !yamlListContains(testLinters, name) {
			testLinters = append(testLinters, name)
		}
	}
	testRule["linters"] = testLinters
	exclusions["rules"] = rules
	merged, err := yaml.Marshal(doc)
	if err != nil {
		return "", func() {}, err
	}
	return writeTempGolangCIConfig(root, merged)
}

func writeTempGolangCIConfig(root string, raw []byte) (string, func(), error) {
	f, err := os.CreateTemp(root, ".sf-golangci-*.yml")
	if err != nil {
		return "", func() {}, err
	}
	path := f.Name()
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", func() {}, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", func() {}, err
	}
	return path, func() { _ = os.Remove(path) }, nil
}

func yamlMap(parent map[string]any, key string) map[string]any {
	if existing, ok := parent[key].(map[string]any); ok {
		return existing
	}
	created := map[string]any{}
	parent[key] = created
	return created
}

func yamlList(parent map[string]any, key string) []any {
	switch existing := parent[key].(type) {
	case []any:
		return existing
	case []string:
		out := make([]any, len(existing))
		for i, v := range existing {
			out[i] = v
		}
		return out
	default:
		return []any{}
	}
}

func yamlListContains(items []any, want string) bool {
	for _, item := range items {
		if s, ok := item.(string); ok && s == want {
			return true
		}
	}
	return false
}

func runBuiltin(name string, rep *Report, fn func() ([]Issue, error)) {
	start := time.Now()
	issues, err := fn()
	dur := time.Since(start)
	if err != nil {
		rep.Passed = false
		rep.Steps = append(rep.Steps, StepResult{
			Tool:     name,
			Status:   "fail",
			Duration: dur,
			Issues:   []Issue{{Tool: name, Severity: "error", Message: err.Error()}},
		})
		return
	}
	status := "pass"
	for _, iss := range issues {
		if iss.Severity == "error" {
			status = "fail"
			rep.Passed = false
			break
		}
	}
	rep.Steps = append(rep.Steps, StepResult{Tool: name, Status: status, Duration: dur, Issues: issues})
}

func recordMissing(rep *Report, ts ToolStatus, strict bool) {
	if strict {
		rep.Passed = false
		rep.Steps = append(rep.Steps, StepResult{
			Tool:   ts.Name,
			Status: "fail",
			Issues: []Issue{{Tool: ts.Name, Severity: "error", Message: "required tool missing (install: " + ts.InstallHint + ")"}},
		})
		return
	}
	rep.Steps = append(rep.Steps, StepResult{
		Tool:   ts.Name,
		Status: "skip",
		Note:   "not installed (" + ts.InstallHint + ")",
	})
}

func runExternal(rep *Report, name, dir string, env []string, bin string, args ...string) {
	start := time.Now()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	dur := time.Since(start)
	if err != nil {
		rep.Passed = false
		msg := strings.TrimSpace(buf.String())
		if msg == "" {
			msg = err.Error()
		}
		rep.Steps = append(rep.Steps, StepResult{
			Tool:     name,
			Status:   "fail",
			Duration: dur,
			Issues:   []Issue{{Tool: name, Severity: "error", Message: msg}},
		})
		return
	}
	rep.Steps = append(rep.Steps, StepResult{Tool: name, Status: "pass", Duration: dur})
}

func runDeadcode(rep *Report, root string, spec Spec, env []string, bin string) {
	runBuiltin("deadcode", rep, func() ([]Issue, error) {
		return checkDeadcode(root, spec, env, bin)
	})
}

func checkDeadcode(root string, spec Spec, env []string, bin string) ([]Issue, error) {
	run := func(args ...string) ([]byte, error) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = root
		cmd.Env = env
		return cmd.CombinedOutput()
	}
	out, err := run("./...")
	// A generated library may be consumed by a separate executable module.
	// Use test entry points only when the package graph has no main of its
	// own. Keep ordinary binaries rooted at main, and propagate tool errors.
	if err != nil && strings.TrimSpace(string(out)) == "deadcode: no main packages" {
		out, err = run("-test", "./...")
	}
	if err != nil {
		return nil, fmt.Errorf("deadcode: %w %s", err, strings.TrimSpace(string(out)))
	}
	var issues []Issue
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		filePart := line
		if idx := strings.Index(line, ":"); idx > 0 {
			filePart = line[:idx]
		}
		if MatchesIgnore(filePart, spec) {
			continue
		}
		issues = append(issues, Issue{Tool: "deadcode", Severity: "warning", File: filePart, Message: line})
	}
	return issues, nil
}

func checkWebTools(rep *Report, webDir, mode string, env []string, strict bool) {
	for _, tool := range []struct {
		name, config string
		args         []string
	}{
		{"biome", "biome.json", []string{"check", "."}},
		{"tsc", "tsconfig.json", []string{"--noEmit"}},
		{"knip", "knip.json", nil},
	} {
		if mode != "full" && tool.name != "biome" {
			continue
		}
		configured := fileExists(filepath.Join(webDir, tool.config))
		bin := filepath.Join(webDir, "node_modules", ".bin", tool.name)
		if fileExists(bin) && (configured || tool.name == "biome") {
			runExternal(rep, tool.name, webDir, env, bin, tool.args...)
		} else if configured {
			recordMissing(rep, ToolStatus{Name: tool.name, InstallHint: "install project dependencies in " + webDir}, strict)
		}
	}
}

func gitHasHead(root string) bool {
	cmd := exec.Command("git", "rev-parse", "--verify", "HEAD")
	cmd.Dir = root
	return cmd.Run() == nil
}

func gitStagedFiles(root string) []string {
	cmd := exec.Command("git", "diff", "--cached", "--name-only", "--diff-filter=ACMR")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}
	return files
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
