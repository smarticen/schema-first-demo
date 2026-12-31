package codegen

import (
	"fmt"
	"go/token"
	"maps"
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/sfopts"

	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// ProjectModel is the parsed representation of all services under api/.
type ProjectModel struct {
	components  bool
	dataCodec   func() (*dataCodec, error)
	effectFiles map[string]*protogen.File
	// Bound only while rendering, so fixture templates share a single graph.
	renderTables          map[string]*ResourceSpec
	PipelineWarnings      []string
	Connect               bool
	GoOnly                bool
	RemoteRPCs            []*archir.Channel
	Bindings              *Bindings
	HasWebIndex           bool
	HasWebDist            bool
	GoModule              string
	DB                    string
	Arch                  *archir.Architecture
	Operations            []archir.Operation
	Services              []*ServiceModel
	LocalPipelines        []GoPipeline
	LocalDispatches       []PipelineDispatch
	LocalActors           []ActorBinding
	LocalWriters          []GoWriter
	LocalSubscribers      []GoSubscriber
	LocalPollers          []*ServiceModel
	LocalStages           []GoStage
	PipelineImports       []RequestPackageModel
	PipelineFieldBehavior bool
	Data                  any
	Queries               map[string]SQLCQuery
}

// ServiceModel represents one Protobuf service and its inferred CRUD resource metadata.
type ServiceModel struct {
	GoName            string // e.g., "ArticleService"
	FullName          string // e.g., "article.v1.ArticleService"
	Domain            string // from (sf.arch.v2.cell).domain
	Owner             string // from (sf.arch.v2.cell).owner
	Summary           string // from (sf.arch.v2.cell).summary
	DeploymentUnit    string // from (sf.arch.v2.cell).deployment.unit
	Internal          bool   // from (sf.arch.v2.cell).internal
	DependsOn         []string
	ServiceDeps       []*ServiceModel
	DBDeps            []string
	ExternalDeps      []string
	EmitsEvents       []string
	ConsumesEvents    []string
	Meta              map[string]string
	ScopeField        string // from (sf.arch.v2.cell).state.scope_field
	VersionField      string // from (sf.arch.v2.cell).state.version_field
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
	Cell              *archir.Cell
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
	GoName          string
	Fields          []*FieldModel
	HasOutputOnly   bool
	HasAIPImmutable bool
}

// FieldModel describes one field on a resource message.
type FieldModel struct {
	ProtoName    string
	GoName       string
	ColumnName   string
	SQLGoName    string
	SQLType      string
	Kind         protoreflect.Kind
	GoType       string
	AIPType      string
	AIPColKind   string
	IsID         bool
	IsCreatedAt  bool
	IsUpdatedAt  bool
	IsStatus     bool
	IsTimestamp  bool
	IsBool       bool
	IsEnum       bool
	EnumGoName   string
	IsRepeated   bool
	IsList       bool
	IsOneof      bool
	IsMap        bool
	IsOptional   bool
	IsJSON       bool
	JSONKind     string // "", "string_slice", "string_map", "raw"
	MsgGoName    string
	IsSupported  bool
	PII          bool
	Filterable   bool
	Sortable     bool
	Immutable    bool
	AIPImmutable bool
	OutputOnly   bool
	Unique       bool
	Index        bool
	Meta         map[string]string
}

// MethodFieldModel exposes request field details to custom templates.
type MethodFieldModel struct {
	Facts     sfopts.FieldFacts
	ProtoName string
	GoName    string
	Type      string
	JSONType  string
	Comment   string
	Required  bool
}

// MethodModel describes a single RPC method and its decoded sf.arch.v2/http options.
type MethodModel struct {
	Composition  *archir.QueryPlan
	ProtoName    string
	GoName       string
	Comment      string
	Input        *protogen.Message
	Output       *protogen.Message
	InputGoName  string
	OutputGoName string
	InputImport  string
	InputAlias   string
	OutputAlias  string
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
// projections of sf.arch.v2 options.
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

func projectAuthPolicy(in *sfarchv2.AuthPolicySpec) *AuthPolicy {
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

func projectRateLimitPolicy(in *sfarchv2.RateLimitPolicySpec) *RateLimitPolicy {
	if in == nil {
		return nil
	}
	return &RateLimitPolicy{RequestsPerMinute: in.RequestsPerMinute, Scope: in.Scope}
}

func projectCachePolicy(in *sfarchv2.CachePolicySpec) *CachePolicy {
	if in == nil {
		return nil
	}
	return &CachePolicy{TTLSeconds: in.TtlSeconds, KeyFields: append([]string(nil), in.KeyFields...)}
}

// ErrorReasonModel describes a constructor available in the same Go package.
type ErrorReasonModel struct {
	Official   bool // Constructor supplied by protoc-gen-go-errors.
	RawName    string
	HelperFunc string
	HTTPStatus uint32
	GRPCCode   uint32
	FaultClass int32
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

// StorageUpdateFields includes values derived by the application after a
// masked update has merged client changes with the stored record. Unmasked
// updates pass through the request and must preserve server-owned values.
func (s *ServiceModel) StorageUpdateFields() []*FieldModel {
	return slices.DeleteFunc(s.DomainFields(), func(f *FieldModel) bool {
		version := s.VersionField != "" && f.ProtoName == s.VersionField
		return f.Immutable || version || (f.OutputOnly && !s.HasUpdateMask)
	})
}

// MutableFields is the set a client may change, including via a wildcard mask.
func (s *ServiceModel) MutableFields() []*FieldModel {
	return slices.DeleteFunc(s.StorageUpdateFields(), func(f *FieldModel) bool {
		return f.OutputOnly
	})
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

// ResourceError looks up the error constructor available for this resource.
func (s *ServiceModel) ResourceError(suffix string) *ErrorReasonModel {
	want := "Error" + s.Resource + suffix
	for i := range s.ErrorReasons {
		if s.ErrorReasons[i].HelperFunc == want {
			return &s.ErrorReasons[i]
		}
	}
	return nil
}

// HasNotFoundReason reports whether Error<Resource>NotFound exists in ErrorReasons.
func (s *ServiceModel) HasNotFoundReason() bool {
	return s.ResourceError("NotFound") != nil
}

// HasInvalidArgReason reports whether Error<Resource>InvalidArgument exists in ErrorReasons.
func (s *ServiceModel) HasInvalidArgReason() bool {
	return s.ResourceError("InvalidArgument") != nil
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

// HasConnectRoutes limits the web transport to unary and server streaming methods.
func (p *ProjectModel) HasConnectRoutes() bool {
	if p.Connect {
		for _, svc := range p.PublicServices() {
			for _, m := range svc.Methods {
				if !m.ClientStream {
					return true
				}
			}
		}
	}
	return false
}

// RequestMessageModel identifies an RPC input message for Protovalidate precompilation.
type RequestMessageModel struct {
	PkgAlias      string
	GoName        string
	ResourceField string
}

// RequestPackageModel identifies the Go package that owns public RPC request messages.
type RequestPackageModel struct {
	PkgAlias      string
	PkgImportPath string
}

// RequestPackages returns the distinct Go packages of public RPC request messages.
func (p *ProjectModel) RequestPackages() []RequestPackageModel {
	var out []RequestPackageModel
	for _, s := range p.PublicServices() {
		for _, m := range s.Methods {
			out = append(out, RequestPackageModel{m.InputAlias, m.InputImport})
		}
	}
	return uniquePackages(out)
}

// RequestMessages returns the distinct request messages of every public RPC, in declaration order.
func (p *ProjectModel) RequestMessages() []RequestMessageModel {
	seen := map[string]bool{}
	var out []RequestMessageModel
	for _, s := range p.PublicServices() {
		for _, m := range s.Methods {
			key := m.InputAlias + "." + m.InputGoName
			if seen[key] {
				continue
			}
			seen[key] = true
			req := RequestMessageModel{PkgAlias: m.InputAlias, GoName: m.InputGoName}
			if m.Input != nil {
				req.ResourceField = MaskedResource(m.Input.Desc)
			}
			out = append(out, req)
		}
	}
	return out
}

// SingleWriterCells returns services/cells declaring CONCURRENCY_MODEL_SINGLE_WRITER.
func (p *ProjectModel) SingleWriterCells() []*ServiceModel {
	var out []*ServiceModel
	for _, s := range p.Services {
		if s.Cell != nil && s.Cell.Concurrency.Model == sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER {
			out = append(out, s)
		}
	}
	return out
}

// ShardedCells returns services/cells declaring CONCURRENCY_MODEL_PARTITIONED_SHARDED.
func (p *ProjectModel) ShardedCells() []*ServiceModel {
	var out []*ServiceModel
	for _, s := range p.Services {
		if s.Cell != nil && s.Cell.Concurrency.Model == sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED {
			out = append(out, s)
		}
	}
	return out
}

// PipelineCells returns services/cells declaring CONCURRENCY_MODEL_DATAFLOW_PIPELINE.
// UnboundPipelineCells retain generic adapters for custom composition.
// A typed standalone worker has a single schema-bound entry point.
func (p *ProjectModel) UnboundPipelineCells() []*ServiceModel {
	typed := map[*ServiceModel]bool{}
	for _, op := range p.LocalStages {
		typed[op.Service] = true
	}
	var out []*ServiceModel
	for _, s := range p.PipelineCells() {
		if !typed[s] {
			out = append(out, s)
		}
	}
	return out
}

func (p *ProjectModel) PipelineCells() []*ServiceModel {
	var out []*ServiceModel
	for _, s := range p.Services {
		if s.Cell != nil && s.Cell.Concurrency.Model == sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE {
			out = append(out, s)
		}
	}
	return out
}

// CRDTCells returns services/cells declaring CONCURRENCY_MODEL_CRDT_CONCURRENT.
func (p *ProjectModel) CRDTCells() []*ServiceModel {
	var out []*ServiceModel
	for _, s := range p.Services {
		if s.Cell != nil && s.Cell.Concurrency.Model == sfarchv2.ConcurrencyModel_CONCURRENCY_MODEL_CRDT_CONCURRENT {
			out = append(out, s)
		}
	}
	return out
}

// RingBufferChannels returns channels configured with a bounded SPSC/MPSC lock-free ring buffer.
func (p *ProjectModel) RingBufferChannels() []*archir.Channel {
	if p.Arch == nil {
		return nil
	}
	var out []*archir.Channel
	for _, ch := range p.Arch.Channels {
		if ch.Backpressure.IsRingBuffer() && (!p.GoOnly || p.Arch.IsLocalChannel(ch, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)) {
			out = append(out, ch)
		}
	}
	return out
}

// NeedsActors reports whether generated code needs github.com/asynkron/protoactor-go/actor.
func (p *ProjectModel) NeedsActors() bool {
	return len(p.SingleWriterCells()) > 0 || len(p.ShardedCells()) > 0
}

// NeedsDisruptor reports whether generated code needs github.com/smarty/go-disruptor.
func (p *ProjectModel) NeedsDisruptor() bool {
	return len(p.RingBufferChannels()) > 0
}

// NeedsStreams reports whether generated code needs github.com/reugn/go-streams.
func (p *ProjectModel) NeedsStreams() bool {
	return len(p.PipelineCells()) > 0
}

// NeedsCRDT reports whether generated code needs the CRDT JoinSemilattice shell.
func (p *ProjectModel) NeedsCRDT() bool {
	return len(p.CRDTCells()) > 0
}

// HasArchRuntime reports whether any SF-Core runtime wrapper should be generated.
func (p *ProjectModel) HasArchRuntime() bool {
	return p.NeedsActors() || p.NeedsDisruptor() || p.NeedsStreams() || p.NeedsCRDT()
}

// RingBufferWriterCount returns 1 for SPSC or 2 for MPSC channels.
func (p *ProjectModel) RingBufferWriterCount(ch *archir.Channel) uint8 {
	if ch.Backpressure.Kind == sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_MPSC {
		return 2
	}
	return 1
}

// ChannelGoName converts a channel ID into a PascalCase Go identifier suffix.
func (p *ProjectModel) ChannelGoName(ch *archir.Channel) string {
	id := ch.ID
	if id == "" {
		id = "channel"
	}
	repl := strings.NewReplacer("-", "_", ".", "_", "/", "_", " ", "_")
	return PascalName(repl.Replace(id))
}

// ShardCount returns a positive shard count for a cell (defaulting to 4).
func (s *ServiceModel) ShardCount() uint32 {
	if s.Cell != nil {
		return s.Cell.Concurrency.EffectiveShardCount()
	}
	return archir.ConcurrencySpec{}.EffectiveShardCount()
}

// MaxRestarts returns the Proto.Actor restart budget (defaulting to 5).
func (s *ServiceModel) MaxRestarts() uint32 {
	if s.Cell != nil && s.Cell.Supervision.MaxRestarts > 0 {
		return s.Cell.Supervision.MaxRestarts
	}
	return 5
}

// WindowSeconds returns the Proto.Actor retry window in seconds (defaulting to 60).
func (s *ServiceModel) WindowSeconds() uint32 {
	if s.Cell != nil && s.Cell.Supervision.WindowSeconds > 0 {
		return s.Cell.Supervision.WindowSeconds
	}
	return 60
}

// CellParallelism returns pipeline parallelism (1 when pinned/single-writer).
func (s *ServiceModel) CellParallelism() int {
	if s.Cell != nil && !s.Cell.Concurrency.PinCPUCore && s.Cell.Concurrency.Parallelism > 0 {
		return int(s.Cell.Concurrency.Parallelism)
	}
	return 1
}

// MissingGoPackages supplies only missing go_package options. A directory
// can split a single Go package across service and message files. Reuse
// explicit package aliases for that import path regardless of file order.
// Leave all user-provided M options to protogen, including conflicts.
func MissingGoPackages(module string, files []*descriptorpb.FileDescriptorProto, options []string) map[string]string {
	if module == "" {
		module = "generated.local"
	}
	mapped := make(map[string]string)
	for _, option := range options {
		key, value, ok := strings.Cut(option, "=")
		if ok && strings.HasPrefix(key, "M") {
			mapped[key[1:]] = value
		}
	}
	aliases := map[string]string{}
	for _, file := range files {
		imp, alias, _ := strings.Cut(file.GetOptions().GetGoPackage(), ";")
		if v, ok := mapped[file.GetName()]; ok {
			dest, pkg, _ := strings.Cut(v, ";")
			if dest != "" {
				imp = dest
			}
			if pkg != "" {
				alias = pkg
			}
		}
		if imp != "" && alias != "" {
			aliases[imp] = alias
		}
	}
	missing := map[string]string{}
	for _, file := range files {
		name := file.GetName()
		if _, ok := mapped[name]; ok || file.GetOptions().GetGoPackage() != "" {
			continue
		}
		imp := path.Join(module, "api", path.Dir(name))
		alias := aliases[imp]
		if alias == "" {
			alias = path.Base(imp)
		}
		if token.IsIdentifier(alias) && alias != "_" {
			imp += ";" + alias
		}
		missing[name] = imp
	}
	return missing
}

// DescriptorInputs shares the explicit mappings and fallback paths between
// Buf generators and the in-process model.
func (opts Options) DescriptorInputs(fds *descriptorpb.FileDescriptorSet) (fileNames, mappings []string) {
	missing := MissingGoPackages(opts.GoModule, fds.GetFile(), opts.GoMappings)
	mappings = append(mappings, opts.GoMappings...)
	// protogen resolves all imports, including message-only dependencies.
	// TypeScript templates need a descriptor identity even without go_package.
	// Go targets must use a real import path for third-party bindings.
	typescript := !opts.GoOnly && opts.DefaultLanguage == sfarchv2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	for _, f := range fds.GetFile() {
		name := f.GetName()
		input := len(f.Service) > 0 || proto.HasExtension(f.GetOptions(), sfarchv2.E_FileArch) ||
			(!strings.HasPrefix(name, "google/") && !strings.HasPrefix(name, "buf/") && !strings.HasPrefix(name, "sf/"))
		if opts.IncludeFile != nil {
			input = opts.IncludeFile(name)
		}
		if input {
			fileNames = append(fileNames, name)
		}
		if pkg := missing[name]; pkg != "" && (input || typescript) {
			mappings = append(mappings, "M"+name+"="+pkg)
		}
	}
	return fileNames, mappings
}

// NewPlugin builds the in-process equivalent of a protoc invocation, with
// explicit application roots and the same import mappings as protoc-gen-go.
func (opts Options) NewPlugin(fds *descriptorpb.FileDescriptorSet) (*protogen.Plugin, error) {
	fileNames, mappings := opts.DescriptorInputs(fds)
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: fileNames,
		// protogen resolves custom options in-place. Keep the source
		// descriptors independent of which plugins have already run.
		ProtoFile: proto.CloneOf(fds).File,
	}
	if len(mappings) > 0 {
		req.Parameter = proto.String(strings.Join(mappings, ","))
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		return nil, fmt.Errorf("protogen.New: %w", err)
	}
	return gen, nil
}

// ParseDescriptors converts a FileDescriptorSet into a ProjectModel using protogen.
func ParseDescriptors(opts Options, fds *descriptorpb.FileDescriptorSet) (*ProjectModel, error) {
	gen, err := opts.NewPlugin(fds)
	if err != nil {
		return nil, err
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
			for _, v := range e.Values {
				if er, ok := ProjectErrorReason(e, v); ok {
					errorsByPkg[f.GoImportPath] = append(errorsByPkg[f.GoImportPath], er)
				}
			}
		}
	}

	var fdsFiles []protoreflect.FileDescriptor
	for _, f := range gen.Files {
		fdsFiles = append(fdsFiles, f.Desc)
	}
	archModel, err := archir.BuildFromFilesForInputs(fdsFiles, opts.DefaultLanguage, func(path string) bool { return gen.FilesByPath[path].Generate })
	if err != nil {
		return nil, fmt.Errorf("build archir: %w", err)
	}

	var services []*ServiceModel
	for _, f := range gen.Files {
		if !f.Generate {
			continue
		}
		for _, svc := range f.Services {
			cell := archModel.CellByFullName[string(svc.Desc.FullName())]
			if cell == nil || (opts.GoOnly && cell.Deployment.Language != sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO) {
				continue
			}
			resource := strings.TrimSuffix(svc.GoName, "Service")
			if resource == "" {
				resource = svc.GoName
			}
			if cell.ResourceName != "" {
				resource = cell.ResourceName
			}
			slug := toSnake(resource)
			plural := PluralName(resource)
			table := toSnake(plural)
			if tableRef, ok := strings.CutPrefix(cell.State.StorageRef, "db:"); ok {
				table = tableRef
			}
			alias := strings.ReplaceAll(slug, "_", "") + "v1"
			poType := "db." + PascalName(singularizeTable(table))
			if strings.EqualFold(table, toSnake(PluralName(resource))) {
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
			sm.Cell = cell
			sm.Domain, sm.Owner, sm.Summary = cell.Domain, cell.Owner, cell.Summary
			sm.DeploymentUnit, sm.Internal = cell.Deployment.Unit, cell.Internal
			sm.DependsOn, sm.ConsumesEvents, sm.Meta = cell.DependsOn, cell.ConsumesEvents, cell.Meta
			sm.EmitsEvents = cell.EmitsEvents
			sm.NeedsEventBus = len(cell.ConsumesEvents) > 0 || len(cell.EmitsEvents) > 0
			sm.ScopeField, sm.VersionField = cell.State.ScopeField, cell.State.VersionField

			for _, m := range svc.Methods {
				mm := &MethodModel{
					Composition: cell.Queries[string(m.Desc.Name())],
					ProtoName:   string(m.Desc.Name()), GoName: m.GoName,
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
				port, _ := sfopts.GetPortOptions(m.Desc)
				if mo := port.GetPolicy(); mo != nil {
					sm.HasPolicy = true
					mm.Auth = projectAuthPolicy(mo.Auth)
					mm.RateLimit = projectRateLimitPolicy(mo.RateLimit)
					mm.Cache = projectCachePolicy(mo.Cache)
					mm.Idempotent = mo.Idempotent
					mm.AuditLog = mo.AuditLog
					mm.TimeoutMS = mo.TimeoutMs
					mm.Transaction = mo.Transaction
					if mo.Transaction != "" {
						sm.NeedsTx = true
					}
				}
				mm.Meta = maps.Clone(port.GetMeta())
				mm.EmitsEvents = slices.Clone(port.GetEmitsEvents())
				if !mm.ClientStream && !mm.ServerStream {
					switch m.GoName {
					case "Create" + resource:
						mm.CRUDRole = "create"
						sm.CreateMethod = mm
						sm.ResourceMsg = buildMessageModel(m.Output)
						if sm.Meta["sf.starter"] == "crud" {
							for _, field := range sm.ResourceMsg.Fields {
								fd := m.Output.Desc.Fields().ByName(protoreflect.Name(field.ProtoName))
								if fd != nil && proto.HasExtension(fd.Options(), annotations.E_ResourceReference) {
									field.Index, field.Filterable = true, true
								}
							}
						}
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

	resolveMessageImports(services)
	local, remote := projectRPCs(archModel, opts.GoOnly)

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
			case strings.HasPrefix(dep, "cache:"), strings.HasPrefix(dep, "mq:"), strings.HasPrefix(dep, "ext:"), strings.HasPrefix(dep, "log:"), strings.HasPrefix(dep, "kv:"):
				s.ExternalDeps = append(s.ExternalDeps, dep)
			default:
				if opts.GoOnly && !local[[2]string{s.FullName, dep}] {
					s.ExternalDeps = append(s.ExternalDeps, dep)
					continue
				}
				if target, ok := byFull[dep]; ok && target != s && !s.Cell.EffectOnly(dep) {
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

	model := &ProjectModel{
		dataCodec:   newDataCodec(fdsFiles),
		effectFiles: gen.FilesByPath,
		GoModule:    opts.GoModule,
		Connect:     opts.Connect,
		GoOnly:      opts.GoOnly,
		RemoteRPCs:  remote,
		DB:          opts.DB,
		Arch:        archModel,
		Operations:  archModel.InputOperations(),
		Services:    ordered,
	}
	if opts.GoOnly {
		if err := model.bindFieldBehavior(); err != nil {
			return nil, err
		}
	}
	if opts.GoOnly && (model.NeedsStreams() || model.NeedsActors()) {
		if err := model.projectLocalWorkers(gen.Files); err != nil {
			return nil, err
		}
	}
	return model, nil
}

// The AIP runtime imports the official binding. Linking a second
// implementation panics at init, before the first validation.
func (p *ProjectModel) bindFieldBehavior() error {
	for _, path := range slices.Sorted(maps.Keys(p.effectFiles)) {
		f := p.effectFiles[path]
		behavior := sfopts.FieldBehavior(f.Desc)
		if behavior == nil {
			continue
		}
		official := reflect.TypeFor[annotations.FieldBehavior]().PkgPath()
		for _, file := range []protoreflect.FileDescriptor{f.Desc, behavior.Enum().ParentFile()} {
			binding := p.effectFiles[file.Path()]
			if binding == nil || string(binding.GoImportPath) != official {
				return fmt.Errorf("google.api.field_behavior requires the official Go binding for %s to avoid duplicate Protobuf registration, set M%s=%s", file.Path(), file.Path(), official)
			}
		}
		p.PipelineFieldBehavior = true
	}
	return nil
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
		facts := sfopts.InspectField(f.Desc)
		out = append(out, MethodFieldModel{
			Facts:     facts,
			ProtoName: string(f.Desc.Name()),
			Required:  facts.Required,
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
		outputOnly := fieldbehavior.Has(f.Desc, annotations.FieldBehavior_OUTPUT_ONLY)
		immutable := fieldbehavior.Has(f.Desc, annotations.FieldBehavior_IMMUTABLE)
		mm.HasOutputOnly = mm.HasOutputOnly || outputOnly
		mm.HasAIPImmutable = mm.HasAIPImmutable || immutable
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
			ProtoName:    pn,
			GoName:       f.GoName,
			ColumnName:   pn,
			Kind:         f.Desc.Kind(),
			IsID:         pn == "id",
			IsCreatedAt:  pn == "created_at",
			IsUpdatedAt:  pn == "updated_at",
			IsStatus:     pn == "status" && f.Enum != nil,
			IsList:       f.Desc.IsList(),
			IsMap:        f.Desc.IsMap(),
			IsRepeated:   f.Desc.IsList() || f.Desc.IsMap(),
			IsOptional:   f.Desc.HasOptionalKeyword(),
			IsSupported:  true,
			AIPImmutable: immutable,
			OutputOnly:   outputOnly,
		}
		if f.Message != nil && !fm.IsMap {
			fm.MsgGoName = f.Message.GoIdent.GoName
		}
		explicitJSON := false
		if fo, ok := sfopts.GetFieldContractOptions(f.Desc); ok {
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
		fm.Immutable = fm.Immutable || fm.AIPImmutable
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
				// Resource timestamps have presence, including the valid instant
				// 0001-01-01T00:00:00Z. Lifecycle timestamps are server-owned.
				fm.GoType = "*time.Time"
				if fm.IsCreatedAt || fm.IsUpdatedAt {
					fm.GoType = "time.Time"
				}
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
				fm.AIPColKind = "aipColUint64"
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

// ResourceDomain derives the conventional service and directory name.
func ResourceDomain(typ string) string { return toSnake(typ) }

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

// PascalName converts a resource identifier to its Protobuf type name.
func PascalName(s string) string {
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

// PluralName applies the same collection naming rules to RPCs, routes and SQL tables.
func PluralName(s string) string {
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
