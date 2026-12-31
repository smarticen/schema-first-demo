package sfapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func projectFixture(t *testing.T) (Config, func(map[string]string) error) {
	t.Helper()
	t.Chdir(t.TempDir())
	cfg := Config{Project: "app", Target: "fullstack"}
	if err := cfg.defaults(); err != nil {
		t.Fatal(err)
	}
	return cfg, func(files map[string]string) error {
		stage := t.TempDir()
		for name, text := range files {
			if err := writeFile(stage, name, []byte(text)); err != nil {
				t.Fatal(err)
			}
		}
		return withProject(cfg, func(p *project) error { return p.publish(stage, cfg) })
	}
}

func wantFile(t *testing.T, name, content string) {
	t.Helper()
	body, err := os.ReadFile("app/" + name)
	if err != nil || string(body) != content {
		t.Fatalf("%s: got %q, %v", name, body, err)
	}
}

func TestProjectReconcilesOnlyGeneratedFiles(t *testing.T) {
	_, generate := projectFixture(t)
	const generated = "api/task/v1/task.pb.go"
	const entry = "web/src/main.tsx"
	first := map[string]string{generated: "v1", entry: "entry", "web/src/gen/old/old.ts": "removed", "internal/service/old.go": "old", "go.mod": "module demo", "internal/server/webdist/.gitkeep": ""}
	if err := generate(first); err != nil {
		t.Fatal(err)
	}
	mark := time.Unix(123456, 0)
	if err := os.Chtimes("app/"+generated, mark, mark); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"internal/service/custom.go": "handwritten", "web/src/user.ts": "handwritten",
		"web/src/main.tsx": "custom UI", "go.mod": "module demo\n// local", "data/demo.db": "user data",
	} {
		if err := os.MkdirAll(filepath.Dir("app/"+name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("app/"+name, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := generate(first); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat("app/" + generated); err != nil || !info.ModTime().Equal(mark) {
		t.Fatal("no-op rewrote unchanged file")
	}
	second := map[string]string{generated: "v2", entry: "entry", "web/src/gen/next.ts": "new", "go.mod": "module demo"}
	if err := generate(second); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		generated: "v2", entry: "custom UI", "web/src/gen/next.ts": "new", "internal/service/custom.go": "handwritten",
		"web/src/user.ts": "handwritten", "go.mod": "module demo\n// local", "data/demo.db": "user data",
	} {
		wantFile(t, name, data)
	}
	for _, name := range []string{"internal/service/old.go", "web/src/gen/old", "internal/server/webdist/.gitkeep", transaction} {
		if _, err := os.Stat("app/" + name); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("stale %s: %v", name, err)
		}
	}
	raw, err := os.ReadFile("app/" + projectState)
	var state projectStateFile
	if err != nil || json.Unmarshal(raw, &state) != nil || len(state.Files) != len(second) || state.Files[entry] != digest([]byte("entry")) {
		t.Fatal("ownership drifted")
	}
}

func checkUntrackedConflict(t *testing.T, name string, existing, fresh []byte) {
	t.Helper()
	cfg, publish := projectFixture(t)
	if err := writeFile(cfg.Project, name, existing); err != nil {
		t.Fatal(err)
	}
	err := publish(map[string]string{name: string(fresh), "api/a.pb.go": "new"})
	if err == nil || !strings.Contains(err.Error(), "untracked file at "+name) {
		t.Fatalf("expected conflict with untracked %s, got %v", name, err)
	}
	wantFile(t, name, string(existing))
	for _, file := range []string{projectState, "api/a.pb.go"} {
		if _, err := os.Stat(filepath.Join(cfg.Project, file)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected publication of %s: %v", file, err)
		}
	}
}

func TestProjectConflictsNeverPartiallyPublish(t *testing.T) {
	const name = "web/src/gen/old.ts"
	for _, tc := range []string{"collision", "both changed", "stale edited", "tampered history", "missing history", "pending publication", "malformed state", "path traversal", "symlink"} {
		t.Run(tc, func(t *testing.T) {
			_, generate := projectFixture(t)
			first := map[string]string{"api/a.pb.go": "before", name: "old", historyPrefix + firstMigration: "SQL"}
			if err := generate(first); err != nil {
				t.Fatal(err)
			}
			write := func(file, text string) {
				t.Helper()
				if err := os.WriteFile("app/"+file, []byte(text), 0644); err != nil {
					t.Fatal(err)
				}
			}
			next := map[string]string{"api/a.pb.go": "after", historyPrefix + firstMigration: "SQL", "api/b.pb.go": "b"}
			switch tc {
			case "collision":
				write("web/src/mine.ts", "owned")
				next["web/src/mine.ts"] = "other"
			case "both changed":
				write(name, "owned")
				next[name] = "other"
			case "stale edited":
				write(name, "owned")
			case "missing history":
				if err := os.RemoveAll("app/internal/data/sql"); err != nil {
					t.Fatal(err)
				}
			case "tampered history":
				write(historyPrefix+firstMigration, "rewritten")
			case "pending publication":
				if err := os.Mkdir("app/"+transaction, 0700); err != nil {
					t.Fatal(err)
				}
			case "malformed state":
				write(projectState, "{")
			case "path traversal":
				write(projectState, `{"version":1,"target":"fullstack","files":{"../manual":"`+digest([]byte("mine"))+`"}}`)
			case "symlink":
				if err := os.Symlink("src", "app/web/alias"); err != nil {
					t.Skip(err)
				}
				next["web/alias/new.ts"] = "alias"
			}
			before, err := os.ReadFile("app/" + projectState)
			if err != nil {
				t.Fatal(err)
			}
			if err := generate(next); err == nil {
				t.Fatal("conflict not detected")
			}
			wantFile(t, "api/a.pb.go", "before")
			wantFile(t, projectState, string(before))
			if _, err := os.Stat("app/api/b.pb.go"); !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("partial write")
			}
		})
	}
}

