// Package sfdocs is the built-in Schema-First documentation, LikeC4, Mermaid, and AI Context generator
// (invoked via `sf _plugin docs`).
package sfdocs

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"schema-first-demo/internal/ir"
	"schema-first-demo/internal/meta"

	"google.golang.org/protobuf/compiler/protogen"
)

type svcInfo struct {
	file *protogen.File
	svc  *protogen.Service
	sm   *meta.ServiceMeta
}

func Run() error {
	protogen.Options{}.Run(func(gen *protogen.Plugin) error {
		var services []svcInfo
		var rbacRows, errorRows, eventRows, configRows, piiRows []string
		c4Services := map[string]string{}
		protoIR := ir.ProtoIR{
			Services:     []ir.ServiceIR{},
			ConfigFields: []ir.ConfigFieldIR{},
			Errors:       []ir.ErrorIR{},
			Events:       []ir.EventIR{},
			PIIFields:    []ir.PIIFieldIR{},
		}

		for _, f := range gen.Files {
			if !f.Generate {
				continue
			}
			for _, svc := range f.Services {
				sm, _ := meta.GetServiceMeta(svc.Desc)
				if sm == nil {
					sm = &meta.ServiceMeta{DeploymentUnit: "monolith"}
				}
				services = append(services, svcInfo{file: f, svc: svc, sm: sm})
				c4Services[string(svc.Desc.FullName())] = c4ID(string(svc.Desc.FullName()))
			}
			for _, e := range f.Enums {
				for _, ev := range e.Values {
					if em, ok := meta.GetErrorMeta(ev.Desc); ok {
						errorRows = append(errorRows, fmt.Sprintf(
							"| `%s` | `%d` | `%s` | `%t` | %s | `%s` |",
							ev.Desc.Name(), em.HTTPStatus, em.ConnectCode, em.Retryable, em.DefaultMessage, em.I18nKey,
						))
						protoIR.Errors = append(protoIR.Errors, ir.ErrorIR{
							Code:           string(ev.Desc.Name()),
							HTTPStatus:     int(em.HTTPStatus),
							ConnectCode:    em.ConnectCode,
							Retryable:      em.Retryable,
							I18nKey:        em.I18nKey,
							DefaultMessage: em.DefaultMessage,
						})
					}
				}
			}
			for _, msg := range f.Messages {
				if strings.HasPrefix(string(msg.Desc.FullName()), "config.v1.") {
					for _, fld := range msg.Fields {
						comment := meta.CleanComment(string(fld.Comments.Leading))
						if comment == "" {
							comment = "-"
						}
						rule := meta.HasValidateRule(fld.Desc)
						if rule == "" {
							rule = "-"
						}
						configRows = append(configRows, fmt.Sprintf(
							"| `%s.%s` | `%s` | `%s` | %s |",
							msg.Desc.Name(), fld.Desc.Name(), fieldTypeLabel(fld), rule, comment,
						))
						if fld.Desc.Message() == nil {
							prefix := strings.TrimSuffix(string(msg.Desc.Name()), "Config")
							envKey := strings.ToUpper(prefix + "_" + string(fld.Desc.Name()))
							envKey = strings.ReplaceAll(envKey, ".", "_")
							lowerHint := strings.ToLower(string(fld.Desc.Name()) + " " + comment)
							isSecret := strings.Contains(lowerHint, "secret") ||
								strings.Contains(lowerHint, "password") ||
								strings.Contains(lowerHint, "token") ||
								strings.Contains(lowerHint, "api_key") ||
								strings.Contains(lowerHint, "signing_key")
							protoIR.ConfigFields = append(protoIR.ConfigFields, ir.ConfigFieldIR{
								Message:    string(msg.Desc.Name()),
								Field:      string(fld.Desc.Name()),
								EnvKey:     envKey,
								Type:       fieldTypeLabel(fld),
								Validation: rule,
								Comment:    comment,
								Secret:     isSecret,
							})
						}
					}
				}
				for _, fld := range msg.Fields {
					if fm, ok := meta.GetFieldMeta(fld.Desc); ok && fm.PII {
						piiRows = append(piiRows, fmt.Sprintf("| `%s.%s` | `%s` | Auto-masked via `Redact%s` |",
							msg.Desc.FullName(), fld.Desc.Name(), fm.DBRef, msg.GoIdent.GoName))
						protoIR.PIIFields = append(protoIR.PIIFields, ir.PIIFieldIR{
							ProtoField: string(msg.Desc.FullName()) + "." + string(fld.Desc.Name()),
							DBRef:      fm.DBRef,
						})
					}
				}
			}
		}

		sort.Slice(services, func(i, j int) bool { return services[i].svc.Desc.FullName() < services[j].svc.Desc.FullName() })
		sort.Strings(errorRows)
		sort.Strings(piiRows)
		sort.Slice(protoIR.Errors, func(i, j int) bool { return protoIR.Errors[i].Code < protoIR.Errors[j].Code })
		sort.Slice(protoIR.PIIFields, func(i, j int) bool { return protoIR.PIIFields[i].ProtoField < protoIR.PIIFields[j].ProtoField })

		var public []svcInfo
		for _, si := range services {
			svcEntry := ir.ServiceIR{
				DependsOn:      si.sm.DependsOn,
				Name:           string(si.svc.Desc.Name()),
				FullName:       string(si.svc.Desc.FullName()),
				Domain:         strings.ToLower(strings.TrimSuffix(string(si.svc.Desc.Name()), "Service")),
				Summary:        si.sm.Summary,
				DeploymentUnit: si.sm.DeploymentUnit,
				Methods:        []ir.MethodIR{},
			}
			if si.sm.Internal {
				for _, m := range si.svc.Methods {
					svcEntry.Methods = append(svcEntry.Methods, ir.MethodIR{Name: m.GoName})
				}
				protoIR.Modules = append(protoIR.Modules, svcEntry)
				continue
			}
			public = append(public, si)
			generateServiceDoc(gen, si)
			generateAIContextPack(gen, si)
			for _, m := range si.svc.Methods {
				mm, _ := meta.GetMethodMeta(m.Desc)
				hr, _ := meta.GetHTTPRule(m.Desc)
				httpLabel := "-"
				mIR := ir.MethodIR{
					Name: string(m.Desc.Name()),
				}
				if hr != nil {
					httpLabel = fmt.Sprintf("`%s %s`", hr.Method, hr.Path)
					mIR.HTTPMethod = hr.Method
					mIR.HTTPPath = hr.Path
				}
				authLabel := "**DENY (missing!)**"
				if mm != nil && mm.Auth != nil {
					if mm.Auth.Public {
						authLabel = "PUBLIC"
						mIR.Public = true
					} else if len(mm.Auth.Permissions) > 0 {
						authLabel = "`" + strings.Join(mm.Auth.Permissions, "`, `") + "`"
						mIR.Permissions = append([]string(nil), mm.Auth.Permissions...)
					}
				}
				cacheLabel, rlLabel, idemLabel, auditLabel := "-", "-", "no", "no"
				if mm != nil {
					if mm.Cache != nil && mm.Cache.TTLSeconds > 0 {
						cacheLabel = fmt.Sprintf("%ds", mm.Cache.TTLSeconds)
						mIR.CacheTTL = int(mm.Cache.TTLSeconds)
					}
					if mm.RateLimit != nil && mm.RateLimit.RequestsPerMinute > 0 {
						rlLabel = fmt.Sprintf("%d/min (%s)", mm.RateLimit.RequestsPerMinute, mm.RateLimit.Scope)
						mIR.RateLimitRPM = int(mm.RateLimit.RequestsPerMinute)
					}
					if mm.Idempotent {
						idemLabel = "yes"
						mIR.Idempotent = true
					}
					if mm.AuditLog {
						auditLabel = "yes"
						mIR.AuditLog = true
					}
					for _, ev := range mm.EmitsEvents {
						eventRows = append(eventRows, fmt.Sprintf("| `%s` | `%s.%s` | Async / Outbox |",
							ev, si.svc.Desc.FullName(), m.Desc.Name()))
						mIR.EmitsEvents = append(mIR.EmitsEvents, ev)
						protoIR.Events = append(protoIR.Events, ir.EventIR{
							Event:       ev,
							ProducerRPC: string(si.svc.Desc.FullName()) + "." + string(m.Desc.Name()),
						})
					}
				}
				rbacRows = append(rbacRows, fmt.Sprintf("| `%s` | `%s` | %s | %s | %s | %s | %s | %s |",
					si.svc.Desc.Name(), m.Desc.Name(), httpLabel, authLabel, cacheLabel, rlLabel, idemLabel, auditLabel))
				svcEntry.Methods = append(svcEntry.Methods, mIR)
			}
			protoIR.Services = append(protoIR.Services, svcEntry)
		}

		generateTableDoc(gen, "docs/specs/rbac-matrix.md", "RBAC & Policy Matrix",
			"Auto-generated security, caching, rate-limit, idempotency, and audit matrix extracted from `meta.v1.method`.",
			"| Service | RPC | REST Route | Auth / Permissions | Cache | Rate Limit | Idempotent | Audit |",
			"| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |", rbacRows)
		generateTableDoc(gen, "docs/specs/error-catalog.md", "Error Catalog",
			"Auto-generated cross-language error catalog shared by Go (`gen/go/sf`) and TypeScript (`gen/ts/sf`).",
			"| Error Code | HTTP | Connect Code | Retryable | Default Message | i18n Key |",
			"| :--- | :--- | :--- | :--- | :--- | :--- |", errorRows)
		generateTableDoc(gen, "docs/specs/event-catalog.md", "Domain Event Catalog",
			"Auto-generated event publishing matrix derived from `meta.v1.method.emits_events`.",
			"| Event Message | Producer RPC | Delivery |",
			"| :--- | :--- | :--- |", eventRows)
		generateTableDoc(gen, "docs/specs/config-reference.md", "Configuration Reference",
			"Auto-generated runtime configuration reference extracted from `config/v1/config.proto`.",
			"| Key | Type | Validation | Description |",
			"| :--- | :--- | :--- | :--- |", configRows)
		generateTableDoc(gen, "docs/specs/pii-inventory.md", "PII Data Governance Inventory",
			"Fields tagged with `(meta.v1.field).pii = true` are automatically masked in structured audit logs.",
			"| Proto Field | DB Ref | Protection |",
			"| :--- | :--- | :--- |", piiRows)

		generateLikeC4(gen, services, c4Services)
		generateMermaidTopology(gen, services)
		generateAIIndex(gen, public)
		if err := generateProtoIR(gen, protoIR); err != nil {
			return err
		}
		return nil
	})
	return nil
}

