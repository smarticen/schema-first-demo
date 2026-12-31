package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/data"
)

func TestDatabaseWriter(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		store, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{Driver: "sqlite", Source: ":memory:"}})
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		if err := runAsWriter(func(admit writerAdmission) { admit(acquireDatabaseWriter(store)) }); err != nil {
			t.Fatal(err)
		}
	})
	if source := os.Getenv("WIKI_TEST_DATABASE_URL"); source != "" {
		t.Run("postgres", func(t *testing.T) { verifyPostgresWriter(t, source) })
	}
}

// Run against a dedicated PostgreSQL test database. The child process uses a
// different pool and must see the lock even when the owner's pool stays open.
func verifyPostgresWriter(t *testing.T, source string) {
	const child = "WIKI_TEST_WRITER_POSTGRES_CHILD"
	store, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{Driver: "postgres", Source: source}})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if mode := os.Getenv(child); mode != "" {
		err := runAsWriter(func(admit writerAdmission) { admit(acquireDatabaseWriter(store)) })
		if mode == "busy" && errors.Is(err, errWriterActive) {
			return
		}
		if mode == "available" && err == nil {
			return
		}
		t.Fatalf("expected writer %s, got %v", mode, err)
	}
	probe := func(mode string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestDatabaseWriter$/^postgres$")
		cmd.Env = append(os.Environ(), child+"="+mode)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("writer probe: %v: %s", err, out)
		}
	}
	err = runAsWriter(func(admit writerAdmission) {
		admit(acquireDatabaseWriter(store))
		probe("busy")
	})
	if err != nil {
		t.Fatal(err)
	}
	probe("available")
}
