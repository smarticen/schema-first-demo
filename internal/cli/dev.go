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

// DevTo keeps schema sources clean and runs the compiled binary directly so
// shutdown reaches Kratos and its registered background servers.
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
	if isSchemaOnlyDir(root) && outDir == "" {
		outDir = filepath.Join("out", cfg.Name)
	}
	if err := generateTarget(root, outDir, target, db); err != nil {
		return err
	}
	if outDir != "" {
		root, err = filepath.Abs(outDir)
		if err != nil {
			return err
		}
	}
	cfg, err = LoadConfig(root)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	env := buildToolEnv()
	if _, ok := os.LookupEnv("SF_DEV_LOCAL"); !ok {
		env = append(env, "SF_DEV_LOCAL=1")
	}
	var cmd *exec.Cmd
	if cfg.Target == targetTypeScript {
		if serverDB(cfg.DB) && dirExists(migrationDir(root)) {
			if err := applyServerHistory(root, cfg.DB, os.Getenv("SF_DATABASE_URL"), true); err != nil {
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
		if err := migrateDev(root); err != nil {
			return fmt.Errorf("development migration: %w", err)
		}
		buildDir, err := os.MkdirTemp("", "sf-dev-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(buildDir)
		bin := filepath.Join(buildDir, exeName("server"))
		if err := runCmd(root, env, "go", "build", "-o", bin, "./cmd/server"); err != nil {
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

func applyServerHistory(root, driver, source string, node bool) error {
	if driver == "pgx" {
		driver = "postgres"
	}
	target := os.Getenv("ATLAS_DATABASE_URL")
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
	return applyHistory(root, migrationDir(root), target, "")
}

// migrateDev uses the same project working directory and KRATOS_ placeholder
// convention as the generated server. Never infer a baseline for an old DB.
func migrateDev(root string) error {
	dir := migrationDir(root)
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
	source := db.Source
	if strings.HasPrefix(source, "${") && strings.HasSuffix(source, "}") {
		key, fallback, _ := strings.Cut(source[2:len(source)-1], ":")
		source = fallback
		if v, ok := os.LookupEnv("KRATOS_" + key); ok {
			source = v
		}
	}
	if db.Driver != "sqlite" {
		return applyServerHistory(root, db.Driver, source, false)
	}
	source = strings.TrimPrefix(source, "file:")
	path, params, _ := strings.Cut(source, "?")
	if path == "" || path == ":memory:" || strings.Contains(params, "mode=memory") || strings.Contains(source, "${") {
		return fmt.Errorf("sf dev requires a file-backed SQLite source")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	target := "sqlite://" + filepath.ToSlash(path) + "?_fk=1"
	if params != "" {
		target += "&" + params
	}
	return applyHistory(root, dir, target, "")
}
