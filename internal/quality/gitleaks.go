package quality

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"schema-first-demo/internal/migration"
)

const generatedSum = "internal/data/sql/migrations/atlas.sum"

var atlasSums = []string{
	generatedSum,
	"schema/sql/migrations/atlas.sum",
	"schema/sql/sqlite/migrations/atlas.sum",
	"schema/sql/postgres/migrations/atlas.sum",
	"schema/sql/mysql/migrations/atlas.sum",
}

// Staged content can differ from disk, so only verify local full-scan findings.
func runGitleaks(rep *Report, opts CheckOptions, bin string, args ...string) {
	if opts.Mode == "staged" || !slices.ContainsFunc(atlasSums, func(p string) bool { return fileExists(filepath.Join(opts.Root, p)) }) {
		runExternal(rep, "gitleaks", opts.Root, opts.Env, bin, args...)
		return
	}
	runBuiltin("gitleaks", rep, func() ([]Issue, error) {
		// Reserve a distinct status for findings. A scanner/config failure
		// must never be mistaken for an otherwise clean report.
		cmd := exec.Command(bin, append(args, "--exit-code=23", "--report-format=json", "--report-path=-")...)
		cmd.Dir, cmd.Env = opts.Root, opts.Env
		raw, err := cmd.Output()
		if err == nil {
			return nil, nil
		}
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 23 {
			return nil, fmt.Errorf("gitleaks scan failed: %w", err)
		}
		return leakIssues(opts, raw)
	})
}

// Parse metadata only. Neither matches nor secrets go into the quality log.
func leakIssues(opts CheckOptions, raw []byte) ([]Issue, error) {
	var findings []struct {
		File, RuleID       string
		StartLine, EndLine int
	}
	if err := json.Unmarshal(raw, &findings); err != nil || len(findings) == 0 {
		return nil, fmt.Errorf("invalid gitleaks findings report")
	}
	checked := map[string]map[int]bool{}
	var issues []Issue
	for _, f := range findings {
		path := filepath.ToSlash(f.File)
		if f.RuleID == "generic-api-key" && f.StartLine == f.EndLine && f.StartLine > 1 && slices.Contains(atlasSums, path) {
			rows, ok := checked[path]
			if !ok {
				rows = atlasChecksumRows(filepath.Join(opts.Root, path), migration.Atlas(lookPathInEnv("atlas", opts.Env)))
				checked[path] = rows
			}
			if rows[f.StartLine] {
				continue
			}
		}
		issues = append(issues, Issue{Tool: "gitleaks", Severity: "error", File: f.File, Line: f.StartLine, Message: f.RuleID})
	}
	return issues, nil
}

// Limit recognition to a versioned migration name and one Atlas h1 checksum.
// Atlas verifies the entire history, including the ordered, cumulative hashes.
var atlasSumRow = regexp.MustCompile(`^[0-9]+(_[a-z]+)+\.sql h1:[A-Za-z0-9+/]{43}=$`)

func atlasChecksumRows(path string, atlas migration.Atlas) map[int]bool {
	dir, cleanup, err := migration.MaterializedHistory(filepath.Dir(path))
	if err != nil {
		return nil
	}
	defer cleanup()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) < 2 {
		return nil
	}
	for _, file := range entries {
		if !file.Type().IsRegular() || (file.Name() != "atlas.sum" && !strings.HasSuffix(file.Name(), ".sql")) {
			return nil
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(entries) || atlas.CheckHistory(dir) != nil {
		return nil
	}
	rows := map[int]bool{}
	for i, line := range lines[1:] {
		if !strings.HasPrefix(line, entries[i].Name()+" ") {
			return nil
		}
		if atlasSumRow.MatchString(line) {
			rows[i+2] = true
		}
	}
	return rows
}
