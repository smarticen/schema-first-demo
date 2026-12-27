package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// VerifyOptions configures `sf verify`.
type VerifyOptions struct {
	Target          string
	DB              string
	ProjectDir      string
	OutDir          string
	CheckDrift      bool
	NoQuality       bool
	StrictTools     bool
	Prove           bool
	RequirePipeline bool
	RequireBindings bool
	EvidenceOut     string
	ProofOut        string
}

// Verify runs generation, linting, optional drift checks and the selected
// target's tests, quality checks and build.
// For schema-only directories, it verifies inside a temporary workspace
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
	return verifyWithContext(context.Background(), opts)
}

func verifyWithContext(ctx context.Context, opts VerifyOptions) error {
	absDir, err := filepath.Abs(opts.ProjectDir)
	if err != nil {
		return err
	}
	cfg, err := loadBuildConfig(absDir, opts.Target, opts.DB)
	if err != nil {
		return err
	}
	sourceDir := absDir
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
		return fmt.Errorf("--out is only supported when verifying a schema-only directory")
	}
	env := buildToolEnv()

	if cfg.Target == targetTypeScript || !fileExists(filepath.Join(absDir, "cmd", "server", "wire_gen.go")) {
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
		if err := checkGenerated(absDir, cfg.Web.Dir); err != nil {
			return err
		}
	}

	if cfg.hasTypeScript() {
		web := filepath.Join(absDir, cfg.Web.Dir)
		if dirExists(filepath.Join(web, "test")) {
			if err := runCmd(web, env, "npm", "test"); err != nil {
				return err
			}
		}
	}

	if !opts.NoQuality && cfg.Quality.IsEnabled() {
		if err := runQualityCheckAbs(absDir, cfg, "full", opts.StrictTools); err != nil {
			return err
		}
	}

	if cfg.Target != targetTypeScript {
		if err = verifyGoBuild(absDir, env, cfg); err != nil {
			return err
		}
	}
	if opts.Prove || opts.RequirePipeline || opts.RequireBindings || opts.ProofOut != "" || opts.EvidenceOut != "" {
		prove := proveOptions{dir: sourceDir, target: opts.Target, generated: absDir, requirePipeline: opts.RequirePipeline, requireBindings: opts.RequireBindings, out: opts.ProofOut, evidence: opts.EvidenceOut}
		if err = prove.prove(ctx); err != nil {
			return err
		}
	}
	fmt.Printf("\n[%s] ALL CHECKS PASSED!\n", cfg.Name)
	return nil
}

func verifyGoBuild(absDir string, env []string, cfg *ProjectConfig) error {
	fmt.Printf("\n[%s] Running go vet...\n", cfg.Name)
	if err := runCmd(absDir, env, "go", "vet", "./..."); err != nil {
		return err
	}

	fmt.Printf("\n[%s] Running go test...\n", cfg.Name)
	if err := runCmd(absDir, env, "go", "test", "-v", "./..."); err != nil {
		return err
	}

	fmt.Printf("\n[%s] Building ./cmd/server...\n", cfg.Name)
	buildDir, err := os.MkdirTemp("", "sf-build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(buildDir)
	tmpBin := filepath.Join(buildDir, exeName("server"))
	if err := runCmd(absDir, env, "go", "build", "-o", tmpBin, "./cmd/server"); err != nil {
		return err
	}

	return nil
}

func checkGenerated(dir, webDir string) error {
	args := []string{"status", "--porcelain=v1", "--untracked-files=all", "--",
		"api/", "internal/conf/", "internal/data/db/", "internal/data/aip_sql_gen.go",
		"internal/data/provider_gen.go", "internal/biz/provider_gen.go",
		"internal/biz/arch_runtime_gen.go", "internal/biz/arch_lifecycle_gen.go", "internal/biz/arch_contract_gen_test.go",
		"internal/service/provider_gen.go", "internal/service/crud_helpers_gen.go", "internal/server/register_gen.go",
		"cmd/server/wire_gen.go", "openapi.yaml", "topology.mmd", "topology.json", "topology.c4",
		"internal/data/sql/snapshot/", filepath.Join(webDir, "src/gen"), filepath.Join(webDir, "server/gen"), "internal/server/webdist/", "internal/server/.sf-webdist", "internal/server/streams_gen.go", "internal/server/connect_gen.go", "internal/server/validator_gen.go"}
	// A single API module can mix handwritten contracts and generated CRUD
	// services. Compare only the managed paths plus their ownership manifest.
	if fileExists(filepath.Join(dir, "internal/data/sql/crud-model.json")) {
		args = append(args, "internal/data/sql/crud-model.json", "internal/data/sql/migrations/")
	}
	if fileExists(filepath.Join(dir, ".sf/crud-layers.json")) {
		args = append(args, ".sf/crud-layers.json")
	}
	if fileExists(filepath.Join(dir, crudContracts)) {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		files, err := inputOwners(root, crudContracts)
		if err != nil {
			return err
		}
		args = append(args, crudContracts)
		api := protoPaths(dir).api
		for file := range files {
			if !filepath.IsLocal(file) {
				return fmt.Errorf("invalid generated contract path %q", file)
			}
			args = append(args, ":(literal)"+filepath.ToSlash(filepath.Join(api, file)))
		}
	}
	cmd := exec.Command("git", args...)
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
