package cli

import (
	"fmt"
	"os"
	"path/filepath"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
	"schema-first-demo/internal/plugin/sfapp"
	"schema-first-demo/internal/plugin/sfgo"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"
)

// ProjectConfig holds the minimal project configuration in sf.yaml.
type ProjectConfig struct {
	sourceSQL      string
	sqlInputs      sfapp.SQLCLayout
	protoOnly      bool // No sf.yaml or application workspace in the source.
	targetOverride bool
	dbOverride     bool
	inferredNoDB   bool          // Go storage must be resolved from model inputs.
	Name           string        `yaml:"name"`
	Target         string        `yaml:"target"`
	GoModule       string        `yaml:"go_module"`
	DB             string        `yaml:"db"`
	Codegen        CodegenConfig `yaml:"codegen"`
	Quality        QualityConfig `yaml:"quality"`
	Web            WebConfig     `yaml:"web"`
}

const (
	targetGo         = backend.Go
	targetFullStack  = backend.FullStack
	targetTypeScript = backend.TypeScript
	dbNone           = "none"
)

func validateTarget(t string) error {
	_, err := backend.Resolve(t)
	return err
}

func (c *ProjectConfig) plan() backend.Plan {
	return backend.Lookup(c.Target)
}

func (c *ProjectConfig) language() sfarchv2.TargetLanguage {
	return c.plan().Language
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
type CodegenConfig = sfgo.CodegenConfig

// CustomTemplateConfig describes one user-defined template directory rendered during `sf generate`.
type CustomTemplateConfig = codegen.CustomTemplate

func applyConfigDefaults(cfg *ProjectConfig) {
	if cfg.Target == "" {
		cfg.Target = targetGo
	}
	if cfg.DB == "" {
		cfg.DB = "sqlite"
	}
	if cfg.Codegen.TemplateDir == "" {
		cfg.Codegen.TemplateDir = sfgo.DefaultTemplateDir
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

// LoadConfig accepts a configured project, a Go module or a directory of application protos.
func LoadConfig(projectDir string) (*ProjectConfig, error) {
	return loadConfigForTarget(projectDir, "")
}

func serverDB(db string) bool { return db == "postgres" || db == "mysql" }

func loadBuildConfig(dir, target, db string) (*ProjectConfig, error) {
	cfg, err := loadConfigForTarget(dir, target)
	if err != nil || db == "" {
		return cfg, err
	}
	if !serverDB(db) && db != "sqlite" {
		return nil, fmt.Errorf("unsupported db %q (choose sqlite, postgres or mysql)", db)
	}
	if !isSchemaOnlyDir(dir) {
		return nil, fmt.Errorf("--db requires a schema-only directory, built applications use their own sf.yaml")
	}
	if dirExists(filepath.Dir(cfg.migrationDir(dir))) && db != cfg.DB {
		return nil, fmt.Errorf("--db %s conflicts with existing %s SQL history", db, cfg.DB)
	}
	cfg.DB, cfg.dbOverride = db, true
	cfg.inferredNoDB = db == "sqlite" && cfg.plan().GoModule() && !dirExists(filepath.Dir(cfg.migrationDir(dir)))
	return cfg, nil
}

// Resolve the target before applying language-specific defaults and checks.
// Explicit deployment languages in Protobuf are unaffected. A materialized
// project always uses its own target and cannot be converted in place.
func loadConfigForTarget(projectDir, target string) (*ProjectConfig, error) {
	if err := validateTarget(target); err != nil {
		return nil, err
	}
	if target != "" && !isSchemaOnlyDir(projectDir) {
		return nil, fmt.Errorf("--target requires a schema-only directory, built applications use their own sf.yaml")
	}
	cfgPath := filepath.Join(projectDir, "sf.yaml")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read %s: %w", cfgPath, err)
		}
		if isProtoSource(projectDir) {
			cfg := protoSourceConfig(projectDir, target)
			cfg.sourceSQL, err = migration.SourceSQLDir(os.DirFS(projectDir), cfg.DB)
			return cfg, err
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
	if err := validateTarget(cfg.Target); err != nil {
		return nil, err
	}
	if target != "" && target != cfg.Target {
		cfg.Target = target
		cfg.targetOverride = true
	}
	if cfg.GoModule == "" && cfg.plan().GoModule() {
		return nil, fmt.Errorf("%s: go_module is required", cfgPath)
	}
	if cfg.DB != "" && cfg.DB != dbNone && cfg.DB != "sqlite" && !serverDB(cfg.DB) {
		return nil, fmt.Errorf("unsupported db %q", cfg.DB)
	}
	schemaOnly := isSchemaOnlyDir(projectDir)
	if schemaOnly {
		cfg.sourceSQL, err = migration.SourceSQLDir(os.DirFS(projectDir), cfg.DB)
		if err != nil {
			return nil, err
		}
	}
	if cfg.plan().GoModule() {
		sqlDir := filepath.Dir(cfg.migrationDir(projectDir))
		if schemaOnly && !dirExists(sqlDir) && (cfg.DB == "" || cfg.DB == "sqlite") {
			cfg.inferredNoDB = true
			if cfg.DB == "" {
				cfg.DB = dbNone
			}
		}
		if cfg.DB == dbNone && dirExists(sqlDir) {
			return nil, fmt.Errorf("%s: db: none conflicts with SQL directory %s", cfgPath, sqlDir)
		}
	}

	applyConfigDefaults(&cfg)
	if err := cfg.Codegen.ResolveTemplateDir(); err != nil {
		return nil, fmt.Errorf("%s: %w", cfgPath, err)
	}
	if dir := cfg.Codegen.BusinessDir; dir != "" {
		if err := sfgo.ValidateBusinessDir(dir); err != nil {
			return nil, fmt.Errorf("%s: %w", cfgPath, err)
		}
	}
	if err := codegen.ValidateCustomTemplates(cfg.Codegen.Custom); err != nil {
		return nil, fmt.Errorf("%s: %w", cfgPath, err)
	}
	if cfg.plan().TypeScript() && (!projectSubdir(cfg.Web.Dir) || !projectSubdir(cfg.Web.DistDir)) {
		return nil, fmt.Errorf("%s: web.dir and web.dist_dir must be project subdirectories", cfgPath)
	}
	return &cfg, nil
}

func projectSubdir(dir string) bool {
	return filepath.IsLocal(dir) && filepath.Clean(dir) != "."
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
	raw, err := os.ReadFile(filepath.Join(projectDir, "go.mod"))
	if err != nil {
		return "", err
	}
	if module := modfile.ModulePath(raw); module != "" {
		return module, nil
	}
	return "", fmt.Errorf("module directive not found in go.mod")
}