func generateProtoIR(gen *protogen.Plugin, protoIR ir.ProtoIR) error {
	raw, err := json.MarshalIndent(protoIR, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal proto-ir.json: %w", err)
	}
	g := gen.NewGeneratedFile("ir/proto-ir.json", "")
	g.P(string(raw))
	return nil
}

func generateServiceDoc(gen *protogen.Plugin, si svcInfo) {
	svc, sm := si.svc, si.sm
	slug := strings.ToLower(strings.TrimSuffix(string(svc.Desc.Name()), "Service"))
	g := gen.NewGeneratedFile("docs/services/"+slug+".md", "")

	g.P("---")
	g.P(fmt.Sprintf("title: %s", svc.Desc.Name()))
	g.P(fmt.Sprintf("description: %s", sm.Summary))
	g.P("---")
	g.P()
	g.P("> Auto-generated by `sf _plugin docs` from `", si.file.Desc.Path(), "`. **Do not edit manually.**")
	g.P()
	g.P("## Overview")
	g.P()
	g.P("| Attribute | Value |")
	g.P("| :--- | :--- |")
	g.P(fmt.Sprintf("| **Full Name** | `%s` |", svc.Desc.FullName()))
	g.P(fmt.Sprintf("| **Domain** | `%s` |", sm.Domain))
	g.P(fmt.Sprintf("| **Owner** | `%s` |", sm.Owner))
	g.P(fmt.Sprintf("| **Deployment Unit** | `%s` |", sm.DeploymentUnit))
	if sm.SLO != nil {
		g.P(fmt.Sprintf("| **SLO** | P99 <= %dms, Availability %s |", sm.SLO.P99MS, sm.SLO.Availability))
	}
	if len(sm.DependsOn) > 0 {
		g.P(fmt.Sprintf("| **Dependencies** | `%s` |", strings.Join(sm.DependsOn, "`, `")))
	}
	g.P()
	g.P("## Service Flow Diagram")
	g.P()
	g.P("```mermaid")
	g.P("flowchart LR")
	g.P("  Client[\"Client (Web / gRPC / REST)\"] --> GW[\"Connect + Vanguard Gateway\"]")
	g.P(fmt.Sprintf("  GW --> SVC[\"%s\"]", svc.Desc.Name()))
	for _, dep := range sm.DependsOn {
		g.P(fmt.Sprintf("  SVC --> %s[\"%s\"]", c4ID(dep), dep))
	}
	emitted := map[string]bool{}
	for _, m := range svc.Methods {
		if mm, ok := meta.GetMethodMeta(m.Desc); ok {
			for _, ev := range mm.EmitsEvents {
				if !emitted[ev] {
					emitted[ev] = true
					g.P(fmt.Sprintf("  SVC -. emits .-> %s((\"%s\"))", c4ID(ev), meta.ShortEventName(ev)))
				}
			}
		}
	}
	g.P("```")
	g.P()
	g.P("## RPC Methods")
	g.P()
	for _, m := range svc.Methods {
		mm, _ := meta.GetMethodMeta(m.Desc)
		hr, _ := meta.GetHTTPRule(m.Desc)
		g.P("### `", m.Desc.Name(), "`")
		g.P()
		if c := meta.CleanComment(string(m.Comments.Leading)); c != "" {
			g.P(c)
			g.P()
		}
		g.P("- **ConnectRPC**: `POST /", svc.Desc.FullName(), "/", m.Desc.Name(), "`")
		if hr != nil {
			g.P("- **REST (Vanguard)**: `", hr.Method, " ", hr.Path, "`")
		}
		g.P("- **Request**: `", m.Input.Desc.FullName(), "` -> **Response**: `", m.Output.Desc.FullName(), "`")
		if mm != nil {
			if mm.Auth != nil {
				if mm.Auth.Public {
					g.P("- **Auth**: Public")
				} else {
					g.P("- **Permissions**: `", strings.Join(mm.Auth.Permissions, "`, `"), "`")
				}
			}
			if mm.Cache != nil && mm.Cache.TTLSeconds > 0 {
				g.P(fmt.Sprintf("- **Cache**: %ds (key: `%s`)", mm.Cache.TTLSeconds, strings.Join(mm.Cache.KeyFields, ", ")))
			}
			if mm.RateLimit != nil && mm.RateLimit.RequestsPerMinute > 0 {
				g.P(fmt.Sprintf("- **Rate Limit**: %d req/min per `%s`", mm.RateLimit.RequestsPerMinute, mm.RateLimit.Scope))
			}
			if mm.Idempotent {
				g.P("- **Idempotent**: Yes (`Idempotency-Key` header)")
			}
			if len(mm.EmitsEvents) > 0 {
				g.P("- **Emits Events**: `", strings.Join(mm.EmitsEvents, "`, `"), "`")
			}
			if mm.AIHint != "" {
				g.P()
				g.P("> **Business Rule Hint**: ", mm.AIHint)
			}
		}
		g.P()
		if len(m.Input.Fields) > 0 {
			g.P("| Field | Type | Validation | Governance |")
			g.P("| :--- | :--- | :--- | :--- |")
			for _, fld := range m.Input.Fields {
				rule := meta.HasValidateRule(fld.Desc)
				if rule == "" {
					rule = "-"
				}
				gov := "-"
				if fm, ok := meta.GetFieldMeta(fld.Desc); ok {
					var parts []string
					if fm.PII {
						parts = append(parts, "PII (auto-masked)")
					}
					if fm.DBRef != "" {
						parts = append(parts, "DB: `"+fm.DBRef+"`")
					}
					if len(parts) > 0 {
						gov = strings.Join(parts, ", ")
					}
				}
				g.P(fmt.Sprintf("| `%s` | `%s` | `%s` | %s |", fld.Desc.Name(), fieldTypeLabel(fld), rule, gov))
			}
			g.P()
		}
	}
}

