package cli

import (
	"fmt"
	"sort"
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/dbsnapshot"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// richDocs is the descriptor-derived part of the documentation reference.
// It is built from Protobuf source information only; no application runtime,
// database connection or generated project is required.
type richDocs struct {
	Services []*richService
	Models   map[string][]richField
	Errors   []richError
	Events   []richEvent
	Config   []richConfig
	PII      []richPII
	RBAC     []richRBAC
}

type richService struct {
	Cell           *archir.Cell
	FullName       string
	Name           string
	Slug           string
	Source         string
	Domain         string
	Owner          string
	Summary        string
	DeploymentUnit string
	Internal       bool
	DependsOn      []string
	ConsumesEvents []string
	Meta           map[string]string
	Methods        []richMethod
}

type richMethod struct {
	Name        string
	Comment     string
	HTTPMethod  string
	HTTPPath    string
	Input       string
	Output      string
	HasAuth     bool
	Public      bool
	Permissions []string
	Roles       []string
	ScopeField  string
	CacheTTL    uint32
	CacheKeys   []string
	RateLimit   uint32
	RateScope   string
	Idempotent  bool
	AuditLog    bool
	TimeoutMS   uint32
	Transaction string
	EmitsEvents []string
	Meta        map[string]string
	Request     []richField
	Response    []richField
}

type richField struct {
	Name       string
	Type       string
	Comment    string
	PII        bool
	Filterable bool
	Sortable   bool
	Immutable  bool
	Unique     bool
	Index      bool
	Column     string
	SQLType    string
}

type richError struct {
	Code       string
	HTTPStatus uint32
	Message    string
	Retryable  bool
	I18nKey    string
}

type richEvent struct {
	Name      string
	Producers []string
	Consumers []string
}

type richConfig struct {
	Key     string
	Type    string
	Comment string
}

type richPII struct {
	Field      string
	Type       string
	Protection string
}

type richRBAC struct {
	Service    string
	RPC        string
	Route      string
	Auth       string
	Cache      string
	RateLimit  string
	Idempotent bool
	Audit      bool
}

func docSkipFile(p string) bool {
	p = strings.ReplaceAll(p, "\\", "/")
	for _, prefix := range []string{"google/", "buf/", "sf/", "third_party/"} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return strings.Contains(p, "/third_party/sf/")
}

func cleanComment(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " ")
}

func descriptorComment(d protoreflect.Descriptor) string {
	if d == nil || d.ParentFile() == nil {
		return ""
	}
	loc := d.ParentFile().SourceLocations().ByDescriptor(d)
	return cleanComment(loc.LeadingComments)
}

func sfFieldType(fd protoreflect.FieldDescriptor) string {
	name := fd.Kind().String()
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		name = string(fd.Message().Name())
	case protoreflect.EnumKind:
		name = string(fd.Enum().Name())
	}
	if fd.IsList() {
		name = "repeated " + name
	}
	if fd.IsMap() {
		name = fmt.Sprintf("map<%s, %s>", sfFieldType(fd.MapKey()), sfFieldType(fd.MapValue()))
	}
	return name
}

func sfRichFields(md protoreflect.MessageDescriptor) []richField {
	if md == nil {
		return nil
	}
	fields := make([]richField, 0, md.Fields().Len())
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		rf := richField{
			Name:    string(fd.Name()),
			Type:    sfFieldType(fd),
			Comment: descriptorComment(fd),
		}
		if fo, ok := sfopts.EffectiveFieldOptions(fd); ok {
			rf.PII = fo.Pii
			rf.Filterable = fo.Filterable
			rf.Sortable = fo.Sortable
			rf.Immutable = fo.Immutable
			rf.Unique = fo.Unique
			rf.Index = fo.Index
			rf.Column = fo.Column
			rf.SQLType = fo.SqlType
		}
		fields = append(fields, rf)
	}
	return fields
}

