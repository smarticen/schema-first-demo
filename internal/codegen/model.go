package codegen

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// ProjectModel is the parsed representation of all services under api/.
type ProjectModel struct {
	Bindings    *Bindings
	HasWebIndex bool
	HasWebDist  bool
	GoModule    string
	DB          string
	Services    []*ServiceModel
}

// ServiceModel represents one Protobuf service and its inferred CRUD resource metadata.
type ServiceModel struct {
	GoName            string // e.g., "ArticleService"
	FullName          string // e.g., "article.v1.ArticleService"
	Domain            string // from (sf.v1.service).domain
	Owner             string // from (sf.v1.service).owner
	Summary           string // from (sf.v1.service).summary
	DeploymentUnit    string // from (sf.v1.service).deployment_unit
	Internal          bool   // from (sf.v1.service).internal
	DependsOn         []string
	ServiceDeps       []*ServiceModel
	DBDeps            []string
	ExternalDeps      []string
	EmitsEvents       []string
	ConsumesEvents    []string
	Meta              map[string]string
	ScopeField        string // from (sf.v1.service).resource.scope_field
	VersionField      string // from (sf.v1.service).resource.version_field
	ListHasScopeField bool
	ScopeFieldGoName  string
	Resource          string // e.g., "Article"
	ResourcePlural    string // e.g., "Articles"
	Slug              string // e.g., "article"
	TableName         string // e.g., "articles"
	POType            string // e.g., "db.Article"
	PkgImportPath     string // e.g., "example.com/demo/api/article/v1"
	PkgAlias          string // e.g., "articlev1"
	ProtoDir          string // e.g., "article/v1"
	IsCRUD            bool
	HasSoftDelete     bool
	HasPolicy         bool
	NeedsTx           bool
	NeedsEventBus     bool
	StatusEnum        *EnumModel
	ResourceMsg       *MessageModel
	ListRespMsg       string // e.g., "ArticleSet"
	ListItemsField    string // e.g., "Articles"
	CreateMethod      *MethodModel
	GetMethod         *MethodModel
	ListMethod        *MethodModel
	UpdateMethod      *MethodModel
	DeleteMethod      *MethodModel
	CreateInField     string
	UpdateInField     string
	HasUpdateMask     bool
	IDFieldName       string
	Methods           []*MethodModel
	ErrorReasons      []ErrorReasonModel
}

// EnumModel describes a resource status enum.
type EnumModel struct {
	GoName        string
	UnspecifiedGo string
	ActiveGo      string
	DeletedGo     string
}

// MessageModel describes a CRUD resource message.
type MessageModel struct {
	GoName string
	Fields []*FieldModel
}

// FieldModel describes one field on a resource message.
type FieldModel struct {
	ProtoName   string
	GoName      string
	ColumnName  string
	SQLGoName   string
	SQLType     string
	Kind        protoreflect.Kind
	GoType      string
	AIPType     string
	AIPColKind  string
	IsID        bool
	IsCreatedAt bool
	IsUpdatedAt bool
	IsStatus    bool
	IsTimestamp bool
	IsBool      bool
	IsEnum      bool
	EnumGoName  string
	IsRepeated  bool
	IsList      bool
	IsOneof     bool
	IsMap       bool
	IsOptional  bool
	IsJSON      bool
	JSONKind    string // "", "string_slice", "string_map", "raw"
	MsgGoName   string
	IsSupported bool
	PII         bool
	Filterable  bool
	Sortable    bool
	Immutable   bool
	Unique      bool
	Index       bool
	Meta        map[string]string
}

// MethodFieldModel exposes request field details to custom templates.
type MethodFieldModel struct {
	ProtoName string
	GoName    string
	Type      string
	JSONType  string
	Comment   string
	Required  bool
}

// MethodModel describes a single RPC method and its decoded sf.v1/http options.
type MethodModel struct {
	ProtoName    string
	GoName       string
	Comment      string
	Input        *protogen.Message
	Output       *protogen.Message
	InputGoName  string
	OutputGoName string
	InputImport  string
	OutputImport string
	InputFields  []MethodFieldModel
	ClientStream bool
	ServerStream bool
	CRUDRole     string // "", "create", "get", "list", "update", "delete"
	HTTPMethod   string
	HTTPPath     string
	Auth         *AuthPolicy
	RateLimit    *RateLimitPolicy
	Cache        *CachePolicy
	Idempotent   bool
	AuditLog     bool
	TimeoutMS    uint32
	Transaction  string
	EmitsEvents  []string
	Meta         map[string]string
}

