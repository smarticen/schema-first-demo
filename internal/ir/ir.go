// Package ir defines the normalized Schema Intermediate Representation (IR)
// shared between protoc plugins, deployment artifact generators, documentation
// generators, and user-defined custom template generators.
package ir

// SchemaIR is the complete project-level intermediate representation written to gen/ir/schema-ir.json.
type SchemaIR struct {
	Project      ProjectIR       `json:"project"`
	Deploy       DeployIR        `json:"deploy"`
	Targets      TargetsIR       `json:"targets"`
	Modules      []ServiceIR     `json:"modules,omitempty"`
	Services     []ServiceIR     `json:"services"`
	ConfigFields []ConfigFieldIR `json:"config_fields"`
	Errors       []ErrorIR       `json:"errors"`
	Events       []EventIR       `json:"events"`
	PIIFields    []PIIFieldIR    `json:"pii_fields"`
	Tables       []TableIR       `json:"tables"`
	Relations    []RelationIR    `json:"relations"`
}

// ProtoIR is the subset emitted directly by `sf _plugin docs` to gen/ir/proto-ir.json.
type ProtoIR struct {
	Modules      []ServiceIR     `json:"modules,omitempty"`
	Services     []ServiceIR     `json:"services"`
	ConfigFields []ConfigFieldIR `json:"config_fields"`
	Errors       []ErrorIR       `json:"errors"`
	Events       []EventIR       `json:"events"`
	PIIFields    []PIIFieldIR    `json:"pii_fields"`
}

type ProjectIR struct {
	Name     string `json:"name"`
	GoModule string `json:"go_module"`
	DB       string `json:"db"`
	Template string `json:"template"`
}

type DeployIR struct {
	Enabled     bool   `json:"enabled"`
	OutDir      string `json:"out_dir"`
	Registry    string `json:"registry"`
	Namespace   string `json:"namespace"`
	BackendPort int    `json:"backend_port"`
	WebPort     int    `json:"web_port"`
	DocsPort    int    `json:"docs_port"`
	Replicas    int    `json:"replicas"`
	ImageTag    string `json:"image_tag"`
	Host        string `json:"host"`
}

type TargetsIR struct {
	TSEnabled     bool   `json:"ts_enabled"`
	PortalEnabled bool   `json:"portal_enabled"`
	SDKPkg        string `json:"sdk_pkg"`
	WebPkg        string `json:"web_pkg"`
	DocsPkg       string `json:"docs_pkg"`
}

type ServiceIR struct {
	DependsOn      []string   `json:"depends_on,omitempty"`
	Name           string     `json:"name"`
	FullName       string     `json:"full_name"`
	Domain         string     `json:"domain"`
	Summary        string     `json:"summary"`
	DeploymentUnit string     `json:"deployment_unit"`
	Methods        []MethodIR `json:"methods"`
}

type MethodIR struct {
	Name         string   `json:"name"`
	HTTPMethod   string   `json:"http_method"`
	HTTPPath     string   `json:"http_path"`
	Public       bool     `json:"public"`
	Permissions  []string `json:"permissions,omitempty"`
	CacheTTL     int      `json:"cache_ttl,omitempty"`
	RateLimitRPM int      `json:"rate_limit_rpm,omitempty"`
	Idempotent   bool     `json:"idempotent,omitempty"`
	AuditLog     bool     `json:"audit_log,omitempty"`
	EmitsEvents  []string `json:"emits_events,omitempty"`
}

type ConfigFieldIR struct {
	Message    string `json:"message"`
	Field      string `json:"field"`
	EnvKey     string `json:"env_key"`
	Type       string `json:"type"`
	Validation string `json:"validation"`
	Comment    string `json:"comment"`
	Secret     bool   `json:"secret"`
}

type ErrorIR struct {
	Code           string `json:"code"`
	HTTPStatus     int    `json:"http_status"`
	ConnectCode    string `json:"connect_code"`
	Retryable      bool   `json:"retryable"`
	I18nKey        string `json:"i18n_key"`
	DefaultMessage string `json:"default_message"`
}

type EventIR struct {
	Event       string `json:"event"`
	ProducerRPC string `json:"producer_rpc"`
}

type PIIFieldIR struct {
	ProtoField string `json:"proto_field"`
	DBRef      string `json:"db_ref"`
}

type TableIR struct {
	Name        string `json:"name"`
	ColumnCount int    `json:"column_count"`
	Comment     string `json:"comment,omitempty"`
}

type RelationIR struct {
	Table         string   `json:"table"`
	Columns       []string `json:"columns"`
	ParentTable   string   `json:"parent_table"`
	ParentColumns []string `json:"parent_columns"`
}
