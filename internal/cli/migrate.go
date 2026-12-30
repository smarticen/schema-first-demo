package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/dbsnapshot"
	"schema-first-demo/internal/migration"

	"github.com/spf13/cobra"
)

func (cfg *ProjectConfig) migrationDir(root string) string {
	if cfg.sourceSQL != "" && isSchemaOnlyDir(root) {
		return filepath.Join(root, cfg.sourceSQL, "migrations")
	}
	return migrationDir(root)
}

// Fresh scaffolds use the original layout until a source dialect directory exists.
func migrationDir(root string) string {
	if isSchemaOnlyDir(root) {
		return filepath.Join(root, "schema", "sql", "migrations")
	}
	return filepath.Join(root, "internal", "data", "sql", "migrations")
}

func atlas(work string, args ...string) ([]byte, error) {
	return migration.Atlas(findAtlasBin()).Run(work, nil, args...)
}

func atlasDevURL(db string) string { return migration.DevURL(db) }

func migrationURL(dir string) string { return "file://" + filepath.ToSlash(dir) }

func checkHistory(dir string) error {
	return migration.Atlas(findAtlasBin()).CheckHistory(dir)
}

func replaySQLite(dir, name string, starters ...*resourceSpec) (*dbsnapshot.Schema, []byte, error) {
	return migration.Atlas(findAtlasBin()).InspectSQLite(dir, name, starters...)
}

// inspectHistory returns both views of one isolated replay. Never point the
// replay at the deployment URL, even when ATLAS_DATABASE_URL is set.
func inspectHistory(dir string, cfg *ProjectConfig, starters ...*resourceSpec) (ddl, metadata []byte, err error) {
	if cfg.DB == "sqlite" {
		return migration.Atlas(findAtlasBin()).ReplaySQLite(dir, cfg.Name, starters...)
	}
	return migration.Atlas(findAtlasBin()).InspectServer(dir, cfg.DB)
}

func writeSnapshot(dir string, ddl, data []byte) error {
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
	dir, cleanup, err := migration.MaterializedHistory(dir)
	if err != nil {
		return err
	}
	defer cleanup()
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
	var root, target, baseline, dialect string
	parent := &cobra.Command{Use: "migrate", Short: "Plan, validate and apply versioned Atlas migrations"}
	var source string
	var preview bool
	diff := &cobra.Command{Use: "diff", Short: "Generate a PostgreSQL or MySQL migration from the CRUD model", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return diffCRUDModel(root, source, preview) },
	}
	diff.Flags().BoolVar(&preview, "dry-run", false, "print the proposed SQL without publishing files")
	diff.Flags().StringVar(&source, "source", "", "use a separate Protobuf source directory with the application's target and database")
	parent.AddCommand(diff)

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
		sub.Flags().StringVar(&dialect, "db", "", "select a source database dialect")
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
			if dialect != "" {
				if !isSchemaOnlyDir(abs) || (!serverDB(dialect) && dialect != "sqlite") {
					return fmt.Errorf("--db requires a schema source and sqlite, postgres or mysql")
				}
				cfg.DB = dialect
				cfg.sourceSQL, err = migration.SourceSQLDir(os.DirFS(abs), dialect)
				if err != nil {
					return err
				}
			}
			original := cfg.migrationDir(abs)
			dir, cleanup, err := migration.MaterializedHistory(original)
			if err != nil {
				return err
			}
			defer cleanup()
			op := cmd.Name()
			params := []string{"migrate", op, "--dir", migrationURL(dir)}
			switch op {
			case "new":
				if !codegen.ValidIdentifier(args[0]) {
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
				if serverDB(cfg.DB) && !strings.HasPrefix(target, cfg.DB+"://") {
					return fmt.Errorf("expected a %s database URL for this migration history", cfg.DB)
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
			if err == nil && original != dir && (op == "hash" || op == "new") {
				entries, readErr := os.ReadDir(dir)
				if readErr != nil {
					return readErr
				}
				for _, e := range entries {
					if e.Name() != "atlas.sum" && (op != "new" || fileExists(filepath.Join(original, e.Name())) || dirExists(filepath.Join(original, strings.TrimSuffix(e.Name(), ".sql"))) || dirExists(filepath.Join(abs, "schema/sql/migrations", strings.TrimSuffix(e.Name(), ".sql")))) {
						continue
					}
					body, readErr := os.ReadFile(filepath.Join(dir, e.Name()))
					if readErr != nil {
						return readErr
					}
					if err := os.WriteFile(filepath.Join(original, e.Name()), body, 0644); err != nil {
						return err
					}
				}
			}
			fmt.Print(string(out))
			return err
		}
		parent.AddCommand(sub)
	}
	return parent
}