// AuthPolicy, RateLimitPolicy, and CachePolicy are the stable template-facing
// projections of sf.v1 options.
type AuthPolicy struct {
	Public      bool
	Permissions []string
	Roles       []string
	ScopeField  string
}

type RateLimitPolicy struct {
	RequestsPerMinute uint32
	Scope             string
}

type CachePolicy struct {
	TTLSeconds uint32
	KeyFields  []string
}

func projectAuthPolicy(in *sfopts.AuthPolicy) *AuthPolicy {
	if in == nil {
		return nil
	}
	return &AuthPolicy{
		Public:      in.Public,
		Permissions: append([]string(nil), in.Permissions...),
		Roles:       append([]string(nil), in.Roles...),
		ScopeField:  in.ScopeField,
	}
}

func projectRateLimitPolicy(in *sfopts.RateLimitPolicy) *RateLimitPolicy {
	if in == nil {
		return nil
	}
	return &RateLimitPolicy{RequestsPerMinute: in.RequestsPerMinute, Scope: in.Scope}
}

func projectCachePolicy(in *sfopts.CachePolicy) *CachePolicy {
	if in == nil {
		return nil
	}
	return &CachePolicy{TTLSeconds: in.TtlSeconds, KeyFields: append([]string(nil), in.KeyFields...)}
}

// ErrorReasonModel describes an error enum value in the same proto package.
type ErrorReasonModel struct {
	RawName    string
	HelperFunc string
	HTTPStatus uint32
	Message    string
	Retryable  bool
	I18nKey    string
}

// DomainFields returns supported non-system fields (excluding id, created_at, updated_at, status).
func (s *ServiceModel) DomainFields() []*FieldModel {
	if s.ResourceMsg == nil {
		return nil
	}
	var out []*FieldModel
	for _, f := range s.ResourceMsg.Fields {
		if f.IsID || f.IsCreatedAt || f.IsUpdatedAt || f.IsStatus || !f.IsSupported {
			continue
		}
		out = append(out, f)
	}
	return out
}

// MutableFields returns domain fields that are NOT marked immutable and NOT the optimistic-lock version column.
func (s *ServiceModel) MutableFields() []*FieldModel {
	var out []*FieldModel
	for _, f := range s.DomainFields() {
		if !f.Immutable && (s.VersionField == "" || f.ProtoName != s.VersionField) {
			out = append(out, f)
		}
	}
	return out
}

// HasJSONFields reports whether any domain field is stored as JSON.
func (s *ServiceModel) HasJSONFields() bool {
	for _, f := range s.DomainFields() {
		if f.IsJSON {
			return true
		}
	}
	return false
}

// HasOptionalFields reports whether any non-JSON, non-timestamp domain field uses proto3 optional.
func (s *ServiceModel) HasOptionalFields() bool {
	for _, f := range s.DomainFields() {
		if f.IsOptional && !f.IsTimestamp && !f.IsJSON {
			return true
		}
	}
	return false
}

// HasRawJSONFields reports whether any domain field uses json.RawMessage.
func (s *ServiceModel) HasRawJSONFields() bool {
	for _, f := range s.DomainFields() {
		if f.IsJSON && f.JSONKind == "raw" {
			return true
		}
	}
	return false
}

// RawGoType returns the protobuf Go type expression for a raw JSON field in package alias pkgAlias.
func (f *FieldModel) RawGoType(pkgAlias string) string {
	if f.IsList {
		if f.MsgGoName != "" {
			return "[]*" + pkgAlias + "." + f.MsgGoName
		}
		return "[]" + f.scalarProtoGoType()
	}
	if f.IsMap {
		return "json.RawMessage"
	}
	if f.MsgGoName != "" {
		return "*" + pkgAlias + "." + f.MsgGoName
	}
	return f.scalarProtoGoType()
}

