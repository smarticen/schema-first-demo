package sftopology

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// Reference is the descriptor-derived part of the documentation reference.
// It is built from Protobuf source information only; no application runtime,
// database connection or generated project is required.
type Reference struct {
	Operations []archir.Operation `json:",omitempty"`
	Services   []*Service
	Models     map[string][]Field
	Errors     []Error
	Events     []Event
	Config     []Config
	PII        []PII
	RBAC       []RBAC
}

type Service struct {
	Cell            *archir.Cell
	FullName        string
	Name            string
	Slug            string
	Source          string
	Domain          string
	Owner           string
	Summary         string
	DeploymentUnit  string
	Internal        bool
	DependsOn       []string
	ConsumesEvents  []string
	SubscribedEvent string `json:",omitempty"`
	Meta            map[string]string
	Methods         []Method
}

type Method struct {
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
	Request     []Field
	Response    []Field
}

type Field struct {
	JSONName    string
	Required    bool
	Constraints []string `json:",omitempty"`
	Name        string
	Type        string
	Comment     string
	PII         bool
	Filterable  bool
	Sortable    bool
	Immutable   bool
	Unique      bool
	Index       bool
	Column      string
	SQLType     string
}

type Error struct {
	Code       string
	HTTPStatus uint32
	Message    string
	Retryable  bool
	I18nKey    string
}

type Event struct {
	Name      string
	Producers []string
	Consumers []string
}

type Config struct {
	Key     string
	Type    string
	Comment string
}

type PII struct {
	Field      string
	Type       string
	Protection string
}

type RBAC struct {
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

func sfRichFields(md protoreflect.MessageDescriptor) []Field {
	if md == nil {
		return nil
	}
	fields := make([]Field, 0, md.Fields().Len())
	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		facts := sfopts.InspectField(fd)
		rf := Field{
			JSONName: facts.JSONName, Required: facts.Required, Constraints: fieldConstraints(facts), Immutable: facts.Immutable,
			Name:    string(fd.Name()),
			Type:    sfFieldType(fd),
			Comment: descriptorComment(fd),
		}
		if fo, ok := sfopts.GetFieldContractOptions(fd); ok {
			rf.PII = fo.Pii
			rf.Filterable = fo.Filterable
			rf.Sortable = fo.Sortable
			rf.Unique = fo.Unique
			rf.Index = fo.Index
			rf.Column = fo.Column
			rf.SQLType = fo.SqlType
		}
		fields = append(fields, rf)
	}
	return fields
}

