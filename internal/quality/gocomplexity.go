package quality

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// CheckGoComplexity inspects non-generated, non-test Go files using go/ast
// to enforce MaxCCN (McCabe cyclomatic complexity) and MaxFuncLines.
func CheckGoComplexity(root string, spec Spec, onlyFiles []string) ([]Issue, error) {
	spec = NormalizeSpec(spec)
	targets, err := collectFiles(root, spec, onlyFiles, func(rel string) bool {
		return strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go")
	})
	if err != nil {
		return nil, err
	}
	var issues []Issue
	fset := token.NewFileSet()
	for _, rel := range targets {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		f, err := parser.ParseFile(fset, abs, nil, parser.ParseComments)
		if err != nil {
			continue
		}
		if hasGeneratedBanner(f) {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			start := fset.Position(fn.Pos()).Line
			end := fset.Position(fn.End()).Line
			lines := end - start + 1
			if lines > spec.MaxFuncLines {
				issues = append(issues, Issue{
					Tool:     "go-complexity",
					Severity: "error",
					File:     rel,
					Line:     start,
					Message:  fmt.Sprintf("function %s has %d lines (max %d)", fn.Name.Name, lines, spec.MaxFuncLines),
				})
			}
			ccn := calcCCN(fn.Body)
			if ccn > spec.MaxCCN {
				issues = append(issues, Issue{
					Tool:     "go-complexity",
					Severity: "error",
					File:     rel,
					Line:     start,
					Message:  fmt.Sprintf("function %s has cyclomatic complexity %d (max %d)", fn.Name.Name, ccn, spec.MaxCCN),
				})
			}
		}
	}
	return issues, nil
}

func hasGeneratedBanner(f *ast.File) bool {
	for _, cg := range f.Comments {
		txt := cg.Text()
		if strings.Contains(txt, "Code generated") && strings.Contains(txt, "DO NOT EDIT") {
			return true
		}
		if cg.Pos() > f.Package {
			break
		}
	}
	return false
}

func calcCCN(body *ast.BlockStmt) int {
	ccn := 1
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			ccn++
		case *ast.BinaryExpr:
			if node.Op == token.LAND || node.Op == token.LOR {
				ccn++
			}
		}
		return true
	})
	return ccn
}

type secretPattern struct {
	name string
	re   *regexp.Regexp
}

var builtinSecretPatterns = []secretPattern{
	{name: "AWS Access Key", re: regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
	{name: "GitHub Token", re: regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36}\b`)},
	{name: "GitHub Fine-Grained PAT", re: regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{60,}\b`)},
	{name: "Slack Token", re: regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z-]{10,}\b`)},
	{name: "Private Key Block", re: regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`)},
	{name: "API Secret Key", re: regexp.MustCompile(`\bsk-(?:proj-)?[A-Za-z0-9_-]{32,}\b`)},
}

// CheckSecrets scans non-generated text files for high-confidence leaked secret patterns.
// It serves as a zero-dependency baseline when gitleaks is not installed.
func CheckSecrets(root string, spec Spec, onlyFiles []string) ([]Issue, error) {
	spec = NormalizeSpec(spec)
	targets, err := collectFiles(root, spec, onlyFiles, func(rel string) bool {
		if strings.HasSuffix(rel, ".jscpd-baseline.json") || strings.HasSuffix(rel, ".sum") || strings.HasSuffix(rel, ".lock") {
			return false
		}
		ext := strings.ToLower(filepath.Ext(rel))
		switch ext {
		case ".go", ".ts", ".tsx", ".js", ".jsx", ".yaml", ".yml", ".json", ".toml", ".env", ".sql", ".proto", ".sh", ".md":
			return true
		}
		return filepath.Base(rel) == ".env"
	})
	if err != nil {
		return nil, err
	}
	var issues []Issue
	for _, rel := range targets {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(abs)
		if err != nil || info.Size() > 1<<20 {
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		lines := strings.Split(string(raw), "\n")
		for idx, line := range lines {
			if strings.Contains(line, "gitleaks:allow") {
				continue
			}
			for _, pat := range builtinSecretPatterns {
				if pat.re.MatchString(line) {
					issues = append(issues, Issue{
						Tool:     "builtin-secrets",
						Severity: "error",
						File:     rel,
						Line:     idx + 1,
						Message:  fmt.Sprintf("possible hardcoded %s detected (value redacted)", pat.name),
					})
				}
			}
		}
	}
	return issues, nil
}

func collectFiles(root string, spec Spec, onlyFiles []string, match func(rel string) bool) ([]string, error) {
	if len(onlyFiles) > 0 {
		var out []string
		for _, f := range onlyFiles {
			rel := filepath.ToSlash(strings.TrimPrefix(f, "./"))
			if filepath.IsAbs(f) {
				if r, err := filepath.Rel(root, f); err == nil {
					rel = filepath.ToSlash(r)
				}
			}
			if MatchesIgnore(rel, spec) || !match(rel) {
				continue
			}
			if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil && !st.IsDir() {
				out = append(out, rel)
			}
		}
		return out, nil
	}
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "vendor" {
				return fs.SkipDir
			}
			if spec.ExcludeGenerated && (relSlash == ".sf" || relSlash == "out" || relSlash == "bin" || relSlash == "internal/data/db" || relSlash == "internal/data/sql/snapshot" || relSlash == "web/dist" || relSlash == "web/src/gen") {
				return fs.SkipDir
			}
			return nil
		}
		if MatchesIgnore(relSlash, spec) || !match(relSlash) {
			return nil
		}
		out = append(out, relSlash)
		return nil
	})
	return out, err
}