func (f *FieldModel) scalarProtoGoType() string {
	switch f.Kind {
	case protoreflect.BoolKind:
		return "bool"
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return "int32"
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return "int64"
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "uint32"
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "uint64"
	case protoreflect.FloatKind:
		return "float32"
	case protoreflect.DoubleKind:
		return "float64"
	default:
		return "string"
	}
}

// ScopeColumn returns the SQL column name corresponding to ScopeField, or ScopeField itself.
func (s *ServiceModel) ScopeColumn() string {
	for _, f := range s.DomainFields() {
		if f.ProtoName == s.ScopeField || f.ColumnName == s.ScopeField {
			return f.ColumnName
		}
	}
	return s.ScopeField
}

// VersionFieldModel returns the FieldModel matching VersionField, if present.
func (s *ServiceModel) VersionFieldModel() *FieldModel {
	if s.VersionField == "" {
		return nil
	}
	for _, f := range s.DomainFields() {
		if f.ProtoName == s.VersionField || f.ColumnName == s.VersionField {
			return f
		}
	}
	return nil
}

// HasVersionLock reports whether optimistic locking is active on this CRUD service.
func (s *ServiceModel) HasVersionLock() bool {
	return s.VersionFieldModel() != nil
}

// FilterableFields returns allowed AIP filter fields.
// If any domain field explicitly sets filterable=true, only system fields (id/created_at/updated_at)
// plus explicitly filterable fields are included; otherwise all supported fields are included.
func (s *ServiceModel) FilterableFields() []*FieldModel {
	if s.ResourceMsg == nil {
		return nil
	}
	hasExplicit := false
	for _, f := range s.DomainFields() {
		if f.Filterable {
			hasExplicit = true
			break
		}
	}
	var out []*FieldModel
	for _, f := range s.ResourceMsg.Fields {
		if f.IsStatus || !f.IsSupported || f.IsJSON {
			continue
		}
		if hasExplicit && !f.IsID && !f.IsCreatedAt && !f.IsUpdatedAt && !f.Filterable {
			continue
		}
		out = append(out, f)
	}
	return out
}

// SortableFields returns allowed AIP order_by fields.
// If any field explicitly sets sortable=true, only system fields (id/created_at/updated_at)
// plus explicitly sortable fields are included; otherwise all filterable fields are included.
func (s *ServiceModel) SortableFields() []*FieldModel {
	if s.ResourceMsg == nil {
		return nil
	}
	hasExplicit := false
	for _, f := range s.DomainFields() {
		if f.Sortable {
			hasExplicit = true
			break
		}
	}
	if !hasExplicit {
		return s.FilterableFields()
	}
	var out []*FieldModel
	for _, f := range s.ResourceMsg.Fields {
		if f.IsStatus || !f.IsSupported || f.IsJSON {
			continue
		}
		if f.IsID || f.IsCreatedAt || f.IsUpdatedAt || f.Sortable {
			out = append(out, f)
		}
	}
	return out
}

// HasNotFoundReason reports whether Error<Resource>NotFound exists in ErrorReasons.
func (s *ServiceModel) HasNotFoundReason() bool {
	want := "Error" + s.Resource + "NotFound"
	for _, er := range s.ErrorReasons {
		if er.HelperFunc == want {
			return true
		}
	}
	return false
}

// HasInvalidArgReason reports whether Error<Resource>InvalidArgument exists in ErrorReasons.
func (s *ServiceModel) HasInvalidArgReason() bool {
	want := "Error" + s.Resource + "InvalidArgument"
	for _, er := range s.ErrorReasons {
		if er.HelperFunc == want {
			return true
		}
	}
	return false
}

// HasCustomMethods reports whether any non-CRUD RPC exists.
func (s *ServiceModel) HasCustomMethods() bool {
	for _, m := range s.Methods {
		if m.CRUDRole == "" {
			return true
		}
	}
	return false
}

// PublicServices returns all non-internal services exposed over HTTP/gRPC.
func (p *ProjectModel) PublicServices() []*ServiceModel {
	var out []*ServiceModel
	for _, s := range p.Services {
		if !s.Internal {
			out = append(out, s)
		}
	}
	return out
}

// RequestMessageModel identifies an RPC input message for Protovalidate precompilation.
type RequestMessageModel struct {
	PkgAlias string
	GoName   string
}

