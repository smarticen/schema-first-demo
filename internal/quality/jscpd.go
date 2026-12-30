package quality

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// BaselineFile is the repository-root baseline file for incremental duplication checks.
const BaselineFile = ".jscpd-baseline.json"

// Baseline stores accepted historical duplication fingerprints so only new clones fail.
type Baseline struct {
	Version int                `json:"version"`
	Clones  []CloneFingerprint `json:"clones"`
}

// CloneFingerprint uniquely identifies a duplicated code block pair.
type CloneFingerprint struct {
	Key         string `json:"key"`
	Format      string `json:"format"`
	FirstFile   string `json:"first_file"`
	FirstStart  int    `json:"first_start"`
	FirstEnd    int    `json:"first_end"`
	SecondFile  string `json:"second_file"`
	SecondStart int    `json:"second_start"`
	SecondEnd   int    `json:"second_end"`
	Lines       int    `json:"lines"`
	Tokens      int    `json:"tokens"`
}

type jscpdReport struct {
	Duplicates []struct {
		Format    string `json:"format"`
		Lines     int    `json:"lines"`
		Tokens    int    `json:"tokens"`
		Fragment  string `json:"fragment"`
		FirstFile struct {
			Name     string             `json:"name"`
			Start    int                `json:"start"`
			End      int                `json:"end"`
			StartLoc struct{ Line int } `json:"startLoc"`
			EndLoc   struct{ Line int } `json:"endLoc"`
		} `json:"firstFile"`
		SecondFile struct {
			Name     string             `json:"name"`
			Start    int                `json:"start"`
			End      int                `json:"end"`
			StartLoc struct{ Line int } `json:"startLoc"`
			EndLoc   struct{ Line int } `json:"endLoc"`
		} `json:"secondFile"`
	} `json:"duplicates"`
}

// ParseJSCPDReport converts a jscpd JSON report into normalized fingerprints.
func ParseJSCPDReport(raw []byte) ([]CloneFingerprint, error) {
	var rep jscpdReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, fmt.Errorf("parse jscpd report: %w", err)
	}
	out := make([]CloneFingerprint, 0, len(rep.Duplicates))
	for _, d := range rep.Duplicates {
		f1 := filepath.ToSlash(strings.TrimPrefix(d.FirstFile.Name, "./"))
		f2 := filepath.ToSlash(strings.TrimPrefix(d.SecondFile.Name, "./"))
		s1, e1 := d.FirstFile.Start, d.FirstFile.End
		if s1 == 0 {
			s1 = d.FirstFile.StartLoc.Line
		}
		if e1 == 0 {
			e1 = d.FirstFile.EndLoc.Line
		}
		s2, e2 := d.SecondFile.Start, d.SecondFile.End
		if s2 == 0 {
			s2 = d.SecondFile.StartLoc.Line
		}
		if e2 == 0 {
			e2 = d.SecondFile.EndLoc.Line
		}
		if f1 > f2 || (f1 == f2 && s1 > s2) {
			f1, f2 = f2, f1
			s1, s2 = s2, s1
			e1, e2 = e2, e1
		}
		norm := strings.Join(strings.Fields(d.Fragment), " ")
		sum := sha256.Sum256([]byte(d.Format + "|" + f1 + "|" + f2 + "|" + norm))
		out = append(out, CloneFingerprint{
			Key:         hex.EncodeToString(sum[:8]),
			Format:      d.Format,
			FirstFile:   f1,
			FirstStart:  s1,
			FirstEnd:    e1,
			SecondFile:  f2,
			SecondStart: s2,
			SecondEnd:   e2,
			Lines:       d.Lines,
			Tokens:      d.Tokens,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		if out[i].FirstFile != out[j].FirstFile {
			return out[i].FirstFile < out[j].FirstFile
		}
		return out[i].FirstStart < out[j].FirstStart
	})
	return out, nil
}

// DiffClones returns clones present in current whose Key is not recorded in baseline.
func DiffClones(current, baseline []CloneFingerprint) []CloneFingerprint {
	seen := make(map[string]int, len(baseline))
	for _, b := range baseline {
		seen[b.Key]++
	}
	var added []CloneFingerprint
	for _, c := range current {
		if seen[c.Key] > 0 {
			seen[c.Key]--
			continue
		}
		added = append(added, c)
	}
	return added
}

// LoadBaseline reads .jscpd-baseline.json if present; returns an empty baseline if absent.
func LoadBaseline(path string) (*Baseline, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Baseline{Version: 1, Clones: []CloneFingerprint{}}, nil
		}
		return nil, err
	}
	var b Baseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &b, nil
}

