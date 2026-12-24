package cli

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/dbsnapshot"

	"github.com/spf13/cobra"
)

func migrationDir(root string) string {
	if isSchemaOnlyDir(root) {
		return filepath.Join(root, "schema", "sql", "migrations")
	}
	return filepath.Join(root, "internal", "data", "sql", "migrations")
}

func atlas(work string, args ...string) ([]byte, error) {
	bin := findAtlasBin()
	if bin == "" {
		return nil, fmt.Errorf("atlas is required for versioned migrations (run sf tools install)")
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = work
	cmd.Env = os.Environ()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("atlas %s %s: %w\n%s%s", args[0], args[1], err, out, stderr.String())
	}
	return out, nil
}

func migrationURL(dir string) string { return "file://" + filepath.ToSlash(dir) }

func checkHistory(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no SQL migrations in %s: use sf migrate new <name>", dir)
	}
	if !fileExists(filepath.Join(dir, "atlas.sum")) {
		return fmt.Errorf("missing atlas.sum in %s: review migrations and run sf migrate hash", dir)
	}
	_, err = atlas("", "migrate", "validate", "--dir", migrationURL(dir))
	return err
}

// Replay the actual Atlas history in isolation so transaction directives and
// data migrations follow the same execution path as a fresh installation.
func replaySQLite(dir, name string) (*dbsnapshot.Schema, []byte, error) {
	if err := checkHistory(dir); err != nil {
		return nil, nil, err
	}
	tmp, err := os.MkdirTemp("", "sf-replay-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(tmp)
	if _, err = atlas(tmp, "migrate", "apply", "--dir", migrationURL(dir), "--url", "sqlite://replay.db?_fk=1"); err != nil {
		return nil, nil, err
	}
	conn, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(tmp, "replay.db"))+"?mode=ro")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = conn.Close() }()
	sc, err := dbsnapshot.IntrospectConn(name, conn)
	if err != nil {
		return nil, nil, err
	}
	ddl, err := dbsnapshot.SQLiteDDL(conn)
	return sc, ddl, err
}

// inspectHistory returns both views of one isolated replay. Never point the
// replay at the deployment URL, even when ATLAS_DATABASE_URL is set.
func inspectHistory(dir string, cfg *ProjectConfig) (ddl, metadata []byte, err error) {
	if cfg.DB == "sqlite" {
		sc, raw, err := replaySQLite(dir, cfg.Name)
		if err != nil {
			return nil, nil, err
		}
		data, err := json.MarshalIndent(sc, "", "  ")
		return raw, data, err
	}
	if err := checkHistory(dir); err != nil {
		return nil, nil, err
	}
	dev := map[string]string{"postgres": "docker://postgres/17/dev", "mysql": "docker://mysql/8/dev"}[cfg.DB]
	if dev == "" {
		return nil, nil, fmt.Errorf("unsupported dialect %q", cfg.DB)
	}
	out, err := atlas("", "schema", "inspect", "--url", migrationURL(dir), "--dev-url", dev, "--format", "{{ json . }}\n{{ sql . }}")
	if err != nil {
		return nil, nil, err
	}
	data, raw, ok := bytes.Cut(out, []byte("\n"))
	if !ok || !json.Valid(data) {
		return nil, nil, fmt.Errorf("invalid Atlas inspection response")
	}
	return raw, data, nil
}

func writeSnapshot(dir string, cfg *ProjectConfig) error {
	ddl, data, err := inspectHistory(dir, cfg)
	if err != nil {
		return err
	}
	dest := filepath.Join(filepath.Dir(dir), "snapshot")
	if err := os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dest, "schema.json"), data, 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "schema.sql"), ddl, 0644)
}

func applyHistory(work, dir, target, baseline string) error {
	if err := checkHistory(dir); err != nil {
		return err
	}
	args := []string{"migrate", "apply", "--dir", migrationURL(dir), "--url", target}
	if baseline != "" {
		args = append(args, "--baseline", baseline)
	}
	out, err := atlas(work, args...)
	fmt.Print(string(out))
	return err
}

func newMigrateCmd() *cobra.Command {
	var root, target, baseline string
	parent := &cobra.Command{Use: "migrate", Short: "Manage handwritten Atlas migrations"}
	parent.PersistentFlags().StringVarP(&root, "dir", "d", ".", "project or schema source directory")
	for _, spec := range []struct{ use, help string }{
		{"new <name>", "Create an empty versioned SQL migration"},
		{"hash", "Update atlas.sum after reviewing SQL edits"},
		{"validate", "Verify checksums and replay all migrations in isolation"},
		{"inspect", "Print the schema after isolated replay"},
		{"status", "Show applied and pending versions"},
		{"apply", "Apply pending migrations to the specified database"},
	} {
		sub := &cobra.Command{Use: spec.use, Short: spec.help, Args: cobra.NoArgs}
		if sub.Name() == "new" {
			sub.Args = cobra.ExactArgs(1)
		}
		if sub.Name() == "apply" || sub.Name() == "status" {
			sub.Flags().StringVar(&target, "url", "", "Atlas database URL (or ATLAS_DATABASE_URL)")
		}
		if sub.Name() == "apply" {
			sub.Flags().StringVar(&baseline, "baseline", "", "Existing database version to adopt on first apply")
		}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			abs, err := filepath.Abs(root)
			if err != nil {
				return err
			}
			cfg, err := LoadConfig(abs)
			if err != nil {
				return err
			}
			dir := migrationDir(abs)
			op := cmd.Name()
			params := []string{"migrate", op, "--dir", migrationURL(dir)}
			switch op {
			case "new":
				if !validNameRe.MatchString(args[0]) {
					return fmt.Errorf("use a lowercase migration name with underscores")
				}
				if err := os.MkdirAll(dir, 0755); err != nil {
					return err
				}
				if fileExists(filepath.Join(dir, "atlas.sum")) {
					if err := checkHistory(dir); err != nil {
						return err
					}
				}
				params = append(params, args[0])
			case "inspect", "validate":
				ddl, _, err := inspectHistory(dir, cfg)
				if err != nil {
					return err
				}
				if op == "inspect" {
					fmt.Print(string(ddl))
				} else {
					fmt.Println("Migration replay OK")
				}
				return nil
			case "status", "apply":
				if target == "" {
					target = os.Getenv("ATLAS_DATABASE_URL")
				}
				if strings.TrimSpace(target) == "" {
					return fmt.Errorf("supply --url or ATLAS_DATABASE_URL")
				}
				if op == "apply" {
					return applyHistory("", dir, target, baseline)
				}
				if err := checkHistory(dir); err != nil {
					return err
				}
				params = append(params, "--url", target)
			}
			out, err := atlas("", params...)
			fmt.Print(string(out))
			return err
		}
		parent.AddCommand(sub)
	}
	return parent
}
