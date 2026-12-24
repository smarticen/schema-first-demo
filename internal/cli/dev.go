package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"
)

// Dev runs the Kratos HTTP/gRPC server from projectDir.
func Dev(projectDir string) error {
	return DevTo(projectDir, "")
}

// DevTo runs the Kratos HTTP/gRPC server. For schema-only directories,
// it materializes into outDir (defaulting to ./out/<name>) before running.
func DevTo(projectDir, outDir string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	if isSchemaOnlyDir(absDir) {
		cfg, err := LoadConfig(absDir)
		if err != nil {
			return err
		}
		if outDir == "" {
			outDir = filepath.Join("out", cfg.Name)
		}
		absOut, err := filepath.Abs(outDir)
		if err != nil {
			return err
		}
		if err := GenerateTo(absDir, absOut); err != nil {
			return err
		}
		absDir = absOut
	}
	if err := migrateDev(absDir); err != nil {
		return fmt.Errorf("development migration: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := exec.CommandContext(ctx, "go", "run", "./cmd/server", "-conf", "./configs")
	cmd.Dir = absDir
	cmd.Env = buildToolEnv()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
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
		target := os.Getenv("ATLAS_DATABASE_URL")
		if target == "" {
			return fmt.Errorf("set ATLAS_DATABASE_URL for the %s development database", db.Driver)
		}
		return applyHistory(root, dir, target, "")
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