// SaveBaseline writes clones to path deterministically.
func SaveBaseline(path string, clones []CloneFingerprint) error {
	if clones == nil {
		clones = []CloneFingerprint{}
	}
	b := Baseline{Version: 1, Clones: clones}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// Go and TypeScript generators may use ordinary filenames such as article.go
// or sdk.ts in a published module.
// Exclude their exact paths before clone detection, so a generated match
// cannot hide a second occurrence in hand-written code. Keep the project's
// config untouched and recalculate on every run in case ownership changes.
func cloneScanConfig(root string, spec Spec) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(root, ".jscpd.json"))
	if os.IsNotExist(err) {
		raw = RenderJSCPDJSON(spec)
	} else if err != nil {
		return nil, err
	}
	if !spec.ExcludeGenerated {
		return raw, nil
	}
	files, err := collectFiles(root, spec, nil, func(name string) bool {
		ext := filepath.Ext(name)
		return (ext == ".ts" || ext == ".tsx" || (ext == ".go" && !spec.TypeScriptOnly)) &&
			!strings.ContainsAny(name, "*?[]{}()!")
	})
	if err != nil {
		return nil, err
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, fmt.Errorf("read .jscpd.json: %w", err)
	}
	if config == nil {
		return nil, fmt.Errorf(".jscpd.json must contain an object")
	}
	var ignore []any
	switch current := config["ignore"].(type) {
	case []any:
		ignore = current
	case string:
		ignore = []any{current}
	case nil:
	default:
		return nil, fmt.Errorf("invalid ignore setting in .jscpd.json")
	}
	fset := token.NewFileSet()
	for _, path := range files {
		abs := filepath.Join(root, path)
		if st, err := os.Lstat(abs); err != nil || !st.Mode().IsRegular() {
			continue
		}
		if filepath.Ext(path) != ".go" {
			if body, err := os.ReadFile(abs); err == nil && IsGeneratedSDKFile(body) {
				ignore = append(ignore, path)
			}
			continue
		}
		file, err := parser.ParseFile(fset, abs, nil, parser.PackageClauseOnly|parser.ParseComments)
		if err == nil && ast.IsGenerated(file) {
			ignore = append(ignore, path)
		}
	}
	if len(ignore) > 0 {
		config["ignore"] = ignore
	}
	return json.Marshal(config)
}

func runJSCPDReport(root string, env []string, spec Spec) ([]CloneFingerprint, error) {
	reportDir := filepath.Join(root, ".sf", "jscpd-report")
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return nil, err
	}
	config, err := cloneScanConfig(root, spec)
	if err != nil {
		return nil, err
	}
	cfgPath := filepath.Join(reportDir, "settings.json")
	if err := os.WriteFile(cfgPath, config, 0644); err != nil {
		return nil, err
	}
	args := []string{"--config", cfgPath, "--reporters", "json", "--output", reportDir, "--silent", "."}
	bin := lookPathInEnv("jscpd", env)
	if bin == "" {
		return nil, fmt.Errorf("jscpd not found")
	}
	reportPath := filepath.Join(reportDir, "jscpd-report.json")
	if err := os.Remove(reportPath); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	cmd.Env = env
	// jscpd may exit non-zero when threshold is exceeded; we still inspect the JSON report.
	out, runErr := cmd.CombinedOutput()
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("jscpd failed: %w\n%s", runErr, string(out))
		}
		return nil, fmt.Errorf("read jscpd report %s: %w", reportPath, err)
	}
	return ParseJSCPDReport(raw)
}

// UpdateBaseline runs jscpd and writes the current clone set to .jscpd-baseline.json.
func UpdateBaseline(root string, env []string, spec Spec) (int, error) {
	clones, err := runJSCPDReport(root, env, spec)
	if err != nil {
		return 0, err
	}
	if err := SaveBaseline(filepath.Join(root, BaselineFile), clones); err != nil {
		return 0, err
	}
	return len(clones), nil
}

// CheckJSCPD executes jscpd and fails only on newly introduced clones not in .jscpd-baseline.json.
func CheckJSCPD(root string, env []string, spec Spec) ([]Issue, error) {
	clones, err := runJSCPDReport(root, env, spec)
	if err != nil {
		return nil, err
	}
	base, err := LoadBaseline(filepath.Join(root, BaselineFile))
	if err != nil {
		return nil, err
	}
	newClones := DiffClones(clones, base.Clones)
	issues := make([]Issue, 0, len(newClones))
	for _, c := range newClones {
		issues = append(issues, Issue{
			Tool:     "jscpd",
			Severity: "error",
			File:     c.FirstFile,
			Line:     c.FirstStart,
			Message: fmt.Sprintf("new duplicated block (%d lines, %d tokens): %s:%d-%d <-> %s:%d-%d",
				c.Lines, c.Tokens, c.FirstFile, c.FirstStart, c.FirstEnd, c.SecondFile, c.SecondStart, c.SecondEnd),
		})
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