// RequestPackageModel identifies the Go package that owns public RPC request messages.
type RequestPackageModel struct {
	PkgAlias      string
	PkgImportPath string
}

// RequestPackages returns the distinct Go packages of public RPC request messages.
func (p *ProjectModel) RequestPackages() []RequestPackageModel {
	seen := map[string]bool{}
	var out []RequestPackageModel
	for _, s := range p.PublicServices() {
		if len(s.Methods) == 0 || seen[s.PkgAlias] {
			continue
		}
		seen[s.PkgAlias] = true
		out = append(out, RequestPackageModel{PkgAlias: s.PkgAlias, PkgImportPath: s.PkgImportPath})
	}
	return out
}

// RequestMessages returns the distinct request messages of every public RPC, in declaration order.
func (p *ProjectModel) RequestMessages() []RequestMessageModel {
	seen := map[string]bool{}
	var out []RequestMessageModel
	for _, s := range p.PublicServices() {
		for _, m := range s.Methods {
			key := s.PkgAlias + "." + m.InputGoName
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, RequestMessageModel{PkgAlias: s.PkgAlias, GoName: m.InputGoName})
		}
	}
	return out
}

// ParseDescriptors converts a FileDescriptorSet into a ProjectModel using protogen.
func ParseDescriptors(opts Options, fds *descriptorpb.FileDescriptorSet) (*ProjectModel, error) {
	var fileNames []string
	var mappings []string
	for _, f := range fds.File {
		name := f.GetName()
		if strings.HasPrefix(name, "google/") || strings.HasPrefix(name, "buf/") || strings.HasPrefix(name, "sf/") {
			continue
		}
		fileNames = append(fileNames, name)
		if f.GetOptions().GetGoPackage() == "" {
			dir := path.Dir(name)
			mappings = append(mappings, fmt.Sprintf("M%s=%s/api/%s;%s", name, opts.GoModule, dir, path.Base(dir)))
		}
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: fileNames,
		ProtoFile:      fds.File,
	}
	if len(mappings) > 0 {
		req.Parameter = proto.String(strings.Join(mappings, ","))
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		return nil, fmt.Errorf("protogen.New: %w", err)
	}
	return ParsePlugin(opts, gen)
}

