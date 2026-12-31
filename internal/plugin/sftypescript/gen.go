// Package sftypescript complements protoc-gen-es with an application-level
// index. Protobuf-ES owns all message types, descriptors and serialization.
package sftypescript

import (
	"encoding/json"
	"flag"
	"fmt"
	"sort"
	"strings"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/pluginpb"
)

func Run() error {
	var flags flag.FlagSet
	dir := flags.String("dir", "", "template override directory")
	server := flags.Bool("server", false, "also emit Node service handlers and registry")
	db := flags.String("db", "sqlite", "Node storage: none, sqlite, postgres or mysql")
	return plugin.RunPortable(protogen.Options{ParamFunc: flags.Set}, func(gen *protogen.Plugin) error {
		return generateWithDatabase(gen, *dir, *server, *db)
	})
}

type service struct {
	Name, FullName, Module string
	Methods                []method
	Hosted                 bool
}
type method struct {
	Name, Operation string
	Stream          bool
}

type model struct {
	FieldBehavior                      bool
	BehaviorModule, BehaviorEnumModule string
	MaskedUpdates, StreamPaths         map[string]string
	Services                           []service
	Resources                          []*resourceModel
	Policies                           string
	RoleGrants                         string
	Faults                             string
	Cells                              []nodeCell
	Kernels                            []nodeCell
	Pipelines                          bool
	Sharded                            bool
}

// Policy uses the time units of the source schema, independent of Go
// time.Duration and the JavaScript timers serving a particular request.
type Policy struct {
	Public                bool     `json:"public"`
	Permissions           []string `json:"permissions"`
	Roles                 []string `json:"roles"`
	ScopeField            string   `json:"scopeField"`
	TimeoutMS             uint32   `json:"timeoutMs"`
	Idempotent            bool     `json:"idempotent"`
	RateLimit             uint32   `json:"requestsPerMinute"`
	RateScope             string   `json:"rateScope"`
	AuditLog              bool     `json:"auditLog"`
	CacheTtlSeconds       uint32   `json:"cacheTtlSeconds"`
	CacheKeyFields        []string `json:"cacheKeyFields"`
	InvalidatesCache      bool     `json:"invalidatesCache"`
	Transaction           string   `json:"transaction,omitempty"`
	RetryMaxAttempts      uint32   `json:"retryMaxAttempts,omitempty"`
	RetryInitialBackoffMS uint32   `json:"retryInitialBackoffMs,omitempty"`
	RetryMaxBackoffMS     uint32   `json:"retryMaxBackoffMs,omitempty"`
	CompensationMethod    string   `json:"compensationMethod,omitempty"`
}

// Fault identifies a top-level application enum value and its portable
// error contract. Reason preserves Protobuf's first-name rule for aliases.
type Fault struct {
	Enum       string `json:"enum"`
	Name       string `json:"name"`
	Reason     string `json:"reason"`
	Number     int32  `json:"number"`
	Status     uint32 `json:"status"`
	GRPCCode   uint32 `json:"grpcCode"`
	Message    string `json:"message"`
	I18nKey    string `json:"i18nKey"`
	Retryable  bool   `json:"retryable"`
	FaultClass int32  `json:"faultClass"`
}

func methodPolicy(m protoreflect.MethodDescriptor, hasCache bool) Policy {
	port, _ := sfopts.GetPortOptions(m)
	opts := port.GetPolicy()
	retry := opts.GetRetry()
	auth, rate := opts.GetAuth(), opts.GetRateLimit()
	return Policy{
		Public: auth == nil || auth.Public, Permissions: append([]string{}, auth.GetPermissions()...),
		Roles: append([]string{}, auth.GetRoles()...), ScopeField: auth.GetScopeField(),
		InvalidatesCache: sfopts.InvalidatesCache(hasCache, m, opts),
		CacheTtlSeconds:  opts.GetCache().GetTtlSeconds(), CacheKeyFields: append([]string{}, opts.GetCache().GetKeyFields()...),
		TimeoutMS: opts.GetTimeoutMs(), Idempotent: opts.GetIdempotent(),
		Transaction: opts.GetTransaction(), RetryMaxAttempts: retry.GetMaxAttempts(),
		RetryInitialBackoffMS: retry.GetInitialBackoffMs(), RetryMaxBackoffMS: retry.GetMaxBackoffMs(),
		CompensationMethod: opts.GetCompensationMethod(),
		RateLimit:          rate.GetRequestsPerMinute(), RateScope: rate.GetScope(), AuditLog: opts.GetAuditLog(),
	}
}

// Generate creates one deterministic, transport-independent service index.
// The same short service name may appear in more than one protobuf package.
func Generate(gen *protogen.Plugin, overrideDir string) error {
	return generate(gen, overrideDir, false)
}

func generate(gen *protogen.Plugin, overrideDir string, node bool) error {
	return generateWithDatabase(gen, overrideDir, node, "sqlite")
}

