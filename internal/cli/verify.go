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
	RequireBehavior bool
	RequireTraces   bool
	Refinement      string
	Decisions       string
	EvidenceOut     string
	CheckEvidence   string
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
// if outDir is provided the generated project or module is kept there.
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

func (opts VerifyOptions) proofOptions(source, generated string) (proveOptions, bool) {
	enabled := opts.Prove || opts.RequireTraces || opts.RequirePipeline || opts.RequireBindings || opts.RequireBehavior ||
		opts.Decisions != "" || opts.Refinement != "" || opts.ProofOut != "" || opts.EvidenceOut != "" || opts.CheckEvidence != ""
	return proveOptions{
		dir: source, target: opts.Target, generated: generated,
		requirePipeline: opts.RequirePipeline, requireBindings: opts.RequireBindings,
		requireBehavior: opts.RequireBehavior, refinement: opts.Refinement, decisions: opts.Decisions,
		out: opts.ProofOut, evidence: opts.EvidenceOut, checkEvidence: opts.CheckEvidence,
	}, enabled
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
	work, err := prepareBuild(sourceDir, opts.OutDir, cfg)
	if err != nil {
		return err
	}
	defer work.cleanup()
	absDir = work.dir
	env := buildToolEnv()
	plan := cfg.plan()

	prove, enabled := opts.proofOptions(sourceDir, absDir)
	if err := prove.validateDecisions(); err != nil {
		return err
	}

	if plan.GoModule() && fileExists(filepath.Join(absDir, "cmd", "server", "wire_gen.go")) {
		if err := Lint(absDir, false); err != nil {
			return err
		}
	}
	if err := generateWorkspace(sourceDir, absDir, cfg); err != nil {
		return err
	}
	if err := Lint(absDir, false); err != nil {
		return err
	}

	// Only the application test process receives the fresh destination.
	// Never discover a previous report in the project or the evidence directory.
	var traceFile string
	if opts.RequireTraces {
		dir, err := os.MkdirTemp("", "sf-traces-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		traceFile, err = filepath.Abs(filepath.Join(dir, "behavior-traces.json"))
		if err != nil {
			return err
		}
	}
	if cfg.separateWeb() {
		if err := buildApplicationWeb(sourceDir, absDir, env, true); err != nil {
			return err
		}
	} else if plan.TypeScript() {
		web := filepath.Join(absDir, cfg.Web.Dir)
		if dirExists(filepath.Join(web, "test")) {
			testEnv := env
			if !plan.GoModule() && traceFile != "" {
				testEnv = append(testEnv, "SF_BEHAVIOR_TRACES="+traceFile)
			}
			if err := runCmd(web, testEnv, "npm", "test"); err != nil {
				return err
			}
		}
	}

	if opts.Decisions != "" {
		prove.before, err = prove.extractDecisions(ctx)
		if err != nil {
			return fmt.Errorf("--decisions: %w", err)
		}
	}
	if plan.GoModule() {
		if err = verifyGoBuild(sourceDir, absDir, env, cfg, opts, traceFile); err != nil {
			return err
		}
	} else if !opts.NoQuality && cfg.Quality.IsEnabled() {
		if err := runQualityCheckAbs(absDir, cfg, "full", opts.StrictTools, env); err != nil {
			return err
		}
	}
	if enabled {
		if opts.RequireTraces {
			info, err := os.Lstat(traceFile)
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("--require-traces: application tests must write a fresh nonempty JSON file to SF_BEHAVIOR_TRACES")
			}
			prove.traces = traceFile
		}
		if err = prove.prove(ctx); err != nil {
			return err
		}
	}
	if err := work.publish(cfg.Target); err != nil {
		return err
	}
	if opts.CheckDrift && work.output != "" {
		fmt.Printf("\n[%s] Checking generated file drift...\n", cfg.Name)
		if err := checkGenerated(work.output, cfg.Web.Dir); err != nil {
			return err
		}
	}
	fmt.Printf("\n[%s] ALL CHECKS PASSED!\n", cfg.Name)
	return nil
}

// A private Go workspace selects the actual output even for --out and
// ephemeral verification. Neither module depends on a generated go.work file.
func applicationBuild(source, generated, tmp string, cfg *ProjectConfig, env []string) (string, []string, error) {
	if source == generated || cfg.Codegen.BusinessDir == "" {
		return generated, env, nil
	}
	// Go compares module directories with the physical working directory.
	app, err := filepath.EvalSymlinks(filepath.Join(source, cfg.Codegen.BusinessDir))
	if err != nil {
		return "", nil, err
	}
	generated, err = filepath.EvalSymlinks(generated)
	if err != nil {
		return "", nil, err
	}
	if !fileExists(filepath.Join(app, "go.mod")) {
		return "", nil, fmt.Errorf("codegen.business_dir requires an application module at %s", app)
	}
	env = append(env, "GOWORK="+filepath.Join(tmp, "go.work"))
	if err := runCmd(tmp, env, "go", "work", "init", app); err != nil {
		return "", nil, err
	}
	if err := runCmd(tmp, env, "go", "work", "edit", "-replace", cfg.GoModule+"="+generated); err != nil {
		return "", nil, err
	}
	return app, env, nil
}

func verifyGoBuild(source, generated string, env []string, cfg *ProjectConfig, opts VerifyOptions, traceFile string) error {
	buildDir, err := os.MkdirTemp("", "sf-build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(buildDir)
	check := func(dir string, env []string, collect bool) error {
		if !opts.NoQuality && cfg.Quality.IsEnabled() {
			if err := runQualityCheckAbs(dir, cfg, "full", opts.StrictTools, env); err != nil {
				return err
			}
		}
		fmt.Printf("\n[%s] Running go vet and tests in %s...\n", cfg.Name, dir)
		if err := runCmd(dir, env, "go", "vet", "./..."); err != nil {
			return err
		}
		if collect && traceFile != "" {
			return runCmd(dir, append(env, "SF_BEHAVIOR_TRACES="+traceFile), "go", "test", "-count=1", "-v", "./...")
		}
		return runCmd(dir, env, "go", "test", "-v", "./...")
	}
	if err := check(generated, env, source == generated || cfg.Codegen.BusinessDir == ""); err != nil {
		return err
	}
	app, buildEnv, err := applicationBuild(source, generated, buildDir, cfg, env)
	if err != nil {
		return err
	}
	if app != generated {
		if err := check(app, buildEnv, true); err != nil {
			return err
		}
	}
	fmt.Printf("\n[%s] Building ./cmd/server...\n", cfg.Name)
	return runCmd(app, buildEnv, "go", "build", "-o", filepath.Join(buildDir, exeName("server")), "./cmd/server")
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