// ParsePlugin builds a ProjectModel directly from an initialized protogen.Plugin.
// Shared between `codegen.Generate` and `sf _plugin template`.
func ParsePlugin(opts Options, gen *protogen.Plugin) (*ProjectModel, error) {
	errorsByPkg := map[protogen.GoImportPath][]ErrorReasonModel{}
	enumsByPkg := map[protogen.GoImportPath]map[string]*protogen.Enum{}

	for _, f := range gen.Files {
		if !f.Generate {
			continue
		}
		if enumsByPkg[f.GoImportPath] == nil {
			enumsByPkg[f.GoImportPath] = map[string]*protogen.Enum{}
		}
		for _, e := range f.Enums {
			enumsByPkg[f.GoImportPath][string(e.Desc.Name())] = e
			en := string(e.Desc.Name())
			if strings.HasSuffix(en, "ErrorReason") || strings.HasSuffix(en, "ErrorCode") || strings.HasSuffix(f.Desc.Path(), "_reason.proto") {
				for _, v := range e.Values {
					vn := string(v.Desc.Name())
					if strings.HasSuffix(vn, "_UNSPECIFIED") || v.Desc.Number() == 0 {
						continue
					}
					er := ErrorReasonModel{
						RawName:    vn,
						HelperFunc: "Error" + toPascal(vn),
					}
					if code, ok := sfopts.EffectiveErrorStatus(e.Desc, v.Desc); ok {
						er.HTTPStatus = code
					}
					if eo, ok := sfopts.GetErrorOptions(v.Desc); ok {
						er.Message = eo.Message
						er.Retryable = eo.Retryable
						er.I18nKey = eo.I18NKey
					}
					errorsByPkg[f.GoImportPath] = append(errorsByPkg[f.GoImportPath], er)
				}
			}
		}
	}

	var services []*ServiceModel
	for _, f := range gen.Files {
		if !f.Generate {
			continue
		}
		for _, svc := range f.Services {
			so, _ := sfopts.GetServiceOptions(svc.Desc)
			resource := strings.TrimSuffix(svc.GoName, "Service")
			if resource == "" {
				resource = svc.GoName
			}
			if so != nil && so.Resource != nil && so.Resource.Name != "" {
				resource = so.Resource.Name
			}
			slug := toSnake(resource)
			plural := pluralize(resource)
			table := toSnake(plural)
			if so != nil && so.Resource != nil && so.Resource.Table != "" {
				table = so.Resource.Table
			}
			alias := strings.ReplaceAll(slug, "_", "") + "v1"
			poType := "db." + toPascal(singularizeTable(table))
			if strings.EqualFold(table, toSnake(pluralize(resource))) {
				poType = "db." + resource
			}

			sm := &ServiceModel{
				GoName:         svc.GoName,
				FullName:       string(svc.Desc.FullName()),
				Resource:       resource,
				ResourcePlural: plural,
				Slug:           slug,
				TableName:      table,
				POType:         poType,
				PkgImportPath:  string(f.GoImportPath),
				PkgAlias:       alias,
				ProtoDir:       path.Dir(f.Desc.Path()),
				IDFieldName:    "Id",
				ErrorReasons:   errorsByPkg[f.GoImportPath],
			}
			if so != nil {
				sm.Domain = so.Domain
				sm.Owner = so.Owner
				sm.Summary = so.Summary
				sm.DeploymentUnit = so.DeploymentUnit
				sm.Internal = so.Internal
				sm.DependsOn = append([]string(nil), so.DependsOn...)
				sm.ConsumesEvents = append([]string(nil), so.ConsumesEvents...)
				sm.Meta = so.Meta
				if len(so.ConsumesEvents) > 0 {
					sm.NeedsEventBus = true
				}
				if so.Resource != nil {
					sm.ScopeField = so.Resource.ScopeField
					sm.VersionField = so.Resource.VersionField
				}
			}
			if sm.DeploymentUnit == "" {
				sm.DeploymentUnit = "monolith"
			}
			emittedSet := map[string]bool{}

			for _, m := range svc.Methods {
				mm := &MethodModel{
					ProtoName: string(m.Desc.Name()), GoName: m.GoName,
					Comment: strings.Join(strings.Fields(string(m.Comments.Leading)), " "),
					Input:   m.Input, Output: m.Output, InputGoName: m.Input.GoIdent.GoName,
					OutputGoName: m.Output.GoIdent.GoName,
					InputImport:  string(m.Input.GoIdent.GoImportPath),
					OutputImport: string(m.Output.GoIdent.GoImportPath),
					InputFields:  buildMethodFields(m.Input),
					ClientStream: m.Desc.IsStreamingClient(),
					ServerStream: m.Desc.IsStreamingServer(),
				}
				if hr, ok := sfopts.GetHTTPRule(m.Desc); ok {
					mm.HTTPMethod = hr.Method
					mm.HTTPPath = hr.Path
				}
				if mo, ok := sfopts.GetMethodOptions(m.Desc); ok {
					sm.HasPolicy = true
					mm.Auth = projectAuthPolicy(mo.Auth)
					mm.RateLimit = projectRateLimitPolicy(mo.RateLimit)
					mm.Cache = projectCachePolicy(mo.Cache)
					mm.Idempotent = mo.Idempotent
					mm.AuditLog = mo.AuditLog
					mm.TimeoutMS = mo.TimeoutMs
					mm.Transaction = mo.Transaction
					mm.Meta = mo.Meta
					if mo.Transaction != "" {
						sm.NeedsTx = true
					}
					mm.EmitsEvents = append([]string(nil), mo.EmitsEvents...)
					for _, ev := range mo.EmitsEvents {
						sm.NeedsEventBus = true
						if !emittedSet[ev] {
							emittedSet[ev] = true
							sm.EmitsEvents = append(sm.EmitsEvents, ev)
						}
					}
				}
				if !mm.ClientStream && !mm.ServerStream {
					switch m.GoName {
					case "Create" + resource:
						mm.CRUDRole = "create"
						sm.CreateMethod = mm
						sm.ResourceMsg = buildMessageModel(m.Output)
						for _, fld := range m.Input.Fields {
							if fld.Message != nil && fld.Message.GoIdent.GoName == resource {
								sm.CreateInField = fld.GoName
							}
						}
					case "Get" + resource:
						mm.CRUDRole = "get"
						sm.GetMethod = mm
						for _, fld := range m.Input.Fields {
							if strings.EqualFold(string(fld.Desc.Name()), "id") {
								sm.IDFieldName = fld.GoName
							}
						}
					case "List" + plural:
						mm.CRUDRole = "list"
						sm.ListMethod = mm
						sm.ListRespMsg = m.Output.GoIdent.GoName
						for _, fld := range m.Output.Fields {
							if fld.Desc.IsList() && fld.Message != nil && fld.Message.GoIdent.GoName == resource {
								sm.ListItemsField = fld.GoName
							}
						}
						if sm.ScopeField != "" {
							for _, fld := range m.Input.Fields {
								if string(fld.Desc.Name()) == sm.ScopeField {
									sm.ListHasScopeField = true
									sm.ScopeFieldGoName = fld.GoName
								}
							}
						}
					case "Update" + resource:
						mm.CRUDRole = "update"
						sm.UpdateMethod = mm
						for _, fld := range m.Input.Fields {
							if fld.Message != nil && fld.Message.GoIdent.GoName == resource {
								sm.UpdateInField = fld.GoName
							}
							if fld.Message != nil && string(fld.Message.Desc.FullName()) == "google.protobuf.FieldMask" {
								sm.HasUpdateMask = true
							}
						}
					case "Delete" + resource:
						mm.CRUDRole = "delete"
						sm.DeleteMethod = mm
					}
				}
				sm.Methods = append(sm.Methods, mm)
			}

			if sm.CreateMethod != nil && sm.GetMethod != nil && sm.ListMethod != nil && sm.UpdateMethod != nil && sm.DeleteMethod != nil && sm.ResourceMsg != nil && sm.ListItemsField != "" {
				sm.IsCRUD = true
				if e := enumsByPkg[f.GoImportPath][resource+"Status"]; e != nil {
					if em := buildStatusEnum(e); em != nil {
						sm.StatusEnum = em
						sm.HasSoftDelete = true
					}
				}
			}
			services = append(services, sm)
		}
	}

	sort.Slice(services, func(i, j int) bool { return services[i].Slug < services[j].Slug })

	// Resolve depends_on into ServiceDeps, DBDeps, ExternalDeps and sort topologically.
	byFull := map[string]*ServiceModel{}
	for _, s := range services {
		byFull[s.FullName] = s
	}
	for _, s := range services {
		for _, dep := range s.DependsOn {
			switch {
			case strings.HasPrefix(dep, "db:"):
				s.DBDeps = append(s.DBDeps, strings.TrimPrefix(dep, "db:"))
			case strings.HasPrefix(dep, "cache:"), strings.HasPrefix(dep, "mq:"), strings.HasPrefix(dep, "ext:"):
				s.ExternalDeps = append(s.ExternalDeps, dep)
			default:
				if target, ok := byFull[dep]; ok && target != s {
					s.ServiceDeps = append(s.ServiceDeps, target)
				}
			}
		}
		sort.Slice(s.ServiceDeps, func(i, j int) bool { return s.ServiceDeps[i].Slug < s.ServiceDeps[j].Slug })
	}

	var ordered []*ServiceModel
	state := map[string]int{} // 0 unvisited, 1 visiting, 2 done
	var visit func(s *ServiceModel)
	visit = func(s *ServiceModel) {
		if state[s.FullName] != 0 {
			return
		}
		state[s.FullName] = 1
		for _, dep := range s.ServiceDeps {
			visit(dep)
		}
		state[s.FullName] = 2
		ordered = append(ordered, s)
	}
	for _, s := range services {
		visit(s)
	}

	return &ProjectModel{
		GoModule: opts.GoModule,
		DB:       opts.DB,
		Services: ordered,
	}, nil
}

