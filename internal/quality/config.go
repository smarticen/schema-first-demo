// Package quality provides generated-file-aware quality shift-left configuration,
// built-in Go complexity/secret checks, jscpd baseline diffing, and tool orchestration.
package quality

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/lint"
	"schema-first-demo/templates"
)

// Spec captures normalized quality gate settings derived from sf.yaml.
type Spec struct {
	Name             string
	GoModule         string
	DB               string
	Preset           string // "minimal" | "standard" | "strict"
	MaxCCN           int
	MaxFuncLines     int
	JSCPDMinTokens   int
	JSCPDMinLines    int
	ExcludeGenerated bool
	ExtraIgnore      []string
	WebDir           string
	HasWebPackage    bool
	TypeScriptOnly   bool
}

// NormalizeSpec fills default thresholds based on Preset.
func NormalizeSpec(s Spec) Spec {
	if s.Preset == "" {
		s.Preset = "standard"
	}
	if s.WebDir == "" {
		s.WebDir = "web"
	}
	switch s.Preset {
	case "minimal":
		if s.MaxCCN <= 0 {
			s.MaxCCN = 20
		}
		if s.MaxFuncLines <= 0 {
			s.MaxFuncLines = 120
		}
	case "strict":
		if s.MaxCCN <= 0 {
			s.MaxCCN = 10
		}
		if s.MaxFuncLines <= 0 {
			s.MaxFuncLines = 60
		}
	default:
		s.Preset = "standard"
		if s.MaxCCN <= 0 {
			s.MaxCCN = 12
		}
		if s.MaxFuncLines <= 0 {
			s.MaxFuncLines = 80
		}
	}
	if s.JSCPDMinTokens <= 0 {
		s.JSCPDMinTokens = 50
	}
	if s.JSCPDMinLines <= 0 {
		s.JSCPDMinLines = 5
	}
	return s
}

// GeneratedIgnorePatterns returns the canonical glob ignore list for sf-generated files.
func GeneratedIgnorePatterns() []string {
	return []string{
		"**/*.pb.go",
		"**/*_gen.go",
		"internal/data/db/**",
		"internal/server/webdist/**",
		"cmd/server/wire_gen.go",
		"internal/conf/*.pb.go",
		"openapi.yaml",
		"topology.mmd",
		"topology.json",
		"topology.c4",
		"internal/data/sql/snapshot/**",
		".sf/**",
		"out/**",
		"bin/**",
		"web/src/gen/**",
		"web/dist/**",
		"web/node_modules/**", "web/.build/**", "web/server/gen/**",
		"**/node_modules/**", "**/.build/**",
	}
}

// IsGeneratedPath reports whether a slash-separated relative path belongs to generated output
// or tooling scratch directories that must be excluded from hand-written quality checks.
func IsGeneratedPath(rel string) bool {
	p := filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	base := filepath.Base(p)
	if strings.HasSuffix(base, ".pb.go") || strings.HasSuffix(base, "_gen.go") {
		return true
	}
	for _, prefix := range []string{
		"internal/data/db/",
		"internal/server/webdist/",
		"internal/data/sql/snapshot/",
		".sf/",
		"out/",
		"bin/",
		"web/src/gen/",
		"web/dist/",
		"web/node_modules/", "web/.build/", "web/server/gen/",
	} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	for _, exact := range []string{
		"cmd/server/wire_gen.go",
		"openapi.yaml",
		"topology.mmd",
		"topology.json",
		"topology.c4",
	} {
		if p == exact {
			return true
		}
	}
	return false
}

// MatchesIgnore reports whether rel should be ignored given Spec.
func MatchesIgnore(rel string, spec Spec) bool {
	p := filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	if spec.ExcludeGenerated && spec.WebDir != "" && spec.WebDir != "web" {
		if rest, ok := strings.CutPrefix(p, filepath.ToSlash(spec.WebDir)+"/"); ok && IsGeneratedPath("web/"+rest) {
			return true
		}
	}
	if spec.ExcludeGenerated && IsGeneratedPath(p) {
		return true
	}
	for _, pat := range spec.ExtraIgnore {
		clean := filepath.ToSlash(strings.TrimSpace(pat))
		if clean == "" {
			continue
		}
		if strings.HasSuffix(clean, "/**") && strings.HasPrefix(p, strings.TrimSuffix(clean, "/**")+"/") {
			return true
		}
		if matched, err := filepath.Match(clean, p); err == nil && matched {
			return true
		}
		if matched, err := filepath.Match(clean, filepath.Base(p)); err == nil && matched {
			return true
		}
	}
	return false
}

// RenderGolangCILintYAML emits a golangci-lint v2 config aligned with Kratos Clean Architecture.
func RenderGolangCILintYAML(s Spec) []byte {
	s = NormalizeSpec(s)
	var b strings.Builder
	b.WriteString(`version: "2"

linters:
  enable:
    - govet
    - errcheck
    - staticcheck
    - ineffassign
    - unused
    - cyclop
    - funlen
`)
	if s.Preset != "minimal" {
		b.WriteString(`    - gosec
    - gocognit
`)
	}
	if s.GoModule != "" {
		b.WriteString(`    - depguard
`)
	}
	if s.ExcludeGenerated {
		b.WriteString(`  exclusions:
    paths:
      - \.pb\.go$
      - _gen\.go$
      - ^internal/data/db/
      - ^internal/data/sql/snapshot/
      - ^cmd/server/wire_gen\.go$
      - ^\.sf/
      - ^out/
      - ^bin/
    rules:
      - path: _test\.go$
        linters:
          - cyclop
          - funlen
          - gosec
          - errcheck
`)
	}
	b.WriteString(`  settings:
    errcheck:
      exclude-functions:
        - (io.Closer).Close
        - (*os.File).Close
        - (*database/sql.Rows).Close
`)
	fmt.Fprintf(&b, `    cyclop:
      max-complexity: %d
    funlen:
      lines: %d
      statements: %d
`, s.MaxCCN, s.MaxFuncLines, s.MaxFuncLines)
	if s.Preset != "minimal" {
		fmt.Fprintf(&b, `    gocognit:
      min-complexity: %d
`, s.MaxCCN*2)
	}
	if s.GoModule != "" {
		b.WriteString(RenderDepguardRules(s.GoModule))
	}
	return []byte(b.String())
}

