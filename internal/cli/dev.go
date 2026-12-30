package cli

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"go.yaml.in/yaml/v3"
)

// Dev generates and runs the selected project target.
func Dev(projectDir string) error { return DevTo(projectDir, "") }

// DevTo runs the compiled binary directly so shutdown reaches Kratos and its
// registered background servers.
func DevTo(projectDir, outDir string) error {
	return devTarget(projectDir, outDir, "", "")
}

func devTarget(projectDir, outDir, target, db string) error {
	root, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := loadBuildConfig(root, target, db)
	if err != nil {
		return err
	}
	source := root
	var database string
	if isSchemaOnlyDir(root) {
		if outDir == "" {
			outDir = filepath.Join("out", cfg.Name)
		}
		database, err = schemaDevSQLite(root, outDir, cfg)
		if err != nil {
			return err
		}
	}
	if cfg.separateWeb() && isSchemaOnlyDir(root) {
		if err := buildModule(root, outDir, cfg, true); err != nil {
			return err
		}
	} else if err := generateTarget(root, outDir, target, db); err != nil {
		return err
	}
	if outDir != "" {
		root, err = filepath.Abs(outDir)
		if err != nil {
			return err
		}
	}
	history := root
	if source != root && cfg.separateModule() {
		history = source
	} else {
		cfg, err = LoadConfig(root)
		if err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	env := buildToolEnv()
	if _, ok := os.LookupEnv("SF_DEV_LOCAL"); !ok {
		env = append(env, "SF_DEV_LOCAL=1")
	}
	var cmd *exec.Cmd
	if cfg.plan().NodeServer() {
		if serverDB(cfg.DB) && dirExists(cfg.migrationDir(root)) {
			if err := applyServerHistory(root, cfg.migrationDir(root), cfg.DB, os.Getenv("SF_DATABASE_URL"), true); err != nil {
				return err
			}
		}
		root = filepath.Join(root, cfg.Web.Dir)
		entry := filepath.Join(root, ".build", "server", "main.js")
		if !fileExists(entry) {
			return fmt.Errorf("no Node entry point %s: add server/main.ts and compile it with the web build", entry)
		}
		cmd = exec.CommandContext(ctx, "node", entry)
	} else {
		if database != "" && cfg.DB == "sqlite" {
			env = append(env, "KRATOS_DATABASE_SOURCE="+database)
		}
		if err := migrateDev(root, cfg.migrationDir(history), env...); err != nil {
			return fmt.Errorf("development migration: %w", err)
		}
		buildDir, err := os.MkdirTemp("", "sf-dev-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(buildDir)
		bin := filepath.Join(buildDir, exeName("server"))
		app, buildEnv, err := applicationBuild(source, root, buildDir, cfg, env)
		if err != nil {
			return err
		}
		if err := runCmd(app, buildEnv, "go", "build", "-o", bin, "./cmd/server"); err != nil {
			return err
		}
		for k, v := range map[string]string{"KRATOS_HTTP_ADDR": "127.0.0.1:8000", "KRATOS_GRPC_ADDR": "127.0.0.1:9000"} {
			if _, ok := os.LookupEnv(k); !ok {
				env = append(env, k+"="+v)
			}
		}
		cmd = exec.CommandContext(ctx, bin, "-conf", "./configs")
	}
	cmd.Dir = root
	cmd.Env = env
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 15 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		return nil
	}
	return err
}

// A schema with its own business sources can rebuild the entire output tree.
// Keep its default development database beside those sources, even with --out.
func schemaDevSQLite(source, out string, cfg *ProjectConfig) (string, error) {
	if cfg.plan().NodeServer() || cfg.DB != "sqlite" || cfg.Codegen.BusinessDir == "" {
		return "", nil
	}
	if driver := os.Getenv("KRATOS_DATABASE_DRIVER"); driver == "postgres" || driver == "pgx" {
		if strings.TrimSpace(os.Getenv("KRATOS_DATABASE_SOURCE")) == "" {
			return "", fmt.Errorf("set KRATOS_DATABASE_SOURCE for PostgreSQL development")
		}
	}
	if _, explicit := os.LookupEnv("KRATOS_DATABASE_SOURCE"); explicit {
		return "", nil
	}
	if !filepath.IsLocal(cfg.Name) || filepath.Base(cfg.Name) != cfg.Name || cfg.Name == "." {
		return "", fmt.Errorf("expected a project name without path components, got %q", cfg.Name)
	}
	filename := cfg.Name + ".db"
	path := filepath.Join(source, "data", filename)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	// Before creating a new database, check the original output location as
	// well as the selected output. Leave any existing database untouched.
	for _, dir := range []string{filepath.Join(source, "out", cfg.Name), out} {
		old := filepath.Join(dir, "data", filename)
		if _, err := os.Stat(old); err == nil {
			return "", fmt.Errorf("found an existing SQLite database at %s: back it up and restore it to %s or set KRATOS_DATABASE_SOURCE to an absolute database path", old, path)
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return path, nil
}

// The migration connection may use a different user. Refuse a different
// host, port, database or search path before executing any DDL.
func sameDevDatabase(driver, target, source string, node bool) bool {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != driver || u.Hostname() == "" || len(u.Path) < 2 {
		return false
	}
	port := u.Port()
	if port == "" {
		if driver == "postgres" {
			port = "5432"
		} else {
			port = "3306"
		}
	}
	address := net.JoinHostPort(u.Hostname(), port)
	database := strings.TrimPrefix(u.Path, "/")
	if node {
		app, err := url.Parse(source)
		if err != nil || app.Scheme != driver || app.Path != u.Path || app.Hostname() != u.Hostname() {
			return false
		}
		if app.Port() != u.Port() {
			return false
		}
		return u.Query().Get("search_path") == app.Query().Get("search_path")
	}
	if driver == "mysql" {
		cfg, err := mysql.ParseDSN(source)
		return err == nil && cfg.Net == "tcp" && cfg.Addr == address && cfg.DBName == database
	}
	cfg, err := pgconn.ParseConfig(source)
	return err == nil && cfg.Database == database && cfg.Host == u.Hostname() && strconv.Itoa(int(cfg.Port)) == port && cfg.RuntimeParams["search_path"] == u.Query().Get("search_path")
}

func applyServerHistory(root, dir, driver, source string, node bool) error {
	if driver == "pgx" {
		driver = "postgres"
	}
	target := os.Getenv("ATLAS_DATABASE_URL")
	if !node && target == "" && driver == "postgres" && strings.HasPrefix(source, "postgres://") {
		target = source
	}
	if node {
		if target == "" {
			target = source
		}
		if source == "" {
			source = target
		}
	}
	if !serverDB(driver) || target == "" {
		return fmt.Errorf("set ATLAS_DATABASE_URL for the %s development database", driver)
	}
	if !sameDevDatabase(driver, target, source, node) {
		return fmt.Errorf("ATLAS_DATABASE_URL and the %s application connection must point to the same development database and schema", driver)
	}
	return applyHistory(root, dir, target, "")
}

func devSetting(value string, env []string) (string, bool) {
	if !strings.HasPrefix(value, "${") || !strings.HasSuffix(value, "}") {
		return value, true
	}
	key, fallback, _ := strings.Cut(value[2:len(value)-1], ":")
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], "KRATOS_"+key+"="); ok {
			return v, true
		}
	}
	return fallback, false
}

