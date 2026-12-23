package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

type ProjectConfig struct {
	Name       string            `yaml:"name"`
	GoModule   string            `yaml:"go_module"`
	Template   string            `yaml:"template"`
	DB         string            `yaml:"db"`
	Schema     SchemaConfig      `yaml:"schema"`
	Targets    TargetsConfig     `yaml:"targets"`
	Deploy     DeployConfig      `yaml:"deploy"`
	Templates  TemplateExtConfig `yaml:"templates"`
	Generators []CustomGenerator `yaml:"generators"`
}

type SchemaConfig struct {
	BufDir  string `yaml:"buf_dir"`
	DBDir   string `yaml:"db_dir"`
	DBFile  string `yaml:"db_file"`
	ArchDir string `yaml:"arch_dir"`
}

type TargetsConfig struct {
	Go     GoTarget     `yaml:"go"`
	TS     TSTarget     `yaml:"ts"`
	Portal PortalTarget `yaml:"portal"`
}

type GoTarget struct {
	ProtoOut  string `yaml:"proto_out"`
	SFOut     string `yaml:"sf_out"`
	BizDir    string `yaml:"biz_dir"`
	MapperDir string `yaml:"mapper_dir"`
}

type TSTarget struct {
	Enabled  *bool  `yaml:"enabled"`
	ProtoOut string `yaml:"proto_out"`
	SFOut    string `yaml:"sf_out"`
	SDKPkg   string `yaml:"sdk_pkg"`
	WebPkg   string `yaml:"web_pkg"`
}

type PortalTarget struct {
	Enabled    *bool  `yaml:"enabled"`
	OpenAPIOut string `yaml:"openapi_out"`
	LikeC4Out  string `yaml:"likec4_out"`
	PublicDir  string `yaml:"public_dir"`
	DocsDir    string `yaml:"docs_dir"`
	DocsPkg    string `yaml:"docs_pkg"`
}

type DeployConfig struct {
	Enabled     *bool  `yaml:"enabled"`
	OutDir      string `yaml:"out_dir"`
	Registry    string `yaml:"registry"`
	Namespace   string `yaml:"namespace"`
	BackendPort int    `yaml:"backend_port"`
	WebPort     int    `yaml:"web_port"`
	DocsPort    int    `yaml:"docs_port"`
	Replicas    int    `yaml:"replicas"`
	Host        string `yaml:"host"`
}

type TemplateExtConfig struct {
	OverrideDir string `yaml:"override_dir"`
}

type CustomGenerator struct {
	Name        string   `yaml:"name"`
	TemplateDir string   `yaml:"template_dir"`
	Out         string   `yaml:"out"`
	Command     []string `yaml:"command"`
}

func boolVal(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

func (c *ProjectConfig) isReviewWorker() bool {
	return c.Template == "review-worker" || c.Template == "go-review"
}

func (c *ProjectConfig) TSEnabled() bool {
	return boolVal(c.Targets.TS.Enabled, c.Template != "api-only")
}
func (c *ProjectConfig) PortalEnabled() bool {
	return boolVal(c.Targets.Portal.Enabled, c.Template != "api-only")
}
func (c *ProjectConfig) DeployEnabled() bool { return boolVal(c.Deploy.Enabled, true) }

func LoadConfig(projectDir string) (*ProjectConfig, error) {
	cfgPath := filepath.Join(projectDir, "sf.yaml")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", cfgPath, err)
	}
	var cfg ProjectConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", cfgPath, err)
	}
	if cfg.Name == "" {
		return nil, fmt.Errorf("%s: name is required", cfgPath)
	}
	if cfg.GoModule == "" {
		return nil, fmt.Errorf("%s: go_module is required", cfgPath)
	}
	applyDefaults(&cfg)
	return &cfg, nil
}

func applyDefaults(c *ProjectConfig) {
	if c.Template == "" {
		c.Template = "fullstack"
	}
	if c.DB == "" {
		c.DB = "sqlite"
	}
	if c.Schema.BufDir == "" {
		c.Schema.BufDir = "schema"
	}
	if c.Schema.DBDir == "" {
		c.Schema.DBDir = "schema/db"
	}
	if c.Schema.DBFile == "" {
		c.Schema.DBFile = "schema/db/schema.sql"
	}
	if c.Schema.ArchDir == "" {
		c.Schema.ArchDir = "schema/arch"
	}
	if c.Targets.Go.ProtoOut == "" {
		c.Targets.Go.ProtoOut = "gen/go/proto"
	}
	if c.Targets.Go.SFOut == "" {
		c.Targets.Go.SFOut = "gen/go/sf"
	}
	if c.Targets.Go.BizDir == "" {
		c.Targets.Go.BizDir = "backend/internal/biz"
	}
	if c.Targets.Go.MapperDir == "" {
		c.Targets.Go.MapperDir = "backend/internal/biz/mapper"
	}
	if c.Targets.TS.ProtoOut == "" {
		c.Targets.TS.ProtoOut = "gen/ts/proto"
	}
	if c.Targets.TS.SFOut == "" {
		c.Targets.TS.SFOut = "gen/ts/sf"
	}
	if c.Targets.TS.SDKPkg == "" {
		c.Targets.TS.SDKPkg = "@" + c.Name + "/sdk"
	}
	if c.Targets.TS.WebPkg == "" {
		c.Targets.TS.WebPkg = "@" + c.Name + "/web"
	}
	if c.Targets.Portal.OpenAPIOut == "" {
		c.Targets.Portal.OpenAPIOut = "gen/openapi"
	}
	if c.Targets.Portal.LikeC4Out == "" {
		c.Targets.Portal.LikeC4Out = "apps/docs/public/likec4"
	}
	if c.Targets.Portal.PublicDir == "" {
		c.Targets.Portal.PublicDir = "apps/docs/public"
	}
	if c.Targets.Portal.DocsDir == "" {
		c.Targets.Portal.DocsDir = "apps/docs/src/content/docs/generated"
	}
	if c.Targets.Portal.DocsPkg == "" {
		c.Targets.Portal.DocsPkg = "@" + c.Name + "/docs"
	}
	if c.Deploy.OutDir == "" {
		c.Deploy.OutDir = "gen/deploy"
	}
	if c.Deploy.Registry == "" {
		c.Deploy.Registry = "ghcr.io/" + c.Name
	}
	if c.Deploy.Namespace == "" {
		c.Deploy.Namespace = c.Name
	}
	if c.Deploy.BackendPort == 0 {
		c.Deploy.BackendPort = 8080
	}
	if c.Deploy.WebPort == 0 {
		c.Deploy.WebPort = 5173
	}
	if c.Deploy.DocsPort == 0 {
		c.Deploy.DocsPort = 4321
	}
	if c.Deploy.Replicas == 0 {
		c.Deploy.Replicas = 2
	}
	if c.Deploy.Host == "" {
		c.Deploy.Host = c.Name + ".local"
	}
	if c.Templates.OverrideDir == "" {
		c.Templates.OverrideDir = ".sf/templates"
	}
}
