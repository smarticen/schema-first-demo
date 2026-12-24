package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Generate runs the full 6-stage kratos-layout v3 generation pipeline:
//  1. Sync third_party/sf/v1/options.proto & run buf generate (pb, grpc, http, openapi, _plugin errors, _plugin policy, conf)
//  2. descriptor-driven template codegen (SQL, AIP SQL, biz, data, service, server, tests, incremental stubs, custom templates)
//  3. Replay versioned migrations and export the schema snapshot
//  4. sqlc generate
//  5. go mod tidy
//  6. Google Wire (cmd/server/wire_gen.go)
func Generate(projectDir string) error {
	return GenerateTo(projectDir, "")
}

// GenerateTo runs the full 6-stage generation pipeline.
// When projectDir is a schema-only directory (containing schema/), it materializes
// into outDir (defaulting to ./out/<name>) without writing generated files into projectDir.
func GenerateTo(projectDir, outDir string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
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
		return fmt.Errorf("--out is only supported when generating from a schema-only directory (containing schema/)")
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

	if fileExists(filepath.Join(absDir, "buf.yaml")) {
		if err := SyncSFOptionsProto(absDir, cfg.GoModule); err != nil {
			return err
		}
		if err := BootstrapSkeleton(absDir, cfg); err != nil {
			return err
		}
	}

	// [1/6] buf generate (api + errors + policy + topology + internal/conf)
	fmt.Printf("\n[%s] [1/6] buf generate (pb, grpc, http, openapi, errors, policy, topology, conf)...\n", cfg.Name)
	if !fileExists(filepath.Join(absDir, "buf.lock")) {
		if err := runCmd(absDir, env, "buf", "dep", "update"); err != nil {
			return err
		}
	}
	apiGenCfg := fmt.Sprintf(`version: v2
inputs:
  - directory: .
    exclude_paths: [internal/conf]
plugins:
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: api
    opt: paths=source_relative
  - local: protoc-gen-go-http
    out: api
    opt: paths=source_relative
  - local: protoc-gen-openapi
    out: .
    strategy: all
    opt:
      - fq_schema_naming=true
      - default_response=false
  - local: [%q, "_plugin", "errors"]
    out: api
    opt: paths=source_relative
  - local: [%q, "_plugin", "policy"]
    out: api
    opt: paths=source_relative
  - local: [%q, "_plugin", "topology"]
    out: .
    strategy: all
`, sfExeSlash, sfExeSlash, sfExeSlash)
	apiGenPath := filepath.Join(sfTmp, "buf.gen.api.yaml")
	if err := os.WriteFile(apiGenPath, []byte(apiGenCfg), 0o644); err != nil {
		return err
	}
	if err := runCmd(absDir, env, "buf", "generate", "--template", apiGenPath); err != nil {
		return err
	}
	if fileExists(filepath.Join(absDir, "buf.gen.config.yaml")) {
		if err := runCmd(absDir, env, "buf", "generate", "--template", "buf.gen.config.yaml"); err != nil {
			return err
		}
	}
	if cfg.Web.SDKCmd != "" && dirExists(filepath.Join(absDir, filepath.FromSlash(cfg.Web.Dir))) {
		fmt.Printf("\n[%s] Generating web SDK (%s)...\n", cfg.Name, cfg.Web.SDKCmd)
		if err := runCmd(absDir, env, "sh", "-c", cfg.Web.SDKCmd); err != nil {
			return err
		}
	}

	// [2/6] Template-based Kratos layer code generation
	fmt.Printf("\n[%s] [2/6] Generating kratos-layout layers (SQL, AIP SQL, biz, data, service, server, tests, custom)...\n", cfg.Name)
	descPath := filepath.Join(sfTmp, "api.binpb")
	if err := runCmd(absDir, env, "buf", "build", "api", "-o", descPath); err != nil {
		return err
	}
	rawDesc, err := os.ReadFile(descPath)
	if err != nil {
		return err
	}
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(rawDesc, &fds); err != nil {
		return fmt.Errorf("unmarshal api.binpb: %w", err)
	}

	var custom []codegen.CustomTemplate
	for _, ct := range cfg.Codegen.Custom {
		custom = append(custom, codegen.CustomTemplate{
			Name:        ct.Name,
			TemplateDir: ct.TemplateDir,
			Out:         ct.Out,
		})
	}
	overrideDir := filepath.Join(absDir, filepath.FromSlash(cfg.Codegen.TemplateDir))
	if err := codegen.Generate(absDir, codegen.Options{
		GoModule:    cfg.GoModule,
		DB:          cfg.DB,
		TemplateDir: overrideDir,
		Custom:      custom,
	}, &fds); err != nil {
		return err
	}

	// [3/6] Only migrations define the schema. Never repair checksums here.
	sqlDir := filepath.Join(absDir, "internal", "data", "sql")
	if dirExists(sqlDir) {
		fmt.Printf("\n[%s] [3/6] Replay migrations and export snapshot...\n", cfg.Name)
		if err := writeSnapshot(migrationDir(absDir), cfg); err != nil {
			return err
		}

		// [4/6] sqlc generate
		fmt.Printf("\n[%s] [4/6] sqlc generate...\n", cfg.Name)
		if err := runCmd(sqlDir, env, "sqlc", "generate"); err != nil {
			return err
		}
	}

	// [5/6] go mod tidy
	fmt.Printf("\n[%s] [5/6] go mod tidy...\n", cfg.Name)
	if fileExists(filepath.Join(absDir, "go.mod")) {
		if err := runCmd(absDir, env, "go", "mod", "tidy"); err != nil {
			return err
		}
	}

	// [6/6] Google Wire
	fmt.Printf("\n[%s] [6/6] wire ./cmd/server...\n", cfg.Name)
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