// RenderDepguardRules renders the golangci-lint depguard rule block from the
// canonical Clean Architecture boundary spec in internal/lint.
func RenderDepguardRules(goModule string) string {
	var b strings.Builder
	b.WriteString("    depguard:\n      rules:\n")
	for _, boundary := range lint.LayerBoundaries(goModule) {
		fmt.Fprintf(&b, "        %s:\n          files:\n            - \"**/internal/%s/**\"\n          deny:\n", boundary.Name, boundary.Layer)
		for _, deny := range boundary.Deny {
			fmt.Fprintf(&b, "            - pkg: \"%s%s\"\n              desc: %q\n", goModule, deny.Prefix, deny.Reason)
		}
	}
	return b.String()
}

// RenderJSCPDJSON emits .jscpd.json ignoring generated output and tests.
func RenderJSCPDJSON(s Spec) []byte {
	s = NormalizeSpec(s)
	ignore := []string{"**/*_test.go", "**/*.test.mjs", ".git/**"}
	if s.ExcludeGenerated {
		for _, pattern := range GeneratedIgnorePatterns() {
			if suffix, ok := strings.CutPrefix(pattern, "web/"); ok {
				pattern = filepath.ToSlash(filepath.Join(s.WebDir, suffix))
			}
			ignore = append(ignore, pattern)
		}
	}
	ignore = append(ignore, s.ExtraIgnore...)
	cfg := map[string]any{
		"threshold": 5,
		"minTokens": s.JSCPDMinTokens,
		"minLines":  s.JSCPDMinLines,
		"mode":      "mild",
		"reporters": []string{"json"},
		"output":    ".sf/jscpd-report",
		"ignore":    ignore,
		"format":    []string{"go", "typescript", "javascript", "tsx", "jsx"},
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	return append(raw, '\n')
}

// RenderGitleaksTOML emits .gitleaks.toml extending defaults with generated-path allowlists.
func RenderGitleaksTOML() []byte {
	return []byte(`title = "Schema-First Gitleaks Configuration"

[extend]
useDefault = true

[allowlist]
description = "Ignore generated scratch directories and snapshots"
paths = [
  '''^\.sf/''',
  '''^out/''',
  '''^internal/data/sql/snapshot/''',
  '''(^|/)node_modules/''',
  '''(^|/)\.build/''',
  '''\.jscpd-baseline\.json$''',
]
`)
}

// RenderSGConfigYAML emits sgconfig.yml pointing ast-grep at .sf/rules.
func RenderSGConfigYAML() []byte {
	return []byte(`ruleDirs:
  - .sf/rules
`)
}

// RenderASTRulesYAML emits starter Go ast-grep rules enforcing Clean Architecture hygiene.
func RenderASTRulesYAML() []byte {
	return []byte(`id: no-fmt-print-in-biz
language: go
severity: warning
message: "Avoid fmt.Print* in internal/biz; return errors or use structured logging at the boundary."
files:
  - "internal/biz/**/*.go"
ignores:
  - "**/*_test.go"
  - "**/*_gen.go"
rule:
  any:
    - pattern: fmt.Println($$$)
    - pattern: fmt.Printf($$$)
    - pattern: fmt.Print($$$)
---
id: no-sql-open-outside-data
language: go
severity: error
message: "Database connections (sql.Open) belong only in internal/data."
files:
  - "internal/**/*.go"
ignores:
  - "internal/data/**/*.go"
  - "**/*_test.go"
  - "**/*_gen.go"
rule:
  pattern: sql.Open($$$)
`)
}

// RenderLefthookYAML emits a speed-tiered parallel lefthook.yml configuration.
func RenderLefthookYAML(s Spec) []byte {
	s = NormalizeSpec(s)
	var b strings.Builder
	b.WriteString(`pre-commit:
  parallel: true
  commands:
    quality-staged:
      run: sf quality check --staged
    gitleaks:
      run: gitleaks protect --staged --redact
      skip:
        - ref
`)
	if s.HasWebPackage {
		fmt.Fprintf(&b, `    biome:
      root: %s/
      glob: "*.{js,ts,jsx,tsx,json}"
      run: npx biome check --write --no-errors-on-unmatched {staged_files}
      stage_fixed: true
`, s.WebDir)
	}
	b.WriteString(`
pre-push:
  parallel: true
  commands:
    verify:
      run: sf verify --check-drift
`)
	return []byte(b.String())
}

// RenderBiomeJSON emits a minimal Biome config excluding generated SDK and dist output.
func RenderBiomeJSON() []byte {
	raw, err := templates.FS.ReadFile("typescript/biome.json")
	if err != nil {
		panic(err)
	}
	return raw
}

// RenderKnipJSON emits a minimal Knip config excluding generated SDK files.
func RenderKnipJSON() []byte {
	cfg := map[string]any{
		"$schema": "https://unpkg.com/knip@5/schema.json",
		"ignore":  []string{"src/gen/**", "server/gen/**", "dist/**", ".build/**"},
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	return append(raw, '\n')
}