func generateAIContextPack(gen *protogen.Plugin, si svcInfo) {
	svc, sm := si.svc, si.sm
	slug := strings.ToLower(strings.TrimSuffix(string(svc.Desc.Name()), "Service"))
	g := gen.NewGeneratedFile("ai-context/"+slug+".spec.md", "")

	g.P("# AI Context Pack: ", svc.Desc.FullName())
	g.P()
	g.P("> Auto-generated concise contract for Vibe Coding. Read this file before editing business logic.")
	g.P()
	g.P("## Ownership & Allowed Edit Paths")
	g.P("- **ALLOWED (Backend)**: `backend/internal/biz/", slug, "/*.go`")
	g.P("- **ALLOWED (Frontend)**: `apps/web/src/features/", slug, "/*.tsx`")
	g.P("- **READ-ONLY (Never Edit)**: `gen/**`")
	g.P("- **Verify Command**: `sf verify`")
	g.P()
	g.P("## Go Interface to Implement")
	g.P(fmt.Sprintf("Implement `%sUsecase` from package `gen/go/sf/%s`:", strings.TrimSuffix(svc.GoName, "Service"), strings.TrimSuffix(string(si.file.Desc.Path()), "/"+pathBase(si.file.Desc.Path()))))
	g.P("```go")
	for _, m := range svc.Methods {
		g.P(fmt.Sprintf("%s(ctx context.Context, req *%s) (*%s, error)", m.GoName, m.Input.GoIdent.GoName, m.Output.GoIdent.GoName))
	}
	g.P("```")
	g.P()
	g.P("## Already Handled by Generated Layer (DO NOT RE-IMPLEMENT)")
	g.P("- Request validation (`buf.validate` / CEL)")
	g.P("- Authentication & RBAC permission checks")
	g.P("- Token-bucket rate limiting (`golang.org/x/time/rate`), idempotency replay, LRU+singleflight caching")
	g.P("- PII log masking & structured audit logging")
	g.P("- Typed error -> ConnectRPC v2 / HTTP status mapping")
	g.P()
	g.P("## Method Implementation Hints")
	for _, m := range svc.Methods {
		mm, _ := meta.GetMethodMeta(m.Desc)
		g.P(fmt.Sprintf("### `%s`", m.GoName))
		if mm != nil && mm.AIHint != "" {
			g.P("- **Hint**: ", mm.AIHint)
		}
		if mm != nil && len(mm.EmitsEvents) > 0 {
			g.P("- **Must emit**: `", strings.Join(mm.EmitsEvents, "`, `"), "`")
		}
		if len(sm.DependsOn) > 0 {
			g.P("- **Allowed dependencies**: `", strings.Join(sm.DependsOn, "`, `"), "`")
		}
		g.P()
	}
}

