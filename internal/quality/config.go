// Package quality provides generated-file-aware quality shift-left configuration,
// built-in Go complexity/secret checks, jscpd baseline diffing, and tool orchestration.
package quality

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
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
		"web/node_modules/**",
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
		"internal/data/sql/snapshot/",
		".sf/",
		"out/",
		"bin/",
		"web/src/gen/",
		"web/dist/",
		"web/node_modules/",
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
`)
	if s.Preset != "minimal" {
		b.WriteString(`    - gosec
    - gocognit
    - funlen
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
	if s.Preset != "minimal" {
		fmt.Fprintf(&b, `    gocognit:
      min-complexity: %d
    funlen:
      lines: %d
      statements: %d
`, s.MaxCCN*2, s.MaxFuncLines, s.MaxFuncLines)
	}
	if s.GoModule != "" {
		fmt.Fprintf(&b, `    depguard:
      rules:
        service-no-data:
          files:
            - "**/internal/service/**"
          deny:
            - pkg: "%s/internal/data"
              desc: "service must depend on biz, never data"
        biz-pure:
          files:
            - "**/internal/biz/**"
          deny:
            - pkg: "%s/internal/service"
              desc: "biz must remain independent of service"
            - pkg: "%s/internal/data"
              desc: "biz must remain independent of data"
        data-no-service-or-api:
          files:
            - "**/internal/data/**"
          deny:
            - pkg: "%s/internal/service"
              desc: "data must not depend on service"
            - pkg: "%s/api"
              desc: "data must not depend on api DTO packages"
`, s.GoModule, s.GoModule, s.GoModule, s.GoModule, s.GoModule)
	}
	return []byte(b.String())
}

// RenderJSCPDJSON emits .jscpd.json ignoring generated output and tests.
func RenderJSCPDJSON(s Spec) []byte {
	s = NormalizeSpec(s)
	ignore := []string{"**/*_test.go", ".git/**"}
	if s.ExcludeGenerated {
		ignore = append(ignore, GeneratedIgnorePatterns()...)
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
	cfg := map[string]any{
		"$schema": "https://biomejs.dev/schemas/1.9.4/schema.json",
		"files": map[string]any{
			"ignore": []string{"src/gen/**", "dist/**", "node_modules/**"},
		},
		"linter": map[string]any{
			"enabled": true,
			"rules":   map[string]any{"recommended": true},
		},
		"formatter": map[string]any{
			"enabled":     true,
			"indentStyle": "space",
			"indentWidth": 2,
		},
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	return append(raw, '\n')
}

// RenderKnipJSON emits a minimal Knip config excluding generated SDK files.
func RenderKnipJSON() []byte {
	cfg := map[string]any{
		"$schema": "https://unpkg.com/knip@5/schema.json",
		"ignore":  []string{"src/gen/**", "dist/**"},
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	return append(raw, '\n')
}