func buildMethodFields(m *protogen.Message) []MethodFieldModel {
	if m == nil {
		return nil
	}
	out := make([]MethodFieldModel, 0, len(m.Fields))
	for _, f := range m.Fields {
		typ := f.Desc.Kind().String()
		jsonTyp := "string"
		switch f.Desc.Kind() {
		case protoreflect.BoolKind:
			jsonTyp = "boolean"
		case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
			protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
			protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
			jsonTyp = "integer"
		case protoreflect.FloatKind, protoreflect.DoubleKind:
			jsonTyp = "number"
		case protoreflect.MessageKind, protoreflect.GroupKind:
			typ = string(f.Desc.Message().Name())
			jsonTyp = "object"
		case protoreflect.EnumKind:
			typ = string(f.Desc.Enum().Name())
			jsonTyp = "string"
		}
		if f.Desc.IsMap() {
			jsonTyp = "object"
			typ = "map"
		} else if f.Desc.IsList() {
			jsonTyp = "array"
			typ = "repeated " + typ
		}
		out = append(out, MethodFieldModel{
			ProtoName: string(f.Desc.Name()),
			GoName:    f.GoName,
			Type:      typ,
			JSONType:  jsonTyp,
			Comment:   strings.Join(strings.Fields(string(f.Comments.Leading)), " "),
		})
	}
	return out
}

