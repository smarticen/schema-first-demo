package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sfgo"
)

// Generate runs the kratos-layout v3 generation pipeline (skipping 3 and 4 with db: none):
//  1. Sync proto/third_party/sf/v1/options.proto & run buf generate (pb, grpc, http, openapi, _plugin errors, _plugin policy, conf)
//  2. descriptor-driven template codegen (SQL, AIP SQL, biz, data, service, server, tests, incremental stubs, custom templates)
//  3. Replay versioned migrations and export the schema snapshot
//  4. sqlc generate
//  5. go mod tidy
//  6. Google Wire (cmd/server/wire_gen.go)
func Generate(projectDir string) error {
	return GenerateTo(projectDir, "")
}

// GenerateTo runs the generation pipeline.
// When projectDir is a schema-only directory, it materializes
// into outDir (defaulting to ./out/<name>) without writing generated files into projectDir.
func GenerateTo(projectDir, outDir string) error {
	return generateTarget(projectDir, outDir, "", "")
}

func generateTarget(projectDir, outDir, target, db string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := loadBuildConfig(absDir, target, db)
	if err != nil {
		return err
	}
	if isSchemaOnlyDir(absDir) {
		if outDir == "" {
			outDir = filepath.Join("out", cfg.Name)
		}
		absOut, err := filepath.Abs(outDir)
		if err != nil {
			return err
		}
		fmt.Printf("[%s] Materializing schema-only directory -> %s...\n", cfg.Name, absOut)
		if err := materializeSchemaDir(absDir, absOut, cfg); err != nil {
			return err
		}
		absDir = absOut
	} else if outDir != "" {
		return fmt.Errorf("--out is only supported when generating from a schema-only directory")
	}
	env := buildToolEnv()
	sfExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve sf executable path: %w", err)
	}
	sfExeSlash := filepath.ToSlash(sfExe)
	sfTmp := filepath.Join(absDir, ".sf")
	if err := os.MkdirAll(sfTmp, 0o755); err != nil {
		return err
	}

	if err := prepareModelWorkspace(absDir, cfg, env); err != nil {
		return err
	}
	fds, err := buildAPIDescriptors(absDir, env)
	if err != nil {
		return err
	}
	include := apiInputs(absDir)
	goPlan, err := appGoBufPlan(absDir, cfg, fds)
	if err != nil {
		return err
	}
	opts := codegen.Options{
		IncludeFile: include, GoMappings: goPlan.mappings,
		GoModule: cfg.GoModule, DefaultLanguage: cfg.language(), DB: cfg.DB,
		Connect: cfg.Target == targetFullStack, WebDir: cfg.Web.Dir,
		TemplateDir: filepath.Join(absDir, filepath.FromSlash(cfg.Codegen.TemplateDir)),
		Custom:      cfg.Codegen.Custom,
	}
	var arch *archir.Architecture
	var goApp *sfgo.Plan
	var starters []*codegen.ResourceSpec
	if cfg.Target == targetTypeScript {
		gen, err := opts.NewPlugin(fds)
		if err != nil {
			return err
		}
		arch, err = plugin.Architecture(gen, cfg.language())
		if err != nil {
			return err
		}
		if serverDB(cfg.DB) {
			starters, err = codegen.StarterResources(arch, cfg.language())
			if err != nil {
				return err
			}
		}
	} else {
		goApp, err = sfgo.Prepare(opts, fds)
		if err != nil {
			return err
		}
		arch, starters = goApp.Arch, goApp.Storage
	}
	// Reject type changes before refreshing the Go types or browser SDK.
	var ddl, metadata []byte
	if len(starters) != 0 {
		fmt.Printf("[%s] Checking %s resource migrations...\n", cfg.Name, cfg.DB)
		ddl, metadata, err = inspectResourceHistory(absDir, cfg, starters, true)
		if err != nil {
			return err
		}
	}
	if err := installStarter(absDir, cfg, arch); err != nil {
		return err
	}
	if cfg.Target != targetTypeScript && fileExists(filepath.Join(absDir, "buf.yaml")) {
		if err := BootstrapSkeleton(absDir, cfg); err != nil {
			return err
		}
	}
	if cfg.hasTypeScript() {
		if err := generateTypeScript(absDir, cfg, fds, arch, env); err != nil {
			return err
		}
	}
	if cfg.Target == targetTypeScript {
		if len(starters) > 0 {
			if err := writeSnapshot(migrationDir(absDir), ddl, metadata); err != nil {
				return err
			}
		}
		if len(opts.Custom) > 0 {
			model, err := codegen.ParseDescriptors(opts, fds)
			if err != nil {
				return err
			}
			if err := model.RenderCustom(absDir, opts.Custom); err != nil {
				return err
			}
		}
		return buildTypeScript(absDir, cfg, env)
	}

	steps := 6
	if cfg.DB == dbNone {
		steps = 4
	}
	fmt.Printf("\n[%s] [1/%d] buf generate (pb, grpc, http, openapi, errors, policy, topology, conf)...\n", cfg.Name, steps)
	apiGenCfg, err := goPlan.render(absDir, sfExeSlash, cfg.GoModule, fds)
	if err != nil {
		return err
	}
	apiGenPath := filepath.Join(sfTmp, "buf.gen.api.yaml")
	if err := os.WriteFile(apiGenPath, apiGenCfg, 0o644); err != nil {
		return err
	}
	if err := generateGoBindings(absDir, env, apiGenPath); err != nil {
		return err
	}
	if cfg.Web.SDKCmd != "" && dirExists(filepath.Join(absDir, filepath.FromSlash(cfg.Web.Dir))) {
		fmt.Printf("\n[%s] Generating web SDK (%s)...\n", cfg.Name, cfg.Web.SDKCmd)
		if err := runCmd(absDir, env, "sh", "-c", cfg.Web.SDKCmd); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] [2/%d] Generating kratos-layout layers (db=%s)...\n", cfg.Name, steps, cfg.DB)
	if err := goApp.Render(absDir); err != nil {
		return err
	}

	if cfg.Target == targetFullStack {
		if err := buildTypeScript(absDir, cfg, env); err != nil {
			return err
		}
	}

	// [3/6] Only migrations define the schema. Never repair checksums here.
	sqlDir := filepath.Join(absDir, "internal", "data", "sql")
	if cfg.DB != dbNone && dirExists(sqlDir) {
		fmt.Printf("\n[%s] [3/6] Export schema from migration history...\n", cfg.Name)
		if len(starters) == 0 {
			ddl, metadata, err = inspectHistory(migrationDir(absDir), cfg)
			if err != nil {
				return err
			}
		}
		if err := writeSnapshot(migrationDir(absDir), ddl, metadata); err != nil {
			return err
		}

		// [4/6] sqlc generate
		fmt.Printf("\n[%s] [4/6] sqlc generate...\n", cfg.Name)
		if err := runCmd(sqlDir, env, "sqlc", "generate"); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] [%d/%d] go mod tidy...\n", cfg.Name, steps-1, steps)
	if fileExists(filepath.Join(absDir, "go.mod")) {
		if err := seedRuntimeModules(absDir, env); err != nil {
			return err
		}
		if err := runCmd(absDir, env, "go", "mod", "tidy"); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] [%d/%d] wire ./cmd/server...\n", cfg.Name, steps, steps)
	if fileExists(filepath.Join(absDir, "cmd", "server", "wire.go")) {
		if _, err := exec.LookPath("wire"); err == nil {
			if err := runCmd(absDir, env, "wire", "./cmd/server"); err != nil {
				return err
			}
		} else if gb := goBinDir(); gb != "" && fileExists(filepath.Join(gb, exeName("wire"))) {
			if err := runCmd(absDir, env, filepath.Join(gb, exeName("wire")), "./cmd/server"); err != nil {
				return err
			}
		} else {
			if err := runCmd(absDir, env, "go", "run", "github.com/google/wire/cmd/wire@v0.7.0", "./cmd/server"); err != nil {
				return err
			}
		}
	}

	fmt.Printf("\n[%s] Generation completed successfully!\n", cfg.Name)
	return nil
}
