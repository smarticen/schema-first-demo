package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// VerifyOptions configures `sf verify`.
type VerifyOptions struct {
	ProjectDir  string
	OutDir      string
	CheckDrift  bool
	NoQuality   bool
	StrictTools bool
}

// Verify runs lint, generate, optional drift check, quality check, go vet, go test, and go build ./cmd/server.
// For schema-only directories (containing schema/), it verifies inside a temporary workspace
// so the source schema directory remains completely clean.
func Verify(projectDir string, checkDrift bool) error {
	return VerifyTo(projectDir, "", checkDrift)
}

// VerifyTo runs the full verification pipeline. For schema-only directories,
// if outDir is empty an ephemeral temp directory is used and cleaned up afterward;
// if outDir is provided the materialized runnable app is kept there.
func VerifyTo(projectDir, outDir string, checkDrift bool) error {
	return VerifyWithOptions(VerifyOptions{
		ProjectDir: projectDir,
		OutDir:     outDir,
		CheckDrift: checkDrift,
	})
}

// VerifyWithOptions runs the full verification pipeline including optional quality checks.
func VerifyWithOptions(opts VerifyOptions) error {
	absDir, err := filepath.Abs(opts.ProjectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	checkDrift := opts.CheckDrift
	if isSchemaOnlyDir(absDir) {
		if opts.OutDir == "" {
			tmpDir, err := os.MkdirTemp("", "sf-verify-"+cfg.Name+"-*")
			if err != nil {
				return err
			}
			defer func() { _ = os.RemoveAll(tmpDir) }()
			fmt.Printf("[%s] Verifying schema-only directory in temporary workspace...\n", cfg.Name)
			if err := materializeSchemaDir(absDir, tmpDir, cfg); err != nil {
				return err
			}
			absDir = tmpDir
			checkDrift = false
		} else {
			absOut, err := filepath.Abs(opts.OutDir)
			if err != nil {
				return err
			}
			fmt.Printf("[%s] Materializing schema-only directory -> %s...\n", cfg.Name, absOut)
			if err := materializeSchemaDir(absDir, absOut, cfg); err != nil {
				return err
			}
			absDir = absOut
		}
	} else if opts.OutDir != "" {
		return fmt.Errorf("--out is only supported when verifying a schema-only directory (containing schema/)")
	}
	env := buildToolEnv()

	if !fileExists(filepath.Join(absDir, "cmd", "server", "wire_gen.go")) {
		if err := Generate(absDir); err != nil {
			return err
		}
		if err := Lint(absDir, false); err != nil {
			return err
		}
	} else {
		if err := Lint(absDir, false); err != nil {
			return err
		}
		if err := Generate(absDir); err != nil {
			return err
		}
		if err := Lint(absDir, false); err != nil {
			return err
		}
	}
	if checkDrift {
		fmt.Printf("\n[%s] Checking generated file drift...\n", cfg.Name)
		if err := checkGenerated(absDir); err != nil {
			return err
		}
	}

	if !opts.NoQuality && cfg.Quality.IsEnabled() {
		if err := runQualityCheckAbs(absDir, cfg, "full", opts.StrictTools); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] Running go vet...\n", cfg.Name)
	if err := runCmd(absDir, env, "go", "vet", "./..."); err != nil {
		return err
	}

	fmt.Printf("\n[%s] Running go test...\n", cfg.Name)
	if err := runCmd(absDir, env, "go", "test", "-v", "./..."); err != nil {
		return err
	}

	fmt.Printf("\n[%s] Building ./cmd/server...\n", cfg.Name)
	tmpBin := filepath.Join(os.TempDir(), exeName("sf-verify-"+cfg.Name))
	defer func() { _ = os.Remove(tmpBin) }()
	if err := runCmd(absDir, env, "go", "build", "-o", tmpBin, "./cmd/server"); err != nil {
		return err
	}

	fmt.Printf("\n[%s] ALL CHECKS PASSED!\n", cfg.Name)
	return nil
}

func checkGenerated(dir string) error {
	cmd := exec.Command("git", "status", "--porcelain=v1", "--untracked-files=all", "--",
		"api/", "internal/conf/", "internal/data/db/", "internal/data/aip_sql_gen.go",
		"internal/data/provider_gen.go", "internal/biz/provider_gen.go",
		"internal/service/provider_gen.go", "internal/server/register_gen.go",
		"cmd/server/wire_gen.go", "openapi.yaml", "topology.mmd", "topology.json", "topology.c4",
		"internal/data/sql/snapshot/")
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("check generated files: %w", err)
	}
	if len(out) > 0 {
		return fmt.Errorf("generated files drifted (run `sf generate` and commit):\n%s", out)
	}
	return nil
}
