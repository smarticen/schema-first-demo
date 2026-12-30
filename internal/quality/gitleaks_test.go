package quality

import (
	"os"
	"path/filepath"
	"testing"

	"schema-first-demo/internal/migration"
)

func TestAtlasChecksumFindings(t *testing.T) {
	root := t.TempDir()
	sum := filepath.Join(root, generatedSum)
	dir := filepath.Dir(sum)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	migrationName := "001_access_history.sql"
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	const schema = "CREATE TABLE account(id INTEGER);\n"
	write(migrationName, schema)
	write("002_quota.sql", "ALTER TABLE account ADD COLUMN quota INTEGER;\n")
	atlas := migration.Atlas(lookPathInEnv("atlas", os.Environ()))
	if _, err := atlas.Run(filepath.Dir(dir), nil, "migrate", "hash", "--dir", "file://migrations"); err != nil {
		t.Fatal(err)
	}
	opts := CheckOptions{Root: root, Env: os.Environ()}
	const hit = `{"RuleID":"generic-api-key","File":"internal/data/sql/migrations/atlas.sum","StartLine":2,"EndLine":2}`
	issues, err := leakIssues(opts, []byte(`[`+hit+`,
      {"RuleID":"custom-rule","File":"internal/data/sql/migrations/atlas.sum","StartLine":2,"EndLine":2},
      {"RuleID":"generic-api-key","File":"internal/data/sql/migrations/atlas.sum","StartLine":2,"EndLine":3},
      {"RuleID":"generic-api-key","File":"internal/data/sql/migrations/atlas.sum","StartLine":1,"EndLine":1},
      {"RuleID":"generic-api-key","File":"internal/data/sql/migrations/001_access_history.sql","StartLine":2,"EndLine":2},
      {"RuleID":"generic-api-key","File":"other/atlas.sum","StartLine":2,"EndLine":2}]`))
	if err != nil || len(issues) != 5 || issues[0].Message != "custom-rule" {
		t.Fatalf("mixed findings: %v (%v)", issues, err)
	}

	blocked := func(reason string) {
		t.Helper()
		issues, err := leakIssues(opts, []byte("["+hit+"]"))
		if err != nil || len(issues) != 1 || issues[0].Severity != "error" {
			t.Fatalf("%s: lost finding (%v)", reason, err)
		}
	}
	opts.Env = []string{"PATH="}
	blocked("no verifier")
	opts.Env = os.Environ()
	write(migrationName, "SELECT 1;\n")
	blocked("modified migration")
	if err := os.Remove(filepath.Join(dir, migrationName)); err != nil {
		t.Fatal(err)
	}
	blocked("missing migration")
	write(migrationName, schema)
	write("003_more.sql", "SELECT 1;\n")
	blocked("extra migration")
	if err := os.Remove(filepath.Join(dir, "003_more.sql")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(sum)
	if err != nil {
		t.Fatal(err)
	}
	write("atlas.sum", string(data)+"unexpected-field\n")
	blocked("extra manifest field")
}

func TestGitleaksMalformedReportFailsClosed(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", "{"} {
		if _, err := leakIssues(CheckOptions{}, []byte(raw)); err == nil {
			t.Fatalf("accepted incomplete report %q", raw)
		}
	}
}