// ProjectReference uses the same validated graph as the topology artifacts.
// The descriptor registry also resolves imported port and channel messages.
func ProjectReference(gen *protogen.Plugin, arch *archir.Architecture) (*Reference, error) {
	var files protoregistry.Files
	inputs := slices.Clone(gen.Files)
	slices.SortFunc(inputs, func(a, b *protogen.File) int {
		return strings.Compare(a.Desc.Path(), b.Desc.Path())
	})
	for _, file := range inputs {
		if err := files.RegisterFile(file.Desc); err != nil {
			return nil, err
		}
	}
	docs := &Reference{Models: make(map[string][]Field), Operations: arch.InputOperations()}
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
	events := map[string]*Event{}
	eventFor := func(name string) *Event {
		if e, ok := events[name]; ok {
			return e
		}
		e := &Event{Name: name}
		events[name] = e
		return e
	}
	seenSlugs := map[string]bool{}
	configSeen := map[string]bool{}
	piiSeen := map[string]bool{}

	for _, file := range inputs {
		fd := file.Desc
		source := strings.ReplaceAll(fd.Path(), "\\", "/")
		if docSkipFile(source) {
			continue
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
			rs := &Service{
				Cell: cell, FullName: cell.FullName, Name: cell.ShortName, Source: source,
				Domain: cell.Domain, Owner: cell.Owner, Summary: cell.Summary, Internal: cell.Internal,
				DeploymentUnit: cell.Deployment.Unit, DependsOn: slices.Clone(cell.DependsOn),
				ConsumesEvents: slices.Clone(cell.ConsumesEvents), Meta: cell.Meta,
			}
			if port := arch.LocalSubscription(cell); port != nil {
				rs.SubscribedEvent = port.MessageType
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
			rs.DependsOn = slices.Compact(rs.DependsOn)
			rs.ConsumesEvents = slices.Compact(rs.ConsumesEvents)

			for j := 0; j < sd.Methods().Len(); j++ {
				md := sd.Methods().Get(j)
				m := Method{
					Name:    string(md.Name()),
					Comment: descriptorComment(md),
					Input:   string(md.Input().FullName()),
					Output:  string(md.Output().FullName()),
				}
				if hr, ok := sfopts.GetHTTPRule(md); ok {
					m.HTTPMethod, m.HTTPPath = hr.Method, hr.Path
				}
				port, _ := sfopts.GetPortOptions(md)
				m.EmitsEvents = slices.Clone(port.GetEmitsEvents())
				m.Meta = port.GetMeta()
				if mo := port.GetPolicy(); mo != nil {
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
				}
				m.Request = sfRichFields(md.Input())
				m.Response = sfRichFields(md.Output())
				record(md.Input())
				record(md.Output())
				rs.Methods = append(rs.Methods, m)
			}
			docs.Services = append(docs.Services, rs)

			for _, ev := range rs.ConsumesEvents {
				eventFor(ev).Consumers = append(eventFor(ev).Consumers, rs.FullName)
			}
			for _, m := range rs.Methods {
				for _, ev := range m.EmitsEvents {
					eventFor(ev).Producers = append(eventFor(ev).Producers, rs.FullName+"."+m.Name)
				}
				if rs.Internal {
					continue
				}
				row := RBAC{Service: rs.Name, RPC: m.Name, Route: "—", Auth: "未声明", Cache: "—", RateLimit: "—", Idempotent: m.Idempotent, Audit: m.AuditLog}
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

		// Buf supplies module-relative paths for configuration inputs.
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
							docs.Config = append(docs.Config, Config{Key: key, Type: sfFieldType(fld), Comment: comment})
						}
					}
					if fo, ok := sfopts.GetFieldContractOptions(fld); ok && fo.Pii {
						fieldName := string(md.FullName()) + "." + string(fld.Name())
						if !piiSeen[fieldName] {
							piiSeen[fieldName] = true
							docs.PII = append(docs.PII, PII{Field: fieldName, Type: sfFieldType(fld), Protection: "自动脱敏（sf policy）"})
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
				eo, hasMeta := sfopts.GetErrorContractOptions(ev)
				if !hasStatus && !hasMeta {
					continue
				}
				re := Error{Code: string(ev.Name()), HTTPStatus: status}
				if eo != nil {
					re.Message = eo.Message
					re.Retryable = eo.Retryable
					re.I18nKey = eo.I18NKey
				}
				docs.Errors = append(docs.Errors, re)
			}
		}
	}

	sort.Slice(docs.Services, func(i, j int) bool { return docs.Services[i].FullName < docs.Services[j].FullName })
	sort.Slice(docs.Errors, func(i, j int) bool { return docs.Errors[i].Code < docs.Errors[j].Code })
	sort.Slice(docs.Config, func(i, j int) bool { return docs.Config[i].Key < docs.Config[j].Key })
	sort.Slice(docs.PII, func(i, j int) bool { return docs.PII[i].Field < docs.PII[j].Field })
	for _, e := range events {
		sort.Strings(e.Producers)
		sort.Strings(e.Consumers)
		e.Consumers = slices.Compact(e.Consumers)
		e.Producers = slices.Compact(e.Producers)
		docs.Events = append(docs.Events, *e)
	}
	sort.Slice(docs.Events, func(i, j int) bool { return docs.Events[i].Name < docs.Events[j].Name })
	return docs, nil
}
