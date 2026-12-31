package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func writerFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Wiki 数据.db")
	if err := os.WriteFile(path, []byte("running"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func bootWriter(path string, readErr error, register func()) error {
	return runAsWriter(func(admit writerAdmission) {
		admit(acquireSQLiteWriter(path, readErr))
		register()
	})
}

func checkContention(t *testing.T, path string) {
	t.Helper()
	err := bootWriter(path, nil, func() {
		t.Fatal("a live database reached recovery")
	})
	if !errors.Is(err, errWriterActive) {
		t.Fatalf("expected a busy writer, got %v", err)
	}
}

func TestWriterLifetime(t *testing.T) {
	path, other := writerFixture(t), writerFixture(t)
	alias := path + ".alias"
	if runtime.GOOS != "windows" {
		if err := os.Symlink(path, alias); err != nil {
			t.Fatal(err)
		}
	}
	err := runAsWriter(func(admit writerAdmission) {
		admit(acquireSQLiteWriter(path, nil))
		// Like the defers inside bootstrap.Run, these execute before it returns.
		defer checkContention(t, path)
		checkContention(t, path)
		if runtime.GOOS != "windows" {
			checkContention(t, alias)
		}
		if err := bootWriter(other, nil, func() {}); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := bootWriter(path, nil, func() {}); err != nil {
		t.Fatalf("could not take over on clean shutdown: %v", err)
	}
}

func TestWriterHardLink(t *testing.T) {
	path := writerFixture(t)
	alias := path + ".link"
	err := bootWriter(path, nil, func() {
		if err := os.Link(path, alias); err != nil {
			t.Fatal(err)
		}
		if err := bootWriter(alias, nil, func() {
			t.Fatal("hard link bypassed admission")
		}); err == nil {
			t.Fatal("second writer was admitted")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWriterRefusesUnknownDatabase(t *testing.T) {
	path := writerFixture(t)
	never := func() { t.Fatal("recovery must not run") }
	if err := bootWriter("", os.ErrPermission, never); !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	missing := path + ".missing"
	if err := bootWriter(missing, nil, never); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("admission created the missing database")
	}
	if err := bootWriter(filepath.Dir(path), nil, never); err == nil {
		t.Fatal("accepted a directory")
	}
	if err := bootWriter("", nil, func() {
		if err := bootWriter("", nil, func() {}); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWriterRejectsReplacedPath(t *testing.T) {
	path := writerFixture(t)
	_, original, err := writerDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := acquireWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := lock.Close(); err != nil {
			t.Fatal(err)
		}
	}()
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyWriter(path, original, lock); err == nil {
		t.Fatal("accepted a different database after taking the lock")
	}
}

func TestWriterReleasesOnPanic(t *testing.T) {
	path := writerFixture(t)
	defer func() {
		if fault := recover(); fault != "unrelated" {
			t.Fatalf("unexpected recovery: %v", fault)
		}
		if err := bootWriter(path, nil, func() {}); err != nil {
			t.Fatal(err)
		}
	}()
	if err := bootWriter(path, nil, func() { panic("unrelated") }); err != nil {
		t.Fatal(err)
	}
}

// The subprocess either loses admission before registration or disappears
// without running defers. This exercises real kernel ownership across PIDs.
func TestWriterProcess(t *testing.T) {
	const key = "WIKI_TEST_WRITER_MAIN"
	const crashed = 23
	if path := os.Getenv(key); path != "" {
		err := bootWriter(path, nil, func() { os.Exit(crashed) })
		if !errors.Is(err, errWriterActive) {
			t.Fatal(err)
		}
		return
	}
	path := writerFixture(t)
	probe := func(want int) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestWriterProcess$")
		cmd.Env = append(os.Environ(), key+"="+path)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
			t.Fatalf("wanted exit %d, got %v: %s", want, err, out)
		}
	}
	if err := bootWriter(path, nil, func() { probe(0) }); err != nil {
		t.Fatal(err)
	}
	probe(crashed)
	if err := bootWriter(path, nil, func() {}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "running" {
		t.Fatalf("admission changed the database: %q, %v", data, err)
	}
}
