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
	Quality  QualityConfig `yaml:"quality"`
	Web      WebConfig     `yaml:"web"`
}

// QualityConfig configures quality shift-left tools and thresholds.
type QualityConfig struct {
	Enabled          *bool    `yaml:"enabled"`
	Preset           string   `yaml:"preset"`
	MaxCCN           int      `yaml:"max_ccn"`
	MaxFuncLines     int      `yaml:"max_func_lines"`
	JSCPDMinTokens   int      `yaml:"jscpd_min_tokens"`
	JSCPDMinLines    int      `yaml:"jscpd_min_lines"`
	ExcludeGenerated *bool    `yaml:"exclude_generated"`
	ExtraIgnore      []string `yaml:"extra_ignore"`
}

// WebConfig configures optional frontend SPA embedding and SDK generation.
type WebConfig struct {
	Dir     string `yaml:"dir"`
	DistDir string `yaml:"dist_dir"`
	SDKCmd  string `yaml:"sdk_cmd"`
}

// IsEnabled reports whether quality checks are enabled (defaults to true).
func (q QualityConfig) IsEnabled() bool {
	return q.Enabled == nil || *q.Enabled
}

// ExcludesGenerated reports whether generated files are ignored by quality checks (defaults to true).
func (q QualityConfig) ExcludesGenerated() bool {
	return q.ExcludeGenerated == nil || *q.ExcludeGenerated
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

func applyConfigDefaults(cfg *ProjectConfig) {
	if cfg.DB == "" {
		cfg.DB = "sqlite"
	}
	if cfg.Codegen.TemplateDir == "" {
		cfg.Codegen.TemplateDir = ".sf/templates"
	}
	if cfg.Quality.Preset == "" {
		cfg.Quality.Preset = "standard"
	}
	if cfg.Quality.MaxCCN <= 0 {
		switch cfg.Quality.Preset {
		case "minimal":
			cfg.Quality.MaxCCN = 20
		case "strict":
			cfg.Quality.MaxCCN = 10
		default:
			cfg.Quality.MaxCCN = 12
		}
	}
	if cfg.Quality.MaxFuncLines <= 0 {
		switch cfg.Quality.Preset {
		case "minimal":
			cfg.Quality.MaxFuncLines = 120
		case "strict":
			cfg.Quality.MaxFuncLines = 60
		default:
			cfg.Quality.MaxFuncLines = 80
		}
	}
	if cfg.Quality.JSCPDMinTokens <= 0 {
		cfg.Quality.JSCPDMinTokens = 50
	}
	if cfg.Quality.JSCPDMinLines <= 0 {
		cfg.Quality.JSCPDMinLines = 5
	}
	if cfg.Web.Dir == "" {
		cfg.Web.Dir = "web"
	}
	if cfg.Web.DistDir == "" {
		cfg.Web.DistDir = filepath.ToSlash(filepath.Join(cfg.Web.Dir, "dist"))
	}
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
	applyConfigDefaults(&cfg)
	return &cfg, nil
}

func loadConfigFromGoMod(projectDir string) (*ProjectConfig, error) {
	mod, err := parseGoModModule(projectDir)
	if err != nil {
		return nil, fmt.Errorf("missing sf.yaml and could not read go.mod in %s: %w", projectDir, err)
	}
	cfg := &ProjectConfig{
		Name:     filepath.Base(projectDir),
		GoModule: mod,
	}
	applyConfigDefaults(cfg)
	return cfg, nil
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