// Resolve placeholders against the server's environment, including any
// per-run default. Never infer a baseline for an old DB.
func migrateDev(root, dir string, env ...string) error {
	if !dirExists(dir) {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(root, "configs", "config.yaml"))
	if err != nil {
		return err
	}
	var cfg struct {
		Data struct {
			Database struct{ Driver, Source string }
		}
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	db := cfg.Data.Database
	if env == nil {
		env = os.Environ()
	}
	driver, _ := devSetting(db.Driver, env)
	source, explicit := devSetting(db.Source, env)
	if driver != "sqlite" {
		if db.Driver == "${DATABASE_DRIVER:sqlite}" {
			if driver != "postgres" && driver != "pgx" {
				return fmt.Errorf("unsupported database driver %q", driver)
			}
			if !explicit || strings.TrimSpace(source) == "" {
				return fmt.Errorf("set KRATOS_DATABASE_SOURCE for PostgreSQL development")
			}
			base := filepath.Dir(dir)
			if filepath.Base(base) == "sqlite" {
				base = filepath.Dir(base)
			}
			dir = filepath.Join(base, "postgres", "migrations")
		}
		return applyServerHistory(root, dir, driver, source, false)
	}
	path, params, _ := strings.Cut(source, "?")
	if raw, uri := strings.CutPrefix(path, "file:"); uri {
		path, err = url.PathUnescape(raw)
		if err != nil {
			return fmt.Errorf("invalid SQLite file URI: %w", err)
		}
	}
	if path == "" || path == ":memory:" || strings.Contains(params, "mode=memory") || strings.Contains(source, "${") {
		return fmt.Errorf("sf dev requires a file-backed SQLite source")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	// Atlas escapes its URL before passing the DSN to SQLite. Use SQLite's
	// file: URI form so escaped spaces and non-ASCII paths resolve correctly.
	file := filepath.ToSlash(path)
	if !strings.HasPrefix(file, "/") {
		file = "/" + file // Windows drive letter.
	}
	target := "sqlite://file:" + (&url.URL{Path: file}).EscapedPath() + "?_fk=1"
	if params != "" {
		target += "&" + params
	}
	return applyHistory(root, dir, target, "")
}