func generateAIIndex(gen *protogen.Plugin, services []svcInfo) {
	g := gen.NewGeneratedFile("ai-context/INDEX.md", "")
	g.P("# AI Context Pack Index")
	g.P()
	g.P("Generated from `schema/proto/`. Feed the relevant spec file to your coding assistant before implementing features.")
	g.P()
	g.P("| Service | Domain | Deployment Unit | Spec File |")
	g.P("| :--- | :--- | :--- | :--- |")
	for _, si := range services {
		slug := strings.ToLower(strings.TrimSuffix(string(si.svc.Desc.Name()), "Service"))
		g.P(fmt.Sprintf("| `%s` | `%s` | `%s` | `gen/ai-context/%s.spec.md` |",
			si.svc.Desc.FullName(), si.sm.Domain, si.sm.DeploymentUnit, slug))
	}
}

func generateLikeC4(gen *protogen.Plugin, services []svcInfo, c4Services map[string]string) {
	dbSet := map[string]struct{}{}
	for _, si := range services {
		for _, dep := range si.sm.DependsOn {
			if strings.HasPrefix(dep, "db:") {
				dbSet[strings.TrimPrefix(dep, "db:")] = struct{}{}
			}
		}
	}
	var dbNames []string
	for db := range dbSet {
		dbNames = append(dbNames, db)
	}
	sort.Strings(dbNames)

	g := gen.NewGeneratedFile("arch/generated.c4", "")
	g.P("// Code generated by `sf _plugin docs`. DO NOT EDIT.")
	g.P("// Merged automatically with schema/arch/*.c4 during likec4 build.")
	g.P()
	modules := map[string]bool{}
	for _, si := range services {
		if si.sm.Internal {
			modules[string(si.svc.Desc.FullName())] = true
		}
	}
	if len(modules) > 0 {
		g.P("specification { element module { style { shape rectangle color indigo } } }")
	}
	g.P("model {")
	for _, db := range dbNames {
		id := "db_" + c4ID(db)
		g.P(fmt.Sprintf("  %s = database 'db:%s' {", id, db))
		g.P(fmt.Sprintf("    description 'Table %s managed by Atlas migrations and sqlc'", db))
		g.P("    technology 'SQLite (local) / PostgreSQL (prod)'")
		g.P("  }")
	}
	g.P()
	g.P("  extend gateway {")
	for _, si := range services {
		id := c4ID(string(si.svc.Desc.FullName()))
		if si.sm.Internal {
			g.P(fmt.Sprintf("    %s = module '%s' { technology 'Go internal package' }", id, si.svc.Desc.Name()))
			continue
		}
		g.P(fmt.Sprintf("    %s = service '%s' {", id, si.svc.Desc.Name()))
		g.P(fmt.Sprintf("      description '%s'", strings.ReplaceAll(si.sm.Summary, "'", "")))
		g.P(fmt.Sprintf("      technology 'Go Usecase | domain: %s | unit: %s'", si.sm.Domain, si.sm.DeploymentUnit))
		g.P("    }")
	}
	g.P("  }")
	g.P()
	for _, si := range services {
		srcID := "gateway." + c4ID(string(si.svc.Desc.FullName()))
		for _, dep := range si.sm.DependsOn {
			if modules[dep] {
				g.P(fmt.Sprintf("  %s -> gateway.%s 'Go port (in-process)'", srcID, c4Services[dep]))
			} else if target, ok := c4Services[dep]; ok {
				g.P(fmt.Sprintf("  %s -> gateway.%s 'InternalClient (in-proc / RPC)'", srcID, target))
			} else if strings.HasPrefix(dep, "db:") {
				g.P(fmt.Sprintf("  %s -> db_%s 'sqlc compiled queries'", srcID, c4ID(strings.TrimPrefix(dep, "db:"))))
			}
		}
		emitted := map[string]bool{}
		for _, m := range si.svc.Methods {
			if mm, ok := meta.GetMethodMeta(m.Desc); ok {
				for _, ev := range mm.EmitsEvents {
					if !emitted[ev] {
						emitted[ev] = true
						g.P(fmt.Sprintf("  %s -> bus 'emits %s'", srcID, meta.ShortEventName(ev)))
					}
				}
			}
		}
	}
	g.P("}")
	g.P()
	g.P("views {")
	g.P("  view generated_topology of gateway {")
	g.P("    title 'Generated Service Topology'")
	g.P("    description 'All RPC services, cross-service dependencies, DB refs, and events extracted from meta.v1 options'")
	g.P("    include")
	g.P("      gateway,")
	g.P("      gateway.*,")
	g.P("      bus")
	for _, db := range dbNames {
		g.P(fmt.Sprintf("      , db_%s", c4ID(db)))
	}
	g.P("  }")
	g.P("}")
}

