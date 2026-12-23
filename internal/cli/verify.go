package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"schema-first-demo/internal/deploygen"
	"schema-first-demo/internal/ir"
)

func Verify(projectDir string, checkDrift bool) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	env := buildToolEnv()

	if err := Lint(absDir, false); err != nil {
		return err
	}
	if err := Generate(absDir); err != nil {
		return err
	}
	if checkDrift {
		fmt.Printf("\n[%s] Checking generated file drift...\n", cfg.Name)
		if err := checkGenerated(absDir); err != nil {
			return err
		}
	}
	if cfg.Template == "go-review" {
		return runCmd(absDir, env, "go", "test", "-v", "./...")
	}
	if cfg.isReviewWorker() {
		return runCmd(absDir, env, "npm", "test")
	}
	if cfg.DeployEnabled() {
		fmt.Printf("\n[%s] Validating generated Docker, Compose & Kubernetes manifests...\n", cfg.Name)
		irPath := filepath.Join(absDir, "gen", "ir", "schema-ir.json")
		rawIR, err := os.ReadFile(irPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", irPath, err)
		}
		var schemaIR ir.SchemaIR
		if err := json.Unmarshal(rawIR, &schemaIR); err != nil {
			return fmt.Errorf("parse %s: %w", irPath, err)
		}
		if err := deploygen.Validate(absDir, &schemaIR); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] Running Go tests...\n", cfg.Name)
	if err := runCmd(absDir, env, "go", "test", "-v", "./backend/..."); err != nil {
		return err
	}

	if cfg.TSEnabled() {
		fmt.Printf("\n[%s] Running TS typecheck & web build...\n", cfg.Name)
		if err := runCmd(absDir, env, "pnpm", "--filter", cfg.Targets.TS.SDKPkg, "typecheck"); err != nil {
			return err
		}
		if err := runCmd(absDir, env, "pnpm", "--filter", cfg.Targets.TS.WebPkg, "typecheck"); err != nil {
			return err
		}
		if err := runCmd(absDir, env, "pnpm", "--filter", cfg.Targets.TS.WebPkg, "build"); err != nil {
			return err
		}
	}
	if cfg.PortalEnabled() {
		fmt.Printf("\n[%s] Building Astro Starlight docs portal...\n", cfg.Name)
		if err := runCmd(absDir, env, "pnpm", "--filter", cfg.Targets.Portal.DocsPkg, "build"); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] ALL CHECKS PASSED!\n", cfg.Name)
	return nil
}

func checkGenerated(dir string) error {
	cmd := exec.Command("git", "status", "--porcelain=v1", "--untracked-files=all", "--", "gen/", ":(glob)backend/**/*.sf.go", "backend/internal/modules/", "backend/internal/biz/mapper/generated.go", "workloads.gen.go", "schema/db/migrations/", "schema/buf.lock", "go.mod", "go.sum")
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