func TestProjectCommitRollsBackOnConcurrentChange(t *testing.T) {
	cfg, gen := projectFixture(t)
	if err := gen(map[string]string{"web/a": "old", "web/b": "modified"}); err != nil {
		t.Fatal(err)
	}
	err := withProject(cfg, func(p *project) error {
		return p.commit([]fileChange{
			{"web/a", []byte("old"), []byte("new")},
			{"web/c", nil, []byte("added")},
			{"web/b", []byte("old"), nil},
		})
	})
	if err == nil || !strings.Contains(err.Error(), "changed during generation") {
		t.Fatalf("unexpected %v", err)
	}
	wantFile(t, "web/a", "old")
	wantFile(t, "web/b", "modified")
	if _, err := os.Stat("app/web/c"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("partial write")
	}
}

func TestProjectLockReleasedAfterInterruption(t *testing.T) {
	if os.Getenv("SF_APP_LOCK_HELPER") == "1" {
		err := withProject(Config{Project: "app"}, func(*project) error {
			if err := os.WriteFile("locked", nil, 0600); err != nil {
				return err
			}
			time.Sleep(30 * time.Second)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	_, gen := projectFixture(t)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), bin, "-test.run=^TestProjectLockReleasedAfterInterruption$")
	cmd.Env = append(os.Environ(), "SF_APP_LOCK_HELPER=1")
	var log bytes.Buffer
	cmd.Stderr = &log
	cmd.Stdout = &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat("locked"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("lock helper failed: %s", log.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	files := map[string]string{"api/sample.pb.go": "body"}
	if err := gen(files); err == nil || !strings.Contains(err.Error(), "another generator") {
		t.Fatalf("concurrent generation: %v", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := gen(files); err != nil {
		t.Fatal(err)
	}
}

func TestProjectRequiresPriorOwnership(t *testing.T) {
	cfg, gen := projectFixture(t)
	files := map[string]string{sqlRoot + "/crud-model.json": "model", "api/demo.pb.go": "old"}
	if err := gen(files); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(cfg.Project, projectState)); err != nil {
		t.Fatal(err)
	}
	delete(files, "api/demo.pb.go")
	if err := gen(files); err == nil || !strings.Contains(err.Error(), projectState) {
		t.Fatalf("lost ownership: %v", err)
	}
	wantFile(t, "api/demo.pb.go", "old")
}
