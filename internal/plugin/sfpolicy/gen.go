// Package sfpolicy is the built-in multicall protoc plugin (`sf _plugin policy`)
// that emits self-contained Kratos v3 policy middlewares and PII redactors directly
// from (sf.v1.method) and (sf.v1.field) Protobuf options.
// Generated code depends ONLY on mature open-source libraries (zero custom runtime lock-in).
package sfpolicy

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"strconv"
	"text/template"

	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"
)

//go:embed policy.go.tmpl
var policyTemplateSrc string

var policyTemplate = template.Must(
	template.New("policy.go.tmpl").Funcs(template.FuncMap{
		"ident":     func(string, string) string { return "" },
		"quote":     strconv.Quote,
		"goStrings": func(s []string) string { return fmt.Sprintf("%#v", s) },
	}).Parse(policyTemplateSrc),
)

// Run executes the plugin over stdin/stdout via protogen.
func Run() error {
	protogen.Options{}.Run(Generate)
	return nil
}

// Generate emits <file>_policy.pb.go for any proto file containing sf.v1.method or sf.v1.field.pii options.
func Generate(gen *protogen.Plugin) error {
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
	if err := plugin.ValidateSchemas(gen); err != nil {
		return err
	}
	files := plugin.Files(gen)
	rbac, err := generateRBAC(gen, files)
	if err != nil {
		return err
	}
	names := plugin.NewGoNames(gen)
	for _, f := range files {
		if err := sfopts.ValidateLocalOptions(f.Desc); err != nil {
			return err
		}
		view, err := buildPolicyFileView(f, rbac, names)
		if err != nil {
			return err
		}
		if len(view.Services) == 0 && len(view.Redactors) == 0 {
			continue
		}
		filename, err := names.File(f, "_policy.pb.go")
		if err != nil {
			return err
		}
		g := gen.NewGeneratedFile(filename, f.GoImportPath)
		resolveViewIdents(g, &view)
		src, err := renderPolicyFile(g, view)
		if err != nil {
			return fmt.Errorf("%s: %w", filename, err)
		}
		if _, err := g.Write(src); err != nil {
			return err
		}
	}
	return nil
}

func buildPolicyFileView(f *protogen.File, rbac protogen.GoImportPath, names *plugin.GoNames) (policyFileView, error) {
	view := policyFileView{
		SourcePath:  f.Desc.Path(),
		PackageName: string(f.GoPackageName),
		RBACImport:  string(rbac),
	}
	for _, msg := range piiMessages(f.Messages) {
		funcName := "Redact" + msg.GoIdent.GoName
		if err := names.Declare(f, msg.Desc.FullName(), funcName); err != nil {
			return policyFileView{}, err
		}
		view.Redactors = append(view.Redactors, redactorView{
			FuncName:  funcName,
			ident:     msg.GoIdent,
			RedactMap: redactionMap(msg),
		})
	}
	for _, svc := range f.Services {
		sv := servicePolicyView{Name: svc.GoName}
		hasCache := sfopts.CachesResponses(svc.Desc)
		seenAudit := map[protogen.GoIdent]bool{}
		for _, m := range svc.Methods {
			mo, ok := sfopts.EffectiveMethodOptions(m.Desc)
			if !ok {
				if !hasCache {
					continue
				}
				mo = &sfopts.MethodOptions{}
			}
			port, _ := sfopts.GetPortOptions(m.Desc)
			wf := port.GetPolicy()
			mv := methodPolicyView{
				Op:                 "/" + string(svc.Desc.FullName()) + "/" + string(m.Desc.Name()),
				Public:             true,
				Invalidates:        sfopts.InvalidatesCache(hasCache, m.Desc, mo),
				ClientStream:       m.Desc.IsStreamingClient(),
				Idempotent:         mo.Idempotent,
				AuditLog:           mo.AuditLog,
				TimeoutMS:          mo.TimeoutMs,
				Transaction:        mo.Transaction,
				CompensationMethod: wf.GetCompensationMethod(),
			}
			if r := wf.GetRetry(); r != nil {
				mv.HasRetry = true
				mv.RetryMaxAttempts = r.MaxAttempts
				mv.RetryInitialBackoffMS = r.InitialBackoffMs
				mv.RetryMaxBackoffMS = r.MaxBackoffMs
			}
			if mo.Auth != nil {
				view.NeedAuth = true
				mv.Public = mo.Auth.Public
				mv.Permissions = mo.Auth.Permissions
				mv.Roles = mo.Auth.Roles
				mv.ScopeField = mo.Auth.ScopeField
				if mo.Auth.ScopeField != "" {
					view.NeedScope = true
				}
			}
			if mo.RateLimit != nil && mo.RateLimit.RequestsPerMinute > 0 {
				view.NeedRL = true
				mv.RateLimitPerMinute = int(mo.RateLimit.RequestsPerMinute)
				mv.RateLimitScope = mo.RateLimit.Scope
			}
			if mo.Cache != nil && mo.Cache.TtlSeconds > 0 {
				view.NeedCache = true
				mv.CacheTTLSeconds = mo.Cache.TtlSeconds
				mv.CacheKeyFields = mo.Cache.KeyFields
			}
			if mo.Idempotent {
				view.NeedIdem = true
			}
			if mo.AuditLog {
				view.NeedAudit = true
				if messageHasPII(m.Input) && !seenAudit[m.Input.GoIdent] {
					seenAudit[m.Input.GoIdent] = true
					ac := auditCaseView{
						ident: m.Input.GoIdent,
						Local: m.Input.Desc.ParentFile().Path() == f.Desc.Path(),
					}
					if ac.Local {
						ac.Redactor = "Redact" + m.Input.GoIdent.GoName
					} else {
						// Imported .proto files may have only protoc-gen-go output.
						ac.RedactMap = redactionMap(m.Input)
					}
					sv.AuditCases = append(sv.AuditCases, ac)
				}
			}
			if mo.TimeoutMs > 0 {
				view.NeedTimeout = true
			}
			sv.Methods = append(sv.Methods, mv)
		}
		if len(sv.Methods) == 0 {
			continue
		}
		svcName := svc.GoName
		principalType := svcName + "Principal"
		if err := names.Declare(f, svc.Desc.FullName(),
			svcName+"MethodPolicy", principalType, svcName+"AuthFunc", svcName+"PolicyConfig",
			"ContextWith"+principalType, principalType+"FromContext", svcName+"Policies", "New"+svcName+"Middleware",
		); err != nil {
			return policyFileView{}, err
		}
		view.Services = append(view.Services, sv)
	}
	view.NeedHash = view.NeedIdem || view.NeedCache
	view.NeedPolicy = view.NeedAuth || view.NeedRL || view.NeedCache || view.NeedIdem || view.NeedAudit || view.NeedTimeout || view.NeedScope
	view.NeedPrincipal = view.NeedAuth || view.NeedRL || view.NeedAudit || view.NeedCache || view.NeedIdem
	view.UnusedTr = !view.NeedAuth && !view.NeedRL && !view.NeedCache && !view.NeedIdem && !view.NeedAudit && !view.NeedTimeout
	return view, nil
}