func buildRichDocs(raw []byte, cfg *ProjectConfig, include func(string) bool) (*richDocs, error) {
	var fds descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(raw, &fds); err != nil {
		return nil, fmt.Errorf("unmarshal descriptor set: %w", err)
	}
	files, err := protodesc.NewFiles(&fds)
	if err != nil {
		return nil, fmt.Errorf("resolve descriptors: %w", err)
	}
	arch, err := archir.BuildForInputs(&fds, cfg.language(), include)
	if err != nil {
		return nil, err
	}
	docs := &richDocs{Models: make(map[string][]richField)}
	// OpenAPI only sees HTTP routes. Keep the message contracts used by
	// local operators, events and RPC-only services in private references.
	var record func(protoreflect.MessageDescriptor)
	record = func(md protoreflect.MessageDescriptor) {
		if md == nil || docSkipFile(md.ParentFile().Path()) {
			return
		}
		name := string(md.FullName())
		if _, seen := docs.Models[name]; seen {
			return
		}
		docs.Models[name] = sfRichFields(md)
		for i := 0; i < md.Fields().Len(); i++ {
			field := md.Fields().Get(i)
			if field.IsMap() {
				field = field.MapValue()
			}
			record(field.Message())
		}
	}
	recordByName := func(name string) {
		if name == "" {
			return
		}
		desc, err := files.FindDescriptorByName(protoreflect.FullName(strings.TrimPrefix(name, ".")))
		if err == nil {
			if md, ok := desc.(protoreflect.MessageDescriptor); ok {
				record(md)
			}
		}
	}
	for _, ch := range arch.Channels {
		recordByName(ch.MessageType)
	}
	events := map[string]*richEvent{}
	eventFor := func(name string) *richEvent {
		if e, ok := events[name]; ok {
			return e
		}
		e := &richEvent{Name: name}
		events[name] = e
		return e
	}
	seenSlugs := map[string]bool{}
	configSeen := map[string]bool{}
	piiSeen := map[string]bool{}

	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		source := strings.ReplaceAll(fd.Path(), "\\", "/")
		if docSkipFile(source) {
			return true
		}
		for i := 0; i < fd.Services().Len(); i++ {
			sd := fd.Services().Get(i)
			cell := arch.CellByFullName[string(sd.FullName())]
			if cell == nil {
				continue
			}
			recordByName(cell.State.StateMessage)
			for _, port := range cell.Ports {
				recordByName(port.MessageType)
			}
			rs := &richService{
				Cell: cell, FullName: cell.FullName, Name: cell.ShortName, Source: source,
				Domain: cell.Domain, Owner: cell.Owner, Summary: cell.Summary, Internal: cell.Internal,
				DeploymentUnit: cell.Deployment.Unit, DependsOn: cell.DependsOn,
				ConsumesEvents: cell.ConsumesEvents, Meta: cell.Meta,
			}
			if rs.Domain == "" {
				rs.Domain = strings.ToLower(strings.TrimSuffix(rs.Name, "Service"))
			}
			slug := strings.ToLower(strings.TrimSuffix(rs.Name, "Service"))
			if slug == "" || seenSlugs[slug] {
				slug = strings.ToLower(strings.ReplaceAll(rs.FullName, ".", "-"))
			}
			for seenSlugs[slug] {
				slug += "-2"
			}
			seenSlugs[slug] = true
			rs.Slug = slug
			sort.Strings(rs.DependsOn)
			sort.Strings(rs.ConsumesEvents)
			rs.DependsOn = uniqueStrings(rs.DependsOn)
			rs.ConsumesEvents = uniqueStrings(rs.ConsumesEvents)

			for j := 0; j < sd.Methods().Len(); j++ {
				md := sd.Methods().Get(j)
				m := richMethod{
					Name:    string(md.Name()),
					Comment: descriptorComment(md),
					Input:   string(md.Input().FullName()),
					Output:  string(md.Output().FullName()),
				}
				if hr, ok := sfopts.GetHTTPRule(md); ok {
					m.HTTPMethod, m.HTTPPath = hr.Method, hr.Path
				}
				if mo, ok := sfopts.EffectiveMethodOptions(md); ok {
					if mo.Auth != nil {
						m.HasAuth = true
						m.Public = mo.Auth.Public
						m.Permissions = append(m.Permissions, mo.Auth.Permissions...)
						m.Roles = append(m.Roles, mo.Auth.Roles...)
						m.ScopeField = mo.Auth.ScopeField
					}
					if mo.Cache != nil {
						m.CacheTTL = mo.Cache.TtlSeconds
						m.CacheKeys = append(m.CacheKeys, mo.Cache.KeyFields...)
					}
					if mo.RateLimit != nil {
						m.RateLimit = mo.RateLimit.RequestsPerMinute
						m.RateScope = mo.RateLimit.Scope
					}
					m.Idempotent = mo.Idempotent
					m.AuditLog = mo.AuditLog
					m.TimeoutMS = mo.TimeoutMs
					m.Transaction = mo.Transaction
					m.EmitsEvents = append(m.EmitsEvents, mo.EmitsEvents...)
					m.Meta = mo.Meta
				}
				m.Request = sfRichFields(md.Input())
				m.Response = sfRichFields(md.Output())
				record(md.Input())
				record(md.Output())
				rs.Methods = append(rs.Methods, m)
			}
			docs.Services = append(docs.Services, rs)

			for _, ev := range rs.ConsumesEvents {
				eventFor(ev).Consumers = append(uniqueStrings(eventFor(ev).Consumers), rs.FullName)
			}
			for _, m := range rs.Methods {
				for _, ev := range m.EmitsEvents {
					eventFor(ev).Producers = append(uniqueStrings(eventFor(ev).Producers), rs.FullName+"."+m.Name)
				}
				if rs.Internal {
					continue
				}
				row := richRBAC{Service: rs.Name, RPC: m.Name, Route: "—", Auth: "未声明", Cache: "—", RateLimit: "—", Idempotent: m.Idempotent, Audit: m.AuditLog}
				if m.HTTPPath != "" {
					row.Route = "`" + m.HTTPMethod + " " + m.HTTPPath + "`"
				}
				if m.HasAuth {
					switch {
					case m.Public:
						row.Auth = "公开"
					case len(m.Permissions) > 0:
						row.Auth = "`" + strings.Join(m.Permissions, "`, `") + "`"
					case len(m.Roles) > 0:
						row.Auth = "角色：`" + strings.Join(m.Roles, "`, `") + "`"
					}
				}
				if m.CacheTTL > 0 {
					row.Cache = fmt.Sprintf("%ds（%s）", m.CacheTTL, strings.Join(m.CacheKeys, ", "))
				}
				if m.RateLimit > 0 {
					row.RateLimit = fmt.Sprintf("%d/min（%s）", m.RateLimit, m.RateScope)
				}
				docs.RBAC = append(docs.RBAC, row)
			}
		}

		// `buf build -o` stores paths relative to the workspace module, so the
		// config module appears as conf/conf.proto (package kratos.api).
		fileHasConf := string(fd.Package()) == "kratos.api" ||
			source == "internal/conf/conf.proto" || source == "conf/conf.proto" ||
			strings.Contains("/"+source, "/conf/")
		var walkMessages func([]protoreflect.MessageDescriptor, string)
		walkMessages = func(msgs []protoreflect.MessageDescriptor, prefix string) {
			for _, md := range msgs {
				name := string(md.Name())
				for k := 0; k < md.Fields().Len(); k++ {
					fld := md.Fields().Get(k)
					comment := descriptorComment(fld)
					if fileHasConf {
						key := prefix + name + "." + string(fld.Name())
						if !configSeen[key] {
							configSeen[key] = true
							docs.Config = append(docs.Config, richConfig{Key: key, Type: sfFieldType(fld), Comment: comment})
						}
					}
					if fo, ok := sfopts.EffectiveFieldOptions(fld); ok && fo.Pii {
						fieldName := string(md.FullName()) + "." + string(fld.Name())
						if !piiSeen[fieldName] {
							piiSeen[fieldName] = true
							docs.PII = append(docs.PII, richPII{Field: fieldName, Type: sfFieldType(fld), Protection: "自动脱敏（sf policy）"})
						}
					}
				}
				nested := make([]protoreflect.MessageDescriptor, 0, md.Messages().Len())
				for n := 0; n < md.Messages().Len(); n++ {
					nested = append(nested, md.Messages().Get(n))
				}
				walkMessages(nested, prefix+name+".")
			}
		}
		msgs := make([]protoreflect.MessageDescriptor, 0, fd.Messages().Len())
		for m := 0; m < fd.Messages().Len(); m++ {
			msgs = append(msgs, fd.Messages().Get(m))
		}
		walkMessages(msgs, "")

		for e := 0; e < fd.Enums().Len(); e++ {
			ed := fd.Enums().Get(e)
			for v := 0; v < ed.Values().Len(); v++ {
				ev := ed.Values().Get(v)
				status, hasStatus := sfopts.EffectiveErrorStatus(ed, ev)
				eo, hasMeta := sfopts.EffectiveErrorOptions(ev)
				if !hasStatus && !hasMeta {
					continue
				}
				re := richError{Code: string(ev.Name()), HTTPStatus: status}
				if eo != nil {
					re.Message = eo.Message
					re.Retryable = eo.Retryable
					re.I18nKey = eo.I18NKey
				}
				docs.Errors = append(docs.Errors, re)
			}
		}
		return true
	})

	sort.Slice(docs.Services, func(i, j int) bool { return docs.Services[i].FullName < docs.Services[j].FullName })
	sort.Slice(docs.Errors, func(i, j int) bool { return docs.Errors[i].Code < docs.Errors[j].Code })
	sort.Slice(docs.Config, func(i, j int) bool { return docs.Config[i].Key < docs.Config[j].Key })
	sort.Slice(docs.PII, func(i, j int) bool { return docs.PII[i].Field < docs.PII[j].Field })
	for _, e := range events {
		sort.Strings(e.Producers)
		sort.Strings(e.Consumers)
		docs.Events = append(docs.Events, *e)
	}
	sort.Slice(docs.Events, func(i, j int) bool { return docs.Events[i].Name < docs.Events[j].Name })
	return docs, nil
}

