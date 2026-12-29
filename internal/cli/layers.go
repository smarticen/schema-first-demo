package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/lint"
	"schema-first-demo/internal/quality"
)

// A schema-only lint materializes an unbuilt skeleton. Check its imports
// directly and run depguard against the separately compiled business module
// if present. In a built workspace the generated module itself is loadable.
func checkProjectLayers(source, materialized string, cfg *ProjectConfig, env []string) error {
	if source != materialized && cfg.Codegen.BusinessDir != "" {
		app := filepath.Join(source, cfg.Codegen.BusinessDir)
		if fileExists(filepath.Join(app, "go.mod")) {
			module, err := parseGoModModule(app)
			if err != nil {
				return err
			}
			if err := checkLayerImports(materialized, cfg.GoModule); err != nil {
				return err
			}
			if err := checkLayerImports(app, cfg.GoModule); err != nil {
				return err
			}
			return checkLayerBoundaries(app, module, env)
		}
	}
	return checkLayerBoundaries(materialized, cfg.GoModule, env)
}

// checkLayerBoundaries prefers golangci-lint's depguard linter (the ecosystem
// standard) when the binary is available, and falls back to the built-in AST
// checker so `sf lint` still works in minimal environments without it.
func checkLayerBoundaries(absDir, goModule string, env []string) error {
	if bin, ok := lookPathInEnv(env, "golangci-lint"); ok {
		cfgPath, err := writeLayerLintConfig(goModule)
		if err == nil {
			defer func() { _ = os.Remove(cfgPath) }()
			out, runErr := runCmdOutput(absDir, env, bin, "run", "--allow-serial-runners", "--config", cfgPath, "--enable-only", "depguard", "./...")
			if runErr == nil {
				return nil
			}
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 && strings.Contains(out, "(depguard)") {
				return fmt.Errorf("layer lint FAILED (golangci-lint depguard):\n%s", strings.TrimSpace(out))
			}
			fmt.Printf("  golangci-lint depguard could not complete; falling back to built-in AST check\n")
		}
	}
	return checkLayerImports(absDir, goModule)
}

func checkLayerImports(absDir, goModule string) error {
	violations, err := lint.CheckLayers(absDir, goModule)
	if err != nil {
		return err
	}
	if len(violations) > 0 {
		var b strings.Builder
		b.WriteString("layer lint FAILED:\n")
		for _, v := range violations {
			fmt.Fprintf(&b, "  - %s\n", v.String())
		}
		return fmt.Errorf("%s", b.String())
	}
	return nil
}

// writeLayerLintConfig renders the canonical depguard rules into a temporary
// golangci-lint v2 config so `sf lint` does not depend on the project's
// .golangci.yml staying in sync.
func writeLayerLintConfig(goModule string) (string, error) {
	f, err := os.CreateTemp("", "sf-layers-*.golangci.yml")
	if err != nil {
		return "", err
	}
	cfg := quality.RenderGolangCILintYAML(quality.Spec{GoModule: goModule, Preset: "minimal", ExcludeGenerated: true})
	if _, err := f.Write(cfg); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func runCmdOutput(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// lookPathInEnv resolves name against the PATH carried by env, which includes
// GOPATH/bin and the directory of the running sf binary.
func lookPathInEnv(env []string, name string) (string, bool) {
	for _, kv := range env {
		if !strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			continue
		}
		for _, dir := range filepath.SplitList(kv[len("PATH="):]) {
			if dir == "" {
				continue
			}
			cand := filepath.Join(dir, exeName(name))
			st, err := os.Stat(cand)
			if err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return cand, true
			}
		}
	}
	return "", false
}