func resolveViewIdents(g *protogen.GeneratedFile, view *policyFileView) {
	for i := range view.Redactors {
		view.Redactors[i].MsgType = g.QualifiedGoIdent(view.Redactors[i].ident)
	}
	for i := range view.Services {
		for j := range view.Services[i].AuditCases {
			view.Services[i].AuditCases[j].MsgType = g.QualifiedGoIdent(view.Services[i].AuditCases[j].ident)
		}
	}
}

func renderPolicyFile(g *protogen.GeneratedFile, view policyFileView) ([]byte, error) {
	tmpl, err := policyTemplate.Clone()
	if err != nil {
		return nil, fmt.Errorf("clone template: %w", err)
	}
	tmpl.Funcs(template.FuncMap{
		"ident": func(pkg, name string) string {
			return g.QualifiedGoIdent(protogen.GoImportPath(pkg).Ident(name))
		},
	})
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, view); err != nil {
		return nil, fmt.Errorf("render template: %w", err)
	}
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated code: %w", err)
	}
	return formatted, nil
}

type policyFileView struct {
	SourcePath  string
	PackageName string
	RBACImport  string
	Redactors   []redactorView
	Services    []servicePolicyView

	NeedAuth      bool
	NeedScope     bool
	NeedRL        bool
	NeedCache     bool
	NeedIdem      bool
	NeedAudit     bool
	NeedTimeout   bool
	NeedHash      bool
	NeedPolicy    bool
	NeedPrincipal bool
	UnusedTr      bool
}

type redactorView struct {
	FuncName  string
	ident     protogen.GoIdent
	MsgType   string
	RedactMap string
}

type servicePolicyView struct {
	Name       string
	Methods    []methodPolicyView
	AuditCases []auditCaseView
}

type auditCaseView struct {
	ident     protogen.GoIdent
	MsgType   string
	Local     bool
	Redactor  string
	RedactMap string
}

type methodPolicyView struct {
	Op                    string
	Public                bool
	Permissions           []string
	Roles                 []string
	ScopeField            string
	RateLimitPerMinute    int
	RateLimitScope        string
	CacheTTLSeconds       uint32
	CacheKeyFields        []string
	Invalidates           bool
	ClientStream          bool
	Idempotent            bool
	AuditLog              bool
	TimeoutMS             uint32
	Transaction           string
	HasRetry              bool
	RetryMaxAttempts      uint32
	RetryInitialBackoffMS uint32
	RetryMaxBackoffMS     uint32
	CompensationMethod    string
}