func generateMermaidTopology(gen *protogen.Plugin, services []svcInfo) {
	g := gen.NewGeneratedFile("arch/topology.mmd", "")
	g.P("flowchart LR")
	g.P("  Client[\"Client (Web / API)\"] --> GW[\"Connect + Vanguard Gateway\"]")
	for _, si := range services {
		id := c4ID(string(si.svc.Desc.FullName()))
		if si.sm.Internal {
			g.P(fmt.Sprintf("  %s[\"%s (Go internal)\"]", id, si.svc.Desc.Name()))
		} else {
			g.P(fmt.Sprintf("  GW --> %s[\"%s (%s)\"]", id, si.svc.Desc.Name(), si.sm.DeploymentUnit))
		}
		for _, dep := range si.sm.DependsOn {
			did := c4ID(dep)
			if strings.HasPrefix(dep, "db:") {
				g.P(fmt.Sprintf("  %s --> %s[(\"%s\")]", id, did, dep))
			} else {
				g.P(fmt.Sprintf("  %s --> %s", id, did))
			}
		}
		emitted := map[string]bool{}
		for _, m := range si.svc.Methods {
			if mm, ok := meta.GetMethodMeta(m.Desc); ok {
				for _, ev := range mm.EmitsEvents {
					if !emitted[ev] {
						emitted[ev] = true
						g.P(fmt.Sprintf("  %s -. emits .-> %s((\"%s\"))", id, c4ID(ev), meta.ShortEventName(ev)))
					}
				}
			}
		}
	}
}

