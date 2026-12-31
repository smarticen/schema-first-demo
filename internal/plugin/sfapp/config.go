// Package sfapp composes the descriptor-driven application generators as a
// single local protoc plugin. The generation process never calls the sf CLI.
package sfapp

import (
	"fmt"
	"path"
	"regexp"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/plugin/sfgo"

	"golang.org/x/mod/module"
)

type Config struct {
	Name, Target, GoModule, DB, TemplateDir string
	Source                                  string
	codegen                                 sfgo.CodegenConfig
	plan                                    backend.Plan
	// Project opts into local reconciliation. With no project, the plugin
	// only returns files through CodeGeneratorResponse.
	Project       string
	moduleOnly    bool
	sourceHistory bool
	// Models is a list of module-relative resource files or directories.
	// All other FileToGenerate entries are ordinary API inputs.
	Models []string
}

// Managed projects keep each ordinary RPC in an editable file.
func (cfg Config) splitHandlers() bool { return cfg.Project != "" }

var appName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func (cfg *Config) defaults() error {
	if cfg.Target == "" {
		cfg.Target = backend.FullStack
	}
	plan, err := backend.Resolve(cfg.Target)
	if err != nil {
		return err
	}
	cfg.plan = plan
	if cfg.Source != "" {
		if err := cfg.loadSource(); err != nil {
			return err
		}
	}
	if cfg.Project != "" && !validName(cfg.Project) {
		return fmt.Errorf("project must be a relative subdirectory, got %q", cfg.Project)
	}
	switch cfg.DB {
	case "", "none", "sqlite", "postgres", "mysql":
	default:
		return fmt.Errorf("unsupported database %q", cfg.DB)
	}
	if cfg.Name == "" && cfg.GoModule != "" {
		cfg.Name = path.Base(cfg.GoModule)
	}
	if cfg.Name == "" {
		cfg.Name = "app"
	}
	if !appName.MatchString(cfg.Name) {
		return fmt.Errorf("invalid project name %q", cfg.Name)
	}
	if cfg.GoModule == "" {
		cfg.GoModule = "example.com/" + cfg.Name
	}
	if err := module.CheckPath(cfg.GoModule); err != nil {
		return fmt.Errorf("invalid go_module: %w", err)
	}
	return nil
}