func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return in
	}
	out := in[:1]
	for _, s := range in[1:] {
		if s != out[len(out)-1] {
			out = append(out, s)
		}
	}
	return out
}

func mdEscape(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func mdTable(headers []string, rows [][]string) string {
	var b strings.Builder
	b.WriteString("| " + strings.Join(headers, " | ") + " |\n")
	sep := make([]string, len(headers))
	for i := range sep {
		sep[i] = "---"
	}
	b.WriteString("| " + strings.Join(sep, " | ") + " |\n")
	for _, row := range rows {
		cells := make([]string, len(headers))
		for i := range cells {
			if i < len(row) {
				cells[i] = mdEscape(row[i])
			}
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	return b.String()
}

func (f richField) metadata() string {
	var parts []string
	if f.PII {
		parts = append(parts, "PII")
	}
	if f.Filterable {
		parts = append(parts, "filterable")
	}
	if f.Sortable {
		parts = append(parts, "sortable")
	}
	if f.Immutable {
		parts = append(parts, "immutable")
	}
	if f.Unique {
		parts = append(parts, "unique")
	}
	if f.Index {
		parts = append(parts, "index")
	}
	if f.Column != "" {
		parts = append(parts, "column="+f.Column)
	}
	if f.SQLType != "" {
		parts = append(parts, "sql_type="+f.SQLType)
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, ", ")
}

func fieldTable(fields []richField) string {
	if len(fields) == 0 {
		return "_无字段。_\n"
	}
	rows := make([][]string, 0, len(fields))
	for _, f := range fields {
		rows = append(rows, []string{"`" + f.Name + "`", "`" + f.Type + "`", f.Comment, f.metadata()})
	}
	return mdTable([]string{"字段", "类型", "说明", "约束 / 元数据"}, rows)
}

func authLabel(m richMethod) string {
	if !m.HasAuth {
		return "未声明"
	}
	if m.Public {
		return "公开"
	}
	if len(m.Permissions) > 0 {
		return "`" + strings.Join(m.Permissions, "`, `") + "`"
	}
	if len(m.Roles) > 0 {
		return "角色：`" + strings.Join(m.Roles, "`, `") + "`"
	}
	return "已声明"
}

func (s *richService) architectureRows() [][]string {
	c := s.Cell
	if c == nil || !c.HasArchV2 {
		return nil
	}
	rows := [][]string{
		{"**语言**", strings.TrimPrefix(c.Deployment.Language.String(), "TARGET_LANGUAGE_")},
		{"**并发模型**", strings.TrimPrefix(c.Concurrency.Model.String(), "CONCURRENCY_MODEL_")},
		{"**状态模式**", strings.TrimPrefix(c.State.AccessMode.String(), "STATE_ACCESS_MODE_")},
	}
	for _, row := range [][]string{
		{"**本地区域**", c.Deployment.LocalityZone},
		{"**监督策略**", strings.TrimPrefix(c.Supervision.Strategy.String(), "SUPERVISION_STRATEGY_")},
		{"**生成边界**", strings.TrimPrefix(c.CodegenBoundary.String(), "CODEGEN_BOUNDARY_")},
		{"**业务接口**", c.KernelContract},
	} {
		if row[1] != "" && row[1] != "UNSPECIFIED" {
			rows = append(rows, row)
		}
	}
	return rows
}

func (s *richService) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", s.Name)
	fmt.Fprintf(&b, "> 由 `sf docs` 从 `%s` 自动生成。**请勿手工编辑。**\n\n", s.Source)
	b.WriteString("## 概览\n\n")
	rows := [][]string{
		{"**全名**", "`" + s.FullName + "`"},
		{"**域**", s.Domain},
		{"**负责人**", s.Owner},
		{"**部署单元**", s.DeploymentUnit},
	}
	rows = append(rows, s.architectureRows()...)
	if s.Internal {
		rows = append(rows, []string{"**类型**", "内部模块（不暴露 HTTP / gRPC）"})
	} else {
		rows = append(rows, []string{"**类型**", "公开服务"})
	}
	if s.Summary != "" {
		rows = append(rows, []string{"**说明**", s.Summary})
	}
	if len(s.DependsOn) > 0 {
		rows = append(rows, []string{"**依赖**", "`" + strings.Join(s.DependsOn, "`, `") + "`"})
	}
	if len(s.ConsumesEvents) > 0 {
		rows = append(rows, []string{"**消费事件**", "`" + strings.Join(s.ConsumesEvents, "`, `") + "`"})
	}
	b.WriteString(mdTable([]string{"属性", "值"}, rows))
	b.WriteString("\n## RPC 方法\n\n")
	if len(s.Methods) == 0 {
		b.WriteString("_未定义 RPC 方法。_\n")
		return b.String()
	}
	for _, m := range s.Methods {
		fmt.Fprintf(&b, "### `%s`\n\n", m.Name)
		if m.Comment != "" {
			b.WriteString(m.Comment + "\n\n")
		}
		fmt.Fprintf(&b, "- **gRPC**：`/%s/%s`\n", s.FullName, m.Name)
		if m.HTTPPath != "" {
			fmt.Fprintf(&b, "- **HTTP**：`%s %s`\n", m.HTTPMethod, m.HTTPPath)
		}
		fmt.Fprintf(&b, "- **请求**：`%s` → **响应**：`%s`\n", m.Input, m.Output)
		fmt.Fprintf(&b, "- **鉴权**：%s\n", authLabel(m))
		if m.CacheTTL > 0 {
			fmt.Fprintf(&b, "- **缓存**：%ds（key：%s）\n", m.CacheTTL, strings.Join(m.CacheKeys, ", "))
		}
		if m.RateLimit > 0 {
			fmt.Fprintf(&b, "- **限流**：%d 次/分钟（%s）\n", m.RateLimit, m.RateScope)
		}
		if m.Idempotent {
			b.WriteString("- **幂等**：是\n")
		}
		if m.AuditLog {
			b.WriteString("- **审计日志**：是\n")
		}
		if m.TimeoutMS > 0 {
			fmt.Fprintf(&b, "- **超时**：%d ms\n", m.TimeoutMS)
		}
		if m.Transaction != "" {
			fmt.Fprintf(&b, "- **事务**：%s\n", m.Transaction)
		}
		if len(m.EmitsEvents) > 0 {
			fmt.Fprintf(&b, "- **发出事件**：`%s`\n", strings.Join(m.EmitsEvents, "`, `"))
		}
		if len(m.Meta) > 0 {
			keys := make([]string, 0, len(m.Meta))
			for k := range m.Meta {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			parts := make([]string, 0, len(keys))
			for _, k := range keys {
				parts = append(parts, fmt.Sprintf("`%s=%s`", k, m.Meta[k]))
			}
			fmt.Fprintf(&b, "- **自定义元数据**：%s\n", strings.Join(parts, ", "))
		}
		b.WriteString("\n#### 请求字段\n\n")
		b.WriteString(fieldTable(m.Request))
		if len(m.Response) > 0 && m.Output != "google.protobuf.Empty" {
			b.WriteString("\n#### 响应字段\n\n")
			b.WriteString(fieldTable(m.Response))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (s *richService) aiContextMarkdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# AI Context Pack: %s\n\n", s.FullName)
	b.WriteString("> 由 `sf docs` 根据 Protobuf、服务策略与拓扑自动生成。编辑业务代码前先把本页交给编码助手。\n\n")
	b.WriteString("## 职责\n\n")
	fmt.Fprintf(&b, "- **服务**：`%s`\n- **域**：%s\n- **负责人**：%s\n- **部署单元**：%s\n", s.FullName, s.Domain, s.Owner, s.DeploymentUnit)
	for _, row := range s.architectureRows() {
		fmt.Fprintf(&b, "- %s %s\n", row[0], row[1])
	}
	if s.Summary != "" {
		fmt.Fprintf(&b, "- **说明**：%s\n", s.Summary)
	}
	if len(s.DependsOn) > 0 {
		fmt.Fprintf(&b, "- **允许依赖**：`%s`\n", strings.Join(s.DependsOn, "`, `"))
	}
	if len(s.ConsumesEvents) > 0 {
		fmt.Fprintf(&b, "- **消费事件**：`%s`\n", strings.Join(s.ConsumesEvents, "`, `"))
	}
	b.WriteString("\n## 可编辑范围\n\n")
	fmt.Fprintf(&b, "- 业务实现：`internal/biz/%s.go`、`internal/service/%s.go`、`internal/data/%s.go`\n", s.Slug, s.Slug, s.Slug)
	b.WriteString("- 只读生成物：`api/**`、`internal/data/db/**`、`*_gen.go`、`*.pb.go`\n")
	b.WriteString("- 验证命令：`sf verify`\n\n")
	b.WriteString("## RPC 契约\n\n")
	rows := make([][]string, 0, len(s.Methods))
	for _, m := range s.Methods {
		route := "—"
		if m.HTTPPath != "" {
			route = "`" + m.HTTPMethod + " " + m.HTTPPath + "`"
		}
		emits := "—"
		if len(m.EmitsEvents) > 0 {
			emits = "`" + strings.Join(m.EmitsEvents, "`, `") + "`"
		}
		rows = append(rows, []string{"`" + m.Name + "`", route, "`" + m.Input + "`", "`" + m.Output + "`", authLabel(m), emits})
	}
	b.WriteString(mdTable([]string{"方法", "HTTP", "请求", "响应", "鉴权", "发出事件"}, rows))
	b.WriteString("\n## 实现提示\n\n")
	for _, m := range s.Methods {
		fmt.Fprintf(&b, "### `%s`\n\n", m.Name)
		if m.Comment != "" {
			b.WriteString("- 说明：" + m.Comment + "\n")
		}
		if len(m.EmitsEvents) > 0 {
			fmt.Fprintf(&b, "- 必须发出事件：`%s`\n", strings.Join(m.EmitsEvents, "`, `"))
		}
		if len(s.DependsOn) > 0 {
			fmt.Fprintf(&b, "- 允许依赖：`%s`\n", strings.Join(s.DependsOn, "`, `"))
		}
		if m.Idempotent {
			b.WriteString("- 该 RPC 已声明幂等，生成层负责重放保护。\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("## 可复用生成物与质量约束（不要重复实现）\n\n")
	b.WriteString("- 鉴权与 RBAC / Scope 权限检查、限流、缓存、幂等、超时与审计日志（`*_policy.pb.go`）\n")
	b.WriteString("- PII 脱敏与结构化日志（`Redact*`）\n")
	b.WriteString("- 错误映射与 HTTP / gRPC 传输注册（`*_errors.pb.go`、`internal/server/register_gen.go`）\n")
	b.WriteString("- 事务管理（`biz.Transaction`）、进程内事件总线（`biz.EventBus`）与自定义扩展钩子（`server.ServerOptions`）\n")
	b.WriteString("- 修改前请先检查现有辅助函数避免重复造轮子；完成后运行 `sf verify`（或 `sf quality check --staged`）并修复所有报错\n")
	return b.String()
}

func anyMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func anyString(v any) string {
	s, _ := v.(string)
	return s
}

func sortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func schemaLabel(v any) string {
	m := anyMap(v)
	if m == nil {
		return "—"
	}
	if ref := anyString(m["$ref"]); ref != "" {
		parts := strings.Split(ref, "/")
		return "`" + parts[len(parts)-1] + "`"
	}
	if items, ok := m["items"]; ok {
		return schemaLabel(items) + "[]"
	}
	typ := anyString(m["type"])
	if typ == "" {
		if _, ok := m["properties"]; ok {
			typ = "object"
		} else if _, ok := m["additionalProperties"]; ok {
			typ = "object"
		}
	}
	if typ == "" {
		typ = "object"
	}
	if format := anyString(m["format"]); format != "" {
		typ += " · " + format
	}
	if enum := anySlice(m["enum"]); len(enum) > 0 {
		vals := make([]string, 0, len(enum))
		for _, e := range enum {
			vals = append(vals, fmt.Sprint(e))
		}
		typ += " · " + strings.Join(vals, " | ")
	}
	return "`" + typ + "`"
}

func bodyLabel(v any) string {
	content := anyMap(anyMap(v)["content"])
	if len(content) == 0 {
		if anyMap(v) == nil {
			return "—"
		}
		return "—"
	}
	nonEmpty := map[string]any{}
	for k, c := range content {
		nonEmpty[k] = c
	}
	parts := make([]string, 0, len(nonEmpty))
	for _, mime := range sortedKeys(nonEmpty) {
		parts = append(parts, mime+" → "+schemaLabel(anyMap(anyMap(nonEmpty[mime])["schema"])))
	}
	return strings.Join(parts, "；")
}

func (ref *reference) apiMarkdown() string {
	var b strings.Builder
	b.WriteString("# API 接口\n\n")
	paths := anyMap(ref.API["paths"])
	if len(paths) == 0 {
		b.WriteString("_未定义 HTTP 接口。_\n")
		return b.String()
	}
	methods := []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}
	for _, p := range sortedKeys(paths) {
		item := anyMap(paths[p])
		for _, method := range methods {
			op, ok := item[method]
			if !ok {
				continue
			}
			operation := anyMap(op)
			title := fmt.Sprintf("%s %s", strings.ToUpper(method), p)
			fmt.Fprintf(&b, "## `%s`\n\n", title)
			if summary := anyString(operation["summary"]); summary != "" {
				b.WriteString("**" + summary + "**\n\n")
			}
			if desc := anyString(operation["description"]); desc != "" {
				b.WriteString(desc + "\n\n")
			}
			if id := anyString(operation["operationId"]); id != "" {
				fmt.Fprintf(&b, "操作：`%s`\n\n", id)
			}
			var params []any
			params = append(params, anySlice(item["parameters"])...)
			params = append(params, anySlice(operation["parameters"])...)
			if len(params) > 0 {
				rows := make([][]string, 0, len(params))
				for _, pv := range params {
					pm := anyMap(pv)
					required := "否"
					if req, _ := pm["required"].(bool); req {
						required = "是"
					}
					rows = append(rows, []string{"`" + anyString(pm["name"]) + "`", anyString(pm["in"]), schemaLabel(pm["schema"]), required})
				}
				b.WriteString(mdTable([]string{"参数", "位置", "类型", "必填"}, rows))
				b.WriteString("\n")
			}
			if rb, ok := operation["requestBody"]; ok {
				fmt.Fprintf(&b, "**请求体**：%s\n\n", bodyLabel(rb))
			}
			if responses := anyMap(operation["responses"]); len(responses) > 0 {
				rows := make([][]string, 0, len(responses))
				for _, code := range sortedKeys(responses) {
					rv := anyMap(responses[code])
					rows = append(rows, []string{"`" + code + "`", anyString(rv["description"]), bodyLabel(rv)})
				}
				b.WriteString(mdTable([]string{"状态码", "说明", "响应体"}, rows))
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

func (ref *reference) modelsMarkdown() string {
	var b strings.Builder
	b.WriteString("# 数据模型\n\n")
	schemas := anyMap(anyMap(ref.API["components"])["schemas"])
	if ref.Docs != nil && !ref.Public {
		for _, name := range sortedKeys(ref.Docs.Models) {
			if _, httpModel := schemas[name]; httpModel {
				continue
			}
			fmt.Fprintf(&b, "## %s\n\n%s\n", name, fieldTable(ref.Docs.Models[name]))
		}
	}
	if len(schemas) == 0 && (ref.Public || ref.Docs == nil || len(ref.Docs.Models) == 0) {
		b.WriteString("_未定义数据模型。_\n")
		return b.String()
	}
	for _, name := range sortedKeys(schemas) {
		s := anyMap(schemas[name])
		fmt.Fprintf(&b, "## %s\n\n", name)
		if desc := anyString(s["description"]); desc != "" {
			b.WriteString(desc + "\n\n")
		}
		if enum := anySlice(s["enum"]); len(enum) > 0 {
			vals := make([]string, 0, len(enum))
			for _, e := range enum {
				vals = append(vals, "`"+fmt.Sprint(e)+"`")
			}
			fmt.Fprintf(&b, "枚举值：%s\n\n", strings.Join(vals, "、"))
		}
		props := anyMap(s["properties"])
		if len(props) == 0 {
			b.WriteString("_无字段。_\n\n")
			continue
		}
		required := map[string]bool{}
		for _, r := range anySlice(s["required"]) {
			required[anyString(r)] = true
		}
		rows := make([][]string, 0, len(props))
		for _, p := range sortedKeys(props) {
			pv := anyMap(props[p])
			req := "否"
			if required[p] {
				req = "是"
			}
			rows = append(rows, []string{"`" + p + "`", schemaLabel(pv), req, anyString(pv["description"])})
		}
		b.WriteString(mdTable([]string{"字段", "类型", "必填", "说明"}, rows))
		b.WriteString("\n")
	}
	return b.String()
}

func (ref *reference) pipelineTables(heading string, table func([]string, [][]string) string) string {
	var b strings.Builder
	for _, plan := range ref.Graph.Pipelines {
		fmt.Fprintf(&b, "\n%s 本地流水线 `%s`\n\n", heading, plan.Entry)
		var rows [][]string
		for i, step := range plan.Stages {
			rows = append(rows, []string{fmt.Sprint(i + 1), "`" + step.Service + "`", "`" + step.Input + "`", "`" + step.Output + "`", fmt.Sprint(step.Parallelism), fmt.Sprint(step.Capacity)})
		}
		b.WriteString(table([]string{"顺序", "阶段", "输入", "输出", "并行度", "输入队列容量"}, rows))
	}
	return b.String()
}

// Only show services involved in a dependency. Isolated cells have an
// arbitrary order here, which would contradict the pipeline stage table.
func (ref *reference) dependencyOrder() []string {
	services := make(map[string]bool, len(ref.Graph.TopologicalOrder))
	for _, id := range ref.Graph.TopologicalOrder {
		services[id] = false
	}
	for _, edge := range ref.Graph.Edges {
		if _, ok := services[edge.To]; ok && edge.Kind == "depends_on" {
			services[edge.From], services[edge.To] = true, true
		}
	}
	var order []string
	for _, id := range ref.Graph.TopologicalOrder {
		if services[id] {
			order = append(order, id)
		}
	}
	return order
}

func (ref *reference) topologyMarkdown() string {
	var b strings.Builder
	b.WriteString("# 服务拓扑\n\n")
	b.WriteString("> 来自服务依赖、显式通道和事件声明。\n\n")
	g := ref.Graph
	if g == nil || (len(g.Nodes) == 0 && len(g.Edges) == 0) {
		b.WriteString("_未定义服务依赖或事件。_\n")
		return b.String()
	}
	b.WriteString("## 节点\n\n")
	rows := make([][]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		rows = append(rows, []string{"`" + n.ID + "`", n.Kind, n.DeploymentUnit, n.Domain, n.Owner, n.Summary})
	}
	b.WriteString(mdTable([]string{"节点", "类型", "部署单元", "域", "负责人", "说明"}, rows))
	b.WriteString("\n## 依赖与事件\n\n")
	rows = rows[:0]
	for _, e := range g.Edges {
		rows = append(rows, []string{"`" + e.From + "`", e.Kind + " → " + e.Label, "`" + e.To + "`"})
	}
	b.WriteString(mdTable([]string{"起点", "关系", "终点"}, rows))
	b.WriteString(ref.pipelineTables("##", mdTable))
	if order := ref.dependencyOrder(); len(order) > 0 {
		b.WriteString("\n## 服务依赖顺序\n\n")
		fmt.Fprintf(&b, "`%s`\n", strings.Join(order, "` → `"))
	}
	if len(g.Events) > 0 {
		b.WriteString("\n## 事件\n\n")
		for _, e := range g.Events {
			fmt.Fprintf(&b, "- `%s`\n", e)
		}
	}
	if ref.Mermaid != "" {
		b.WriteString("\n## Mermaid\n\n```mermaid\n")
		b.WriteString(strings.TrimSpace(ref.Mermaid))
		b.WriteString("\n```\n")
	}
	return b.String()
}

// architectureMarkdown renders the generated LikeC4 model in the docs site.
// The LikeC4 static app is built under public/likec4 and served by the same
// embedded documentation server as the Starlight pages.
func (ref *reference) architectureMarkdown() string {
	if strings.TrimSpace(ref.C4) == "" {
		return ref.topologyMarkdown()
	}
	return "> 点击 LikeC4 元素查看服务，展开部署单元查看内部拓扑。\n\n" +
		"<div class=\"sf-wide-canvas sf-likec4-frame\">\n" +
		"  <iframe src=\"/likec4/index.html#/view/index\" title=\"架构拓扑 (LikeC4)\" style=\"width: 100%; height: 100%; border: 0;\" loading=\"lazy\"></iframe>\n" +
		"</div>\n\n" +
		"[在新窗口打开 LikeC4 架构图](/likec4/index.html#/view/index)\n"
}

func (d *richDocs) rbacMarkdown() string {
	var b strings.Builder
	b.WriteString("# RBAC 与策略矩阵\n\n")
	b.WriteString("> 自动提取自 `(sf.arch.v2.port).policy` 的鉴权、缓存、限流、幂等与审计声明。\n\n")
	pivot := d.roleCapabilityMarkdown()
	if len(d.RBAC) == 0 {
		if pivot == "" {
			b.WriteString("_未声明公开 RPC 方法。_\n")
			return b.String()
		}
		b.WriteString(pivot)
		return b.String()
	}
	rows := make([][]string, 0, len(d.RBAC))
	for _, r := range d.RBAC {
		rows = append(rows, []string{"`" + r.Service + "`", "`" + r.RPC + "`", r.Route, r.Auth, r.Cache, r.RateLimit, yesNo(r.Idempotent), yesNo(r.Audit)})
	}
	b.WriteString(mdTable([]string{"服务", "RPC", "HTTP 路由", "鉴权 / 权限", "缓存", "限流", "幂等", "审计"}, rows))
	b.WriteString(pivot)
	return b.String()
}

func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

func (d *richDocs) errorMarkdown() string {
	var b strings.Builder
	b.WriteString("# 错误目录\n\n")
	b.WriteString("> 自动提取自 `(errors.code)` / `(sf.arch.v2.error_contract)` 枚举值，Go 与 HTTP 错误映射共用这份目录。\n\n")
	if len(d.Errors) == 0 {
		b.WriteString("_未声明错误原因。_\n")
		return b.String()
	}
	rows := make([][]string, 0, len(d.Errors))
	for _, e := range d.Errors {
		rows = append(rows, []string{"`" + e.Code + "`", fmt.Sprint(e.HTTPStatus), yesNo(e.Retryable), e.Message, "`" + e.I18nKey + "`"})
	}
	b.WriteString(mdTable([]string{"错误码", "HTTP", "可重试", "默认消息", "i18n Key"}, rows))
	return b.String()
}

func (d *richDocs) eventMarkdown() string {
	var b strings.Builder
	b.WriteString("# 领域事件目录\n\n")
	b.WriteString("> 自动提取自 `(sf.arch.v2.port).emits_events` 与 `(sf.arch.v2.cell).consumes_events`。\n\n")
	if len(d.Events) == 0 {
		b.WriteString("_未声明领域事件。_\n")
		return b.String()
	}
	rows := make([][]string, 0, len(d.Events))
	for _, e := range d.Events {
		rows = append(rows, []string{"`" + e.Name + "`", codeList(e.Producers), codeList(e.Consumers)})
	}
	b.WriteString(mdTable([]string{"事件", "生产者", "消费者"}, rows))
	return b.String()
}

func codeList(list []string) string {
	if len(list) == 0 {
		return "—"
	}
	parts := make([]string, 0, len(list))
	for _, s := range list {
		parts = append(parts, "`"+s+"`")
	}
	return strings.Join(parts, ", ")
}

func (d *richDocs) configMarkdown() string {
	var b strings.Builder
	b.WriteString("# 配置参考\n\n")
	b.WriteString("> 自动提取自 `conf/conf.proto` 的字段。\n\n")
	if len(d.Config) == 0 {
		b.WriteString("_未定义配置项。_\n")
		return b.String()
	}
	rows := make([][]string, 0, len(d.Config))
	for _, c := range d.Config {
		rows = append(rows, []string{"`" + c.Key + "`", "`" + c.Type + "`", c.Comment})
	}
	b.WriteString(mdTable([]string{"配置键", "类型", "说明"}, rows))
	return b.String()
}

func (d *richDocs) piiMarkdown() string {
	var b strings.Builder
	b.WriteString("# PII 数据治理清单\n\n")
	b.WriteString("> 标记 `(sf.arch.v2.field_contract).pii = true` 的字段会在生成的策略层自动脱敏。\n\n")
	if len(d.PII) == 0 {
		b.WriteString("_未声明 PII 字段。_\n")
		return b.String()
	}
	rows := make([][]string, 0, len(d.PII))
	for _, p := range d.PII {
		rows = append(rows, []string{"`" + p.Field + "`", "`" + p.Type + "`", p.Protection})
	}
	b.WriteString(mdTable([]string{"Proto 字段", "类型", "保护方式"}, rows))
	return b.String()
}

func (ref *reference) databaseMarkdown(tableLink func(string) string) string {
	var b strings.Builder
	b.WriteString("# 数据库\n\n")
	b.WriteString("> 由隔离回放版本化迁移生成，不读取业务数据库。\n\n")
	if ref.DB == nil || len(ref.DB.Tables) == 0 {
		b.WriteString("_未定义数据库表。_\n")
		return b.String()
	}
	fmt.Fprintf(&b, "数据库：`%s`", ref.DB.Name)
	if ref.DB.Driver.Name != "" {
		fmt.Fprintf(&b, " · 驱动：`%s`", ref.DB.Driver.Name)
	}
	b.WriteString("\n\n")
	rows := make([][]string, 0, len(ref.DB.Tables))
	tables := append([]dbsnapshot.Table(nil), ref.DB.Tables...)
	sort.Slice(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })
	for _, t := range tables {
		rows = append(rows, []string{tableLink(t.Name), fmt.Sprint(len(t.Columns)), fmt.Sprint(len(t.Indexes)), fmt.Sprint(len(t.Constraints))})
	}
	b.WriteString(mdTable([]string{"表", "列数", "索引", "约束"}, rows))
	if er := ref.erDiagramMarkdown(); er != "" {
		b.WriteString("\n## 实体关系图（ER）\n\n")
		b.WriteString(er)
	}
	return b.String()
}

func tableMarkdown(t dbsnapshot.Table, relations []dbsnapshot.Relation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", t.Name)
	fmt.Fprintf(&b, "> 数据表文档，由迁移回放后的 schema 自动生成。\n\n")
	if t.Type != "" {
		fmt.Fprintf(&b, "类型：`%s`\n\n", t.Type)
	}
	b.WriteString("## 列\n\n")
	rows := make([][]string, 0, len(t.Columns))
	for _, c := range t.Columns {
		def := "—"
		if c.Default != nil {
			def = "`" + *c.Default + "`"
		}
		rows = append(rows, []string{"`" + c.Name + "`", "`" + c.Type + "`", yesNo(c.Nullable), def})
	}
	b.WriteString(mdTable([]string{"列名", "类型", "可空", "默认值"}, rows))
	if len(t.Indexes) > 0 {
		b.WriteString("\n## 索引\n\n")
		for _, idx := range t.Indexes {
			fmt.Fprintf(&b, "### `%s`\n\n```sql\n%s\n```\n\n", idx.Name, strings.TrimSpace(idx.Def))
		}
	}
	if len(t.Constraints) > 0 {
		b.WriteString("\n## 约束\n\n")
		for _, c := range t.Constraints {
			fmt.Fprintf(&b, "### `%s`\n\n```sql\n%s\n```\n\n", c.Name, strings.TrimSpace(c.Def))
		}
	}
	if len(relations) > 0 {
		b.WriteString("\n## 关系\n\n")
		for _, r := range relations {
			fmt.Fprintf(&b, "- `%s(%s)` → `%s(%s)`\n", r.Table, strings.Join(r.Columns, ", "), r.ParentTable, strings.Join(r.ParentColumns, ", "))
		}
	}
	return b.String()
}

func (d *richDocs) aiIndexMarkdown() string {
	var b strings.Builder
	b.WriteString("# AI 上下文索引\n\n")
	b.WriteString("> 将对应服务的上下文包交给编码助手，再开始修改业务实现。\n\n")
	if len(d.Services) == 0 {
		b.WriteString("_未定义服务。_\n")
		return b.String()
	}
	rows := make([][]string, 0, len(d.Services))
	for _, s := range d.Services {
		rows = append(rows, []string{"`" + s.FullName + "`", s.Domain, s.DeploymentUnit, s.Summary})
	}
	b.WriteString(mdTable([]string{"服务", "域", "部署单元", "说明"}, rows))
	return b.String()
}
