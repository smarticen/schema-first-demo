package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ProjectConfig holds the minimal project configuration in sf.yaml.
type ProjectConfig struct {
	Name     string        `yaml:"name"`
	GoModule string        `yaml:"go_module"`
	DB       string        `yaml:"db"`
	Codegen  CodegenConfig `yaml:"codegen"`
}

// CodegenConfig configures template overrides and custom template directories.
type CodegenConfig struct {
	TemplateDir string                 `yaml:"template_dir"`
	Custom      []CustomTemplateConfig `yaml:"custom"`
}

// CustomTemplateConfig describes one user-defined template directory rendered during `sf generate`.
type CustomTemplateConfig struct {
	Name        string `yaml:"name"`
	TemplateDir string `yaml:"template_dir"`
	Out         string `yaml:"out"`
}

// LoadConfig reads sf.yaml from projectDir, or falls back to go.mod when sf.yaml is absent.
func LoadConfig(projectDir string) (*ProjectConfig, error) {
	cfgPath := filepath.Join(projectDir, "sf.yaml")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read %s: %w", cfgPath, err)
		}
		return loadConfigFromGoMod(projectDir)
	}
	var cfg ProjectConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", cfgPath, err)
	}
	if cfg.Name == "" {
		cfg.Name = filepath.Base(projectDir)
	}
	if cfg.GoModule == "" {
		if gm, err := parseGoModModule(projectDir); err == nil {
			cfg.GoModule = gm
		}
	}
	if cfg.GoModule == "" {
		return nil, fmt.Errorf("%s: go_module is required", cfgPath)
	}
	if cfg.DB == "" {
		cfg.DB = "sqlite"
	}
	if cfg.Codegen.TemplateDir == "" {
		cfg.Codegen.TemplateDir = ".sf/templates"
	}
	return &cfg, nil
}

func loadConfigFromGoMod(projectDir string) (*ProjectConfig, error) {
	mod, err := parseGoModModule(projectDir)
	if err != nil {
		return nil, fmt.Errorf("missing sf.yaml and could not read go.mod in %s: %w", projectDir, err)
	}
	return &ProjectConfig{
		Name:     filepath.Base(projectDir),
		GoModule: mod,
		DB:       "sqlite",
		Codegen:  CodegenConfig{TemplateDir: ".sf/templates"},
	}, nil
}

func parseGoModModule(projectDir string) (string, error) {
	f, err := os.Open(filepath.Join(projectDir, "go.mod"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
	}
	return "", fmt.Errorf("module directive not found in go.mod")
}