func generateTableDoc(gen *protogen.Plugin, outPath, title, desc, header, sep string, rows []string) {
	g := gen.NewGeneratedFile(outPath, "")
	g.P("---")
	g.P(fmt.Sprintf("title: %s", title))
	g.P(fmt.Sprintf("description: %s", desc))
	g.P("---")
	g.P()
	g.P("> Auto-generated by `sf _plugin docs`. **Do not edit manually.**")
	g.P()
	g.P(desc)
	g.P()
	if len(rows) == 0 {
		g.P("_No entries declared._")
		return
	}
	g.P(header)
	g.P(sep)
	for _, r := range rows {
		g.P(r)
	}
}

func fieldTypeLabel(fld *protogen.Field) string {
	t := fld.Desc.Kind().String()
	if fld.Message != nil {
		t = string(fld.Message.Desc.Name())
	} else if fld.Enum != nil {
		t = string(fld.Enum.Desc.Name())
	}
	if fld.Desc.IsList() {
		t = "repeated " + t
	}
	return t
}

func c4ID(s string) string {
	replacer := strings.NewReplacer(".", "_", ":", "_", "-", "_", "/", "_")
	return strings.ToLower(replacer.Replace(s))
}

func pathBase(p string) string {
	if idx := strings.LastIndex(p, "/"); idx >= 0 {
		return p[idx+1:]
	}
	return p
}