func buildStatusEnum(e *protogen.Enum) *EnumModel {
	em := &EnumModel{GoName: e.GoIdent.GoName}
	for _, v := range e.Values {
		n := string(v.Desc.Name())
		switch {
		case strings.HasSuffix(n, "_UNSPECIFIED"):
			em.UnspecifiedGo = v.GoIdent.GoName
		case strings.HasSuffix(n, "_ACTIVE"):
			em.ActiveGo = v.GoIdent.GoName
		case strings.HasSuffix(n, "_DELETED"):
			em.DeletedGo = v.GoIdent.GoName
		}
	}
	if em.ActiveGo == "" || em.DeletedGo == "" {
		return nil
	}
	return em
}

func buildMessageModel(m *protogen.Message) *MessageModel {
	mm := &MessageModel{GoName: m.GoIdent.GoName}
	for _, f := range m.Fields {
		if realChoice(f) {
			if f != f.Oneof.Fields[0] {
				continue
			}
			name := string(f.Oneof.Desc.Name())
			mm.Fields = append(mm.Fields, &FieldModel{ProtoName: name, GoName: f.Oneof.GoName, ColumnName: name, SQLGoName: sqlcGoName(name), IsSupported: true, IsOneof: true, IsJSON: true, JSONKind: "raw", GoType: "json.RawMessage"})
			continue
		}
		pn := string(f.Desc.Name())
		fm := &FieldModel{
			ProtoName:   pn,
			GoName:      f.GoName,
			ColumnName:  pn,
			Kind:        f.Desc.Kind(),
			IsID:        pn == "id",
			IsCreatedAt: pn == "created_at",
			IsUpdatedAt: pn == "updated_at",
			IsStatus:    pn == "status" && f.Enum != nil,
			IsList:      f.Desc.IsList(),
			IsMap:       f.Desc.IsMap(),
			IsRepeated:  f.Desc.IsList() || f.Desc.IsMap(),
			IsOptional:  f.Desc.HasOptionalKeyword(),
			IsSupported: true,
		}
		if f.Message != nil && !fm.IsMap {
			fm.MsgGoName = f.Message.GoIdent.GoName
		}
		explicitJSON := false
		if fo, ok := sfopts.GetFieldOptions(f.Desc); ok {
			fm.PII = fo.Pii
			fm.Filterable = fo.Filterable
			fm.Sortable = fo.Sortable
			fm.Immutable = fo.Immutable
			fm.Unique = fo.Unique
			fm.Index = fo.Index
			fm.Meta = fo.Meta
			explicitJSON = fo.Json
			if fo.Column != "" {
				fm.ColumnName = fo.Column
			}
			fm.SQLType = fo.SqlType
		}
		fm.SQLGoName = sqlcGoName(fm.ColumnName)
		switch {
		case fm.IsList && f.Desc.Kind() == protoreflect.StringKind:
			fm.IsJSON = true
			fm.JSONKind = "string_slice"
			fm.GoType = "[]string"
		case fm.IsMap && f.Desc.MapKey().Kind() == protoreflect.StringKind && f.Desc.MapValue().Kind() == protoreflect.StringKind:
			fm.IsJSON = true
			fm.JSONKind = "string_map"
			fm.GoType = "map[string]string"
		case fm.IsRepeated || explicitJSON:
			fm.IsJSON = true
			fm.JSONKind = "raw"
			fm.GoType = "json.RawMessage"
		case f.Message != nil:
			if string(f.Message.Desc.FullName()) == "google.protobuf.Timestamp" {
				fm.IsTimestamp = true
				fm.GoType = "time.Time"
				fm.AIPType = "filtering.TypeTimestamp"
				fm.AIPColKind = "aipColTimestamp"
			} else {
				fm.IsJSON = true
				fm.JSONKind = "raw"
				fm.GoType = "json.RawMessage"
			}
		case f.Enum != nil:
			fm.IsEnum = true
			fm.EnumGoName = f.Enum.GoIdent.GoName
			fm.GoType = "int32"
			fm.AIPType = "filtering.TypeInt"
			fm.AIPColKind = "aipColInt"
		default:
			switch f.Desc.Kind() {
			case protoreflect.StringKind:
				fm.GoType = "string"
				fm.AIPType = "filtering.TypeString"
				fm.AIPColKind = "aipColString"
			case protoreflect.BoolKind:
				fm.IsBool = true
				fm.GoType = "bool"
				fm.AIPType = "filtering.TypeBool"
				fm.AIPColKind = "aipColBool"
			case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
				fm.GoType = "int32"
				fm.AIPType = "filtering.TypeInt"
				fm.AIPColKind = "aipColInt"
			case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
				fm.GoType = "int64"
				fm.AIPType = "filtering.TypeInt"
				fm.AIPColKind = "aipColInt"
			case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
				fm.GoType = "uint32"
				fm.AIPType = "filtering.TypeInt"
				fm.AIPColKind = "aipColInt"
			case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
				fm.GoType = "uint64"
				fm.AIPType = "filtering.TypeInt"
				fm.AIPColKind = "aipColInt"
			case protoreflect.FloatKind:
				fm.GoType = "float32"
				fm.AIPType = "filtering.TypeFloat"
				fm.AIPColKind = "aipColFloat"
			case protoreflect.DoubleKind:
				fm.GoType = "float64"
				fm.AIPType = "filtering.TypeFloat"
				fm.AIPColKind = "aipColFloat"
			default:
				fm.IsSupported = false
			}
		}
		mm.Fields = append(mm.Fields, fm)
	}
	return mm
}

func toSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			prev := s[i-1]
			if prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9' {
				b.WriteByte('_')
			} else if i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z' {
				b.WriteByte('_')
			}
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

func toPascal(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == '.' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		if len(p) > 1 {
			b.WriteString(strings.ToLower(p[1:]))
		}
	}
	return b.String()
}

// sqlcGoName mirrors sqlc v1.31.1 default struct field naming (initialisms: ["id"]).
func sqlcGoName(col string) string {
	parts := strings.FieldsFunc(col, func(r rune) bool { return r == '_' || r == '-' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		if strings.EqualFold(p, "id") {
			b.WriteString("ID")
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		if len(p) > 1 {
			b.WriteString(strings.ToLower(p[1:]))
		}
	}
	return b.String()
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func upperSnake(s string) string {
	return strings.ToUpper(s)
}

func pluralize(s string) string {
	if s == "" {
		return s
	}
	lower := strings.ToLower(s)
	if strings.HasSuffix(lower, "y") && len(s) > 1 {
		prev := lower[len(lower)-2]
		if prev != 'a' && prev != 'e' && prev != 'i' && prev != 'o' && prev != 'u' {
			return s[:len(s)-1] + "ies"
		}
	}
	if strings.HasSuffix(lower, "s") || strings.HasSuffix(lower, "x") || strings.HasSuffix(lower, "z") || strings.HasSuffix(lower, "ch") || strings.HasSuffix(lower, "sh") {
		return s + "es"
	}
	return s + "s"
}

// HasHTTPRoutes follows protoc-gen-go-http's default omitempty behavior.
func (s *ServiceModel) HasHTTPRoutes() bool {
	for _, method := range s.Methods {
		if method.HTTPPath != "" {
			return true
		}
	}
	return false
}
func (s *ServiceModel) HasClientStream() bool {
	for _, method := range s.Methods {
		if method.ClientStream {
			return true
		}
	}
	return false
}
