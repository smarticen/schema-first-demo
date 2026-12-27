package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteStarterTypeDrift(t *testing.T) {
	if testing.Short() {
		t.Skip("requires the Go generation toolchain")
	}
	sf := buildTestSF(t)
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	mustRunSF(t, root, sf, "new", dir, "--target", "go", "--module", "example.com/app", "--resource", "entry", "--fields", "title:string,balance:int64,enabled:bool")
	mustRunSF(t, dir, sf, "generate")
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const migrations = "internal/data/sql/migrations/"
	const first = migrations + "001_create_entries.sql"
	const contract = "proto/api/entry/v1/entry.proto"
	const generated = "api/entry/v1/entry.pb.go"
	original, hashes, stub := read(first), read(migrations+"atlas.sum"), read(generated)
	if !strings.Contains(original, `["balance:int64","enabled:bool","title:string"]`) {
		t.Fatalf("wrong storage types: %s", original)
	}
	fixture, err := os.ReadFile("testdata/resource/storage_test.go")
	if err != nil {
		t.Fatal(err)
	}
	writeEchoFile(t, dir, "internal/data/storage_test.go", string(fixture))
	if log, err := runBin(dir, "go", "test", "./cmd/server", "./internal/data", "-run", "TestDeployedTypes"); err != nil {
		t.Fatalf("Wire provider: %v\n%s", err, log)
	}
	writeEchoFile(t, dir, contract, strings.Replace(read(contract), "int64 balance", "uint64 balance", 1))
	for _, cmd := range []string{"generate", "lint"} {
		log, err := runBin(dir, sf, cmd)
		if err == nil || !strings.Contains(log, "balance:int64") || !strings.Contains(log, "balance:uint64") {
			t.Fatalf("%s failed to report type drift: %v\n%s", cmd, err, log)
		}
	}
	if read(first) != original || read(migrations+"atlas.sum") != hashes || read(generated) != stub {
		t.Fatal("type mismatch changed migrations or generated API")
	}
	// Simulate an explicitly reviewed conversion on the empty replay database.
	writeEchoFile(t, dir, migrations+"002_unsigned.sql", `UPDATE __sf_resource_types
SET field_types = '["balance:uint64","enabled:bool","title:string"]' WHERE table_name = 'entries';`)
	mustRunSF(t, dir, sf, "migrate", "hash")
	mustRunSF(t, dir, sf, "lint")
}