func generateWithDatabase(gen *protogen.Plugin, overrideDir string, node bool, db string) error {
	fallback := sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO
	if node {
		fallback = sfarchv2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	}
	plan, err := Prepare(gen, fallback, db)
	if err != nil {
		return err
	}
	return plan.Render(overrideDir, false)
}

// Render optionally places each ordinary Node RPC in its own editable file.
func (plan *Plan) Render(overrideDir string, splitRPCs bool) error {
	gen, node, db := plan.gen, plan.node, plan.db
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
	arch, specs, services := plan.Arch, plan.Resources, plan.Services
	data := model{MaskedUpdates: make(map[string]string), StreamPaths: make(map[string]string)}
	symbols := make(exports)
	starters := make(map[string]*resourceModel, len(specs))

	policies := make(map[string]Policy)
	faults := []Fault{}
	for _, f := range gen.Files {
		if option := sfopts.FieldBehavior(f.Desc); option != nil {
			data.FieldBehavior = true
			data.BehaviorModule = modulePath(option.ParentFile())
			data.BehaviorEnumModule = modulePath(option.Enum().ParentFile())
		}
		if !f.Generate {
			continue
		}
		// Kratos and sf _plugin errors generate top-level enum helpers.
		// Protobuf-ES enum ordinals use the same first-name rule for aliases.
		for _, e := range f.Enums {
			for _, v := range e.Values {
				reason, ok := codegen.ProjectErrorReason(e, v)
				if !ok {
					continue
				}
				value := e.Desc.Values().ByNumber(v.Desc.Number())
				faults = append(faults, Fault{
					Enum: string(e.Desc.FullName()), Name: string(v.Desc.Name()), Reason: string(value.Name()),
					Number: int32(v.Desc.Number()), Status: reason.HTTPStatus, GRPCCode: reason.GRPCCode,
					Message: reason.Message, I18nKey: reason.I18nKey, Retryable: reason.Retryable, FaultClass: reason.FaultClass,
				})
			}
		}
		for _, svc := range f.Services {
			full := string(svc.Desc.FullName())
			hosted, ok := services.hosted[full]
			if !ok {
				continue
			}
			path := sdkModule(f.Desc)
			if full == "__proto__" {
				return fmt.Errorf("%s: service name conflicts with a JavaScript object key", full)
			}
			model := service{Name: symbols.name(svc.Desc), FullName: full, Module: path, Hosted: hosted}
			hasCache := sfopts.CachesResponses(svc.Desc)
			methods := make(map[string]string)
			for _, m := range svc.Methods {
				if field := codegen.MaskedResource(m.Input.Desc); field != "" {
					data.MaskedUpdates[string(m.Input.Desc.FullName())] = field
				}
				name := string(m.Desc.Name())
				local := codegen.ESMethod(name)
				if local == "__proto__" {
					return fmt.Errorf("%s: method name conflicts with a JavaScript object key", m.Desc.FullName())
				}
				if other, ok := methods[local]; ok {
					return fmt.Errorf("%s: RPCs %s and %s both map to Protobuf-ES method %q", full, other, name, local)
				}
				methods[local] = name
				op := "/" + full + "/" + name
				if rule, ok := sfopts.GetHTTPRule(m.Desc); ok && m.Desc.IsStreamingClient() && m.Desc.IsStreamingServer() {
					data.StreamPaths[op] = rule.Path
				}
				policies[op] = methodPolicy(m.Desc, hasCache)
				model.Methods = append(model.Methods, method{Name: local, Operation: op, Stream: m.Desc.IsStreamingServer()})
			}
			data.Services = append(data.Services, model)
		}
	}
	sort.Slice(data.Services, func(i, j int) bool { return data.Services[i].FullName < data.Services[j].FullName })
	raw, err := json.MarshalIndent(policies, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal RPC policies: %w", err)
	}
	data.Policies = string(raw)

	// A list of Map entries keeps names like "__proto__" as ordinary data.
	// Both backends use the same closure, including multiple inheritance.
	entries := make([][2]any, 0, len(arch.RoleSet.Roles))
	for _, role := range arch.RoleSet.Roles {
		entries = append(entries, [2]any{role.Name, map[string][]string{
			"roles": role.EffectiveRoles, "permissions": append([]string{}, role.EffectivePermissions...),
		}})
	}
	raw, err = json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("marshal role grants: %w", err)
	}
	data.RoleGrants = string(raw)

	sort.Slice(faults, func(i, j int) bool {
		if faults[i].Enum == faults[j].Enum {
			return faults[i].Name < faults[j].Name
		}
		return faults[i].Enum < faults[j].Enum
	})
	raw, err = json.MarshalIndent(faults, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal error contracts: %w", err)
	}
	data.Faults = string(raw)
	render := func(template, path string, value any) error {
		src, err := codegen.RenderTemplate(overrideDir, template, value)
		if err != nil {
			return err
		}
		_, err = gen.NewGeneratedFile(path, "").Write(src)
		return err
	}
	if err := render("web/sdk.ts.tmpl", "sdk.ts", data); err != nil {
		return err
	}
	if len(plan.views.Views)+len(plan.views.Commands) > 0 {
		if err := render("web/views.ts.tmpl", "views.ts", plan.views); err != nil {
			return err
		}
	}
	// Keep the React adapter off the SDK import path. A command-only project
	// needs the shared controls but no generated routes or application shell.
	if len(plan.pages)+len(plan.views.Commands) > 0 {
		controls, err := codegen.RenderTemplate(overrideDir, "web/pages/controls.tsx.tmpl", plan.pages)
		if err != nil {
			return err
		}
		if len(plan.views.Commands) > 0 {
			forms, err := codegen.RenderTemplate(overrideDir, "web/pages/commands.tsx.tmpl", plan.views.Commands)
			if err != nil {
				return err
			}
			controls = append(controls, forms...)
		}
		if _, err := gen.NewGeneratedFile("pages/controls.tsx", "").Write(controls); err != nil {
			return err
		}
	}
	if pages := plan.pages; len(pages) > 0 {
		if err := render("web/pages/app.tsx.tmpl", "pages/App.tsx", pages); err != nil {
			return err
		}
		for _, page := range pages {
			if err := render("web/pages/resource.tsx.tmpl", "pages/"+page.Name+".tsx", page); err != nil {
				return err
			}
		}
	}
	if len(specs) > 0 {
		for _, spec := range specs {
			svc := arch.CellByFullName[spec.FullName].Descriptor()
			item, err := resourceBinding(svc, spec, symbols, node)
			if err != nil {
				return fmt.Errorf("%s sf.starter=crud: %w", spec.FullName, err)
			}
			if node {
				// Remote deployments use Atlas. Their offline tests run
				// SQLite fixtures independent of application DDL overrides.
				sqliteDir := ""
				if db == "sqlite" {
					sqliteDir = overrideDir
				}
				sql, err := item.InitialSQLiteMigration(sqliteDir)
				if err != nil {
					return err
				}
				item.Schema = string(sql)
			}
			starters[spec.FullName] = item
			data.Resources = append(data.Resources, item)
		}
		resources := resourceSet{Resources: data.Resources, Dialect: db}
		if err := render("web/resource.ts.tmpl", "resource.ts", resources); err != nil {
			return err
		}
		if node {
			if db != "sqlite" {
				if err := render("node/node_resource_driver.ts.tmpl", "__sf_node/gen/resource_driver.ts", resources); err != nil {
					return err
				}
			}
			if err := render("node/node_resource_sql.ts.tmpl", "__sf_node/gen/resource_sql.ts", resources); err != nil {
				return err
			}
		}
	}
	if !node {
		return nil
	}
	var hosted []service
	for _, svc := range data.Services {
		if svc.Hosted {
			hosted = append(hosted, svc)
		}
	}
	data.Services = hosted
	cells, warnings := nodeCells(gen.Files, arch)
	data.Cells = cells
	data.indexKernels()
	for _, cell := range data.Kernels {
		data.Sharded = data.Sharded || cell.Shards > 0
		if err := render("node/node_kernel.ts.tmpl", "__sf_node/cells/"+cell.FullName+".ts", cell); err != nil {
			return err
		}
	}
	if len(warnings) != 0 {
		gen.NewGeneratedFile("__sf_node/warnings.txt", "").P(strings.Join(warnings, "\n"))
	}
	if len(cells) != 0 {
		if data.Pipelines {
			if err := render("node/node_pipeline.ts.tmpl", "__sf_node/gen/pipeline.ts", data); err != nil {
				return err
			}
		}
		for _, file := range []string{"cells", "cell_runtime", "cell_contract.test"} {
			if err := render("node/node_"+file+".ts.tmpl", "__sf_node/gen/"+file+".ts", data); err != nil {
				return err
			}
		}
		if err := render("node/node_cell_tests.mjs.tmpl", "__sf_node/test/server.cells.test.mjs", data); err != nil {
			return err
		}
	}
	if err := render("node/node_validation.ts.tmpl", "__sf_node/gen/validation.ts", data); err != nil {
		return err
	}
	if err := render("node/node_registry.ts.tmpl", "__sf_node/gen/registry.ts", data); err != nil {
		return err
	}
	for _, svc := range data.Services {
		path := "__sf_node/handlers/" + svc.FullName + ".ts"
		template, value := "node/node_handler.ts.tmpl", any(svc)
		starter := starters[svc.FullName]
		if starter != nil {
			starter.Methods = starter.customMethods(svc.Methods)
			svc.Methods = starter.Methods
			template, value = "node/node_resource_handler.ts.tmpl", starter
		}
		if splitRPCs && len(svc.Methods) != 0 {
			if starter != nil {
				starter.Split = true
			} else {
				template = "node/node_router.ts.tmpl"
			}
			for _, m := range svc.Methods {
				data := struct {
					FullName string
					method
				}{svc.FullName, m}
				name := "__sf_node/handlers/" + svc.FullName + "/rpc_" + m.Name + ".ts"
				if err := render("node/node_method.ts.tmpl", name, data); err != nil {
					return err
				}
			}
		}
		if err := render(template, path, value); err != nil {
			return err
		}
	}
	return nil
}
