//go:build examples

package tests

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"testing"

	"schema-first-demo/internal/cli"
)

// The examples own the contracts and assertions. Exercise a new instance in a
// temporary copy of its real module, without installing sf or editing the app.
func TestPatterns(t *testing.T) {
	t.Run("todo", func(t *testing.T) {
		project := copyProject(t, "todo")
		runSF(t, project, "template", "extract", "templates/languages/go/modules/subscriber-candidate",
			"--from", "apps/api/internal/audit", "--name", "audit", "subscriber.go", "subscriber_test.go")
		addModule(t, project, "go", "created-subscriber", "apps/api/internal/audit", "audit", "--check")
		addModule(t, project, "go", "created-subscriber", "apps/api/internal/metrics", "metrics")
		addModule(t, project, "go", "subscriber-candidate", "apps/api/internal/metrics", "metrics", "--check")
		testPackages(t, project, []string{"./internal/metrics", "./internal/audit"},
			"metrics.TestCreatedSubscribers", "audit.TestCreatedSubscribers")
	})
	t.Run("wiki", func(t *testing.T) {
		project := copyProject(t, "wiki")
		const domain = "apps/api/internal/domain"
		// Use the project's actual extension points. Only new skeletons should
		// match the template byte for byte. Existing commands belong to Wiki.
		addModule(t, project, "go", "actor", domain, "audit", "--add-missing", "--dry-run")
		addModule(t, project, "go", "actor", domain, "audit", "--add-missing")
		fixture := filepath.Join("..", "examples", "wiki", "apps/api/tests/testdata/saved_filter/saved_filter.go")
		copyPatternFile(t, fixture, filepath.Join(project, domain, "saved_filter.go"))
		for _, module := range []struct{ lang, pattern, dir, name string }{
			{"go", "actor", domain, "revision_log"},
			{"go", "resource", domain, "saved_filter"},
			{"go", "connector", "apps/api/internal/connector", "handbook"},
			{"go", "parser", "apps/api/internal/ingest", "sample_records"},
			{"yaml", "callout", "apps/api/schema/wiki/callouts", "notice"},
		} {
			addModule(t, project, module.lang, module.pattern, module.dir, module.name, "--add-missing", "--dry-run")
			addModule(t, project, module.lang, module.pattern, module.dir, module.name, "--add-missing")
			addModule(t, project, module.lang, module.pattern, module.dir, module.name, "--check")
		}
		patternCommand(t, project, "task", "catalog")
		for _, file := range []string{"apps/api/internal/document/callouts.go", "apps/web/client/wiki/callouts.ts"} {
			body, err := os.ReadFile(filepath.Join(project, file))
			if err != nil || !bytes.Contains(body, []byte(`"notice"`)) {
				t.Fatalf("missing new callout in %s: %v", file, err)
			}
		}
		patternCommand(t, project, "task", "check:sql")
		patternCommand(t, project, "task", "sql")
		required := []string{"ingest.TestSampleRecordsParserCancellation", "ingest.TestEventLogParserCancellation",
			"ingest.TestEventLogParser", "document.TestCalloutSnapshot", "catalog.TestCalloutCatalog", "connector.TestHandbookCanceledTraversal", "data.TestReadingListPages",
			"data.TestReadingListRecords", "domain.TestAuditActor", "domain.TestRevisionLogActor"}
		for _, resource := range []string{"Space", "Source", "MetaSchema", "WikiPage", "ReadingList", "SavedFilter"} {
			required = append(required, "domain.Test"+resource+"ResourceGuards")
		}
		testPackages(t, project, []string{"./internal/domain", "./internal/data", "./internal/service", "./internal/connector", "./internal/ingest", "./internal/document", "./tools/catalog"}, required...)
		testPackages(t, project, []string{"./tests/integration", "-run=^Test(ReadingList|EventLog|AuditFailureRollsBackPublication)"},
			"integration.TestEventLogCitations", "integration.TestAuditFailureRollsBackPublication", "integration.TestReadingListLifecycle", "integration.TestReadingListTransaction", "integration.TestReadingListProgress",
			"integration.TestReadingListConcurrentChanges", "integration.TestReadingListDelivery")
	})
}

func copyProject(t *testing.T, name string) string {
	t.Helper()
	source := filepath.Join("..", "examples", name)
	project := t.TempDir()
	dirs := []string{"templates", "apps/api/api", "apps/api/internal"}
	files := []string{"apps/api/go.mod", "apps/api/go.sum"}
	if name == "wiki" {
		dirs = append(dirs, "apps/api/schema/wiki", "apps/api/tools/catalog", "apps/api/schema/sql", "apps/api/tools/queries", "apps/api/tests/integration")
		files = append(files, "apps/api/sqlc.yaml", "Taskfile.yml")
	}
	for _, dir := range dirs {
		if err := os.CopyFS(filepath.Join(project, dir), os.DirFS(filepath.Join(source, dir))); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range files {
		copyPatternFile(t, filepath.Join(source, file), filepath.Join(project, file))
	}
	return project
}

func copyPatternFile(t *testing.T, src, dst string) {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0644); err != nil {
		t.Fatal(err)
	}
}

func patternCommand(t *testing.T, project, tool string, args ...string) {
	t.Helper()
	cmd := exec.Command(tool, args...)
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", tool, args, err, out)
	}
}

func addModule(t *testing.T, project, lang, pattern, dir, name string, flags ...string) {
	t.Helper()
	runSF(t, project, append([]string{"add", "module", pattern, dir, "--lang", lang, "--name", name}, flags...)...)
}

func runSF(t *testing.T, project string, args ...string) {
	t.Helper()
	cmd := cli.NewRootCommand()
	cmd.SetArgs(append(args, "-d", project))
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func testPackages(t *testing.T, project string, packages []string, required ...string) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"test", "-json", "-mod=readonly", "-count=1"}, packages...)...)
	cmd.Dir = filepath.Join(project, "apps/api")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go test: %v\n%s\n%s", err, &stderr, out)
	}
	// A missing test file, a skip or a build tag must not count as a pass.
	passed := make(map[string]bool)
	for line := range bytes.Lines(out) {
		var event struct{ Action, Package, Test string }
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		if event.Action == "pass" && event.Test != "" {
			passed[path.Base(event.Package)+"."+event.Test] = true
		}
	}
	for _, name := range required {
		if !passed[name] {
			t.Errorf("no passing result for %s", name)
		} else {
			t.Logf("verified %s", name)
		}
	}
}
