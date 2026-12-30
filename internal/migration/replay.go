package migration

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/dbsnapshot"
)

// Atlas is the executable name or its resolved path. A CLI may locate its
// own installation, while protoc plugins use the executable on PATH.
type Atlas string

// Run keeps both streams private. In particular stdout belongs exclusively
// to the CodeGeneratorResponse when called from a protoc plugin.
func (a Atlas) Run(work string, extraEnv []string, args ...string) ([]byte, error) {
	if a == "" {
		return nil, fmt.Errorf("atlas is required for versioned migrations")
	}
	cmd := exec.Command(string(a), args...)
	cmd.Dir = work
	cmd.Env = append(os.Environ(), extraEnv...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		action := strings.Join(args[:min(len(args), 2)], " ")
		return nil, fmt.Errorf("atlas %s: %w\n%s%s", action, err, out, stderr.String())
	}
	return out, nil
}

func historyURL(dir string) string { return "file://" + filepath.ToSlash(dir) }

// CheckHistory requires a nonempty, versioned history with a valid checksum.
func (a Atlas) CheckHistory(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !slices.ContainsFunc(files, func(f os.DirEntry) bool {
		return !f.IsDir() && strings.HasSuffix(f.Name(), ".sql")
	}) {
		return fmt.Errorf("no SQL migrations in %s", dir)
	}
	if info, err := os.Stat(filepath.Join(dir, "atlas.sum")); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("missing atlas.sum in %s: review migrations and run atlas migrate hash", dir)
	}
	_, err = a.Run("", nil, "migrate", "validate", "--dir", historyURL(dir))
	return err
}

// InspectSQLite replays the actual Atlas history in isolation so transaction
// directives and data migrations follow the same path as a fresh installation.
// Optional resource checks and both snapshot views use that same database.
func (a Atlas) InspectSQLite(dir, name string, resources ...*codegen.ResourceSpec) (*dbsnapshot.Schema, []byte, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, err
	}
	if err := a.CheckHistory(dir); err != nil {
		return nil, nil, err
	}
	tmp, err := os.MkdirTemp("", "sf-replay-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(tmp)
	// Atlas uses one temporary lock filename for unrelated SQLite URLs.
	// Isolate only this private replay. Real deployments share Atlas's lock.
	env := []string{"TMPDIR=" + tmp, "TMP=" + tmp, "TEMP=" + tmp}
	if _, err = a.Run(tmp, env, "migrate", "apply", "--dir", historyURL(dir), "--url", "sqlite://replay.db?_fk=1"); err != nil {
		return nil, nil, err
	}
	conn, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(tmp, "replay.db"))+"?mode=ro")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = conn.Close() }()
	for _, resource := range resources {
		if resource == nil {
			continue
		}
		if err := CheckSQLiteStorage(conn, resource); err != nil {
			return nil, nil, err
		}
	}
	sc, err := dbsnapshot.IntrospectConn(name, conn)
	if err != nil {
		return nil, nil, err
	}
	ddl, err := dbsnapshot.SQLiteDDL(conn)
	return sc, ddl, err
}

// ReplaySQLite produces the sqlc DDL and tbls JSON from one verified replay.
func (a Atlas) ReplaySQLite(dir, name string, resources ...*codegen.ResourceSpec) (ddl, metadata []byte, err error) {
	sc, ddl, err := a.InspectSQLite(dir, name, resources...)
	if err != nil {
		return nil, nil, err
	}
	metadata, err = json.MarshalIndent(sc, "", "  ")
	return ddl, metadata, err
}

// ReplaySQLite uses Atlas from PATH and never consults deployment URLs.
func ReplaySQLite(dir, name string) (ddl, metadata []byte, err error) {
	return Atlas("atlas").ReplaySQLite(dir, name)
}

// InspectServer validates a versioned history before replaying it against an isolated Atlas development database.
func (a Atlas) InspectServer(dir, db string) ([]byte, []byte, error) {
	if err := a.CheckHistory(dir); err != nil {
		return nil, nil, err
	}
	dev := DevURL(db)
	if dev == "" {
		return nil, nil, fmt.Errorf("unsupported dialect %q", db)
	}
	out, err := a.Run("", nil, "schema", "inspect", "--url", historyURL(dir), "--dev-url", dev, "--format", "{{ json . }}\n{{ sql . }}")
	if err != nil {
		return nil, nil, err
	}
	data, raw, ok := bytes.Cut(out, []byte("\n"))
	if !ok || !json.Valid(data) {
		return nil, nil, fmt.Errorf("invalid Atlas inspection response")
	}
	return raw, data, nil
}
