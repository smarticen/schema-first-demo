package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"schema-first-demo/internal/dbsnapshot"
)

var nonMermaidIdentRe = regexp.MustCompile(`[^A-Za-z0-9_]+`)

// sanitizeMermaidType normalizes SQL column types (e.g. "VARCHAR(36)", "DOUBLE PRECISION")
// into valid Mermaid erDiagram attribute type tokens.
func sanitizeMermaidType(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "TEXT"
	}
	s = nonMermaidIdentRe.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	if s == "" {
		return "TEXT"
	}
	return s
}

func (ref *reference) erDiagramMarkdown() string {
	if ref.DB == nil || len(ref.DB.Tables) == 0 {
		return ""
	}
	tables := append([]dbsnapshot.Table(nil), ref.DB.Tables...)
	sort.Slice(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })

	var b strings.Builder
	b.WriteString("```mermaid\nerDiagram\n")
	for _, t := range tables {
		fmt.Fprintf(&b, "    %s {\n", sanitizeMermaidType(t.Name))
		for _, c := range t.Columns {
			fmt.Fprintf(&b, "        %s %s\n", sanitizeMermaidType(c.Type), sanitizeMermaidType(c.Name))
		}
		b.WriteString("    }\n")
	}
	for _, r := range ref.DB.Relations {
		if r.Table == "" || r.ParentTable == "" {
			continue
		}
		label := strings.Join(r.Columns, ",")
		if label == "" {
			label = "fk"
		}
		fmt.Fprintf(&b, "    %s ||--o{ %s : \"%s\"\n",
			sanitizeMermaidType(r.ParentTable),
			sanitizeMermaidType(r.Table),
			label)
	}
	b.WriteString("```\n")
	return b.String()
}

func (d *richDocs) roleCapabilityMarkdown() string {
	byRole := map[string][]string{}
	byPerm := map[string][]string{}
	var publicOps []string

	for _, svc := range d.Services {
		if svc.Internal {
			continue
		}
		for _, m := range svc.Methods {
			op := "`" + svc.Name + "." + m.Name + "`"
			if m.HTTPPath != "" {
				op += " (" + m.HTTPMethod + " " + m.HTTPPath + ")"
			}
			if m.HasAuth && m.Public {
				publicOps = append(publicOps, op)
			}
			for _, r := range m.Roles {
				byRole[r] = append(byRole[r], op)
			}
			for _, p := range m.Permissions {
				byPerm[p] = append(byPerm[p], op)
			}
		}
	}

	if len(publicOps) == 0 && len(byRole) == 0 && len(byPerm) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## 按角色与权限透视\n\n")
	var rows [][]string
	if len(publicOps) > 0 {
		sort.Strings(publicOps)
		rows = append(rows, []string{"公开（匿名）", "—", strings.Join(publicOps, ", ")})
	}
	var roles []string
	for r := range byRole {
		roles = append(roles, r)
	}
	sort.Strings(roles)
	for _, r := range roles {
		ops := byRole[r]
		sort.Strings(ops)
		rows = append(rows, []string{"角色", "`" + r + "`", strings.Join(ops, ", ")})
	}
	var perms []string
	for p := range byPerm {
		perms = append(perms, p)
	}
	sort.Strings(perms)
	for _, p := range perms {
		ops := byPerm[p]
		sort.Strings(ops)
		rows = append(rows, []string{"权限", "`" + p + "`", strings.Join(ops, ", ")})
	}
	b.WriteString(mdTable([]string{"类型", "标识", "可访问 RPC"}, rows))
	return b.String()
}

func (ref *reference) productOverviewMarkdown(site docSite) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s 产品概览与模块全景\n\n", site.Name)
	if site.Overview != nil {
		if strings.TrimSpace(site.Overview.Positioning) != "" {
			b.WriteString("## 产品定位\n\n" + strings.TrimSpace(site.Overview.Positioning) + "\n\n")
		}
		if len(site.Overview.PainPoints) > 0 {
			b.WriteString("## 背景与痛点\n\n")
			for i, p := range site.Overview.PainPoints {
				fmt.Fprintf(&b, "%d. %s\n", i+1, p)
			}
			b.WriteString("\n")
		}
		if len(site.Overview.Principles) > 0 {
			b.WriteString("## 核心原则\n\n")
			for _, p := range site.Overview.Principles {
				fmt.Fprintf(&b, "- %s\n", p)
			}
			b.WriteString("\n")
		}
	}

	if len(site.Personas) > 0 {
		b.WriteString("## 目标角色\n\n")
		var rows [][]string
		for _, p := range site.Personas {
			perms := "—"
			if len(p.Permissions) > 0 {
				perms = codeList(p.Permissions)
			}
			rows = append(rows, []string{p.Name, "`" + p.Role + "`", p.Description, perms})
		}
		b.WriteString(mdTable([]string{"角色", "标识", "说明", "关键权限"}, rows))
		b.WriteString("\n")
	}

	if len(site.Modules) > 0 {
		b.WriteString("## 产品模块全景\n\n")
		var rows [][]string
		for _, m := range site.Modules {
			svcs := "—"
			if len(m.Services) > 0 {
				svcs = codeList(m.Services)
			}
			phase := m.Phase
			if phase == "" {
				phase = "p1"
			}
			rows = append(rows, []string{m.Name, phase, m.Summary, svcs})
		}
		b.WriteString(mdTable([]string{"模块", "分期", "职责", "关联服务"}, rows))
		b.WriteString("\n")
	}

	if ref.Docs != nil && len(ref.Docs.Services) > 0 {
		b.WriteString("## 领域服务汇总（自动提取自 Protobuf）\n\n")
		byDomain := map[string][]*richService{}
		for _, s := range ref.Docs.Services {
			byDomain[s.Domain] = append(byDomain[s.Domain], s)
		}
		var domains []string
		for d := range byDomain {
			domains = append(domains, d)
		}
		sort.Strings(domains)
		var rows [][]string
		for _, d := range domains {
			svcs := byDomain[d]
			rpcCount := 0
			var names []string
			for _, s := range svcs {
				names = append(names, s.Name)
				rpcCount += len(s.Methods)
			}
			rows = append(rows, []string{"`" + d + "`", codeList(names), fmt.Sprint(rpcCount)})
		}
		b.WriteString(mdTable([]string{"领域", "服务 / 模块", "RPC 数"}, rows))
	}
	return b.String()
}

func (ref *reference) moduleMarkdown(mod docModule) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", mod.Name)
	if mod.Phase != "" {
		fmt.Fprintf(&b, "- **分期**：`%s`\n", mod.Phase)
	}
	if mod.Summary != "" {
		fmt.Fprintf(&b, "- **核心职责**：%s\n", mod.Summary)
	}
	b.WriteString("\n")
	if len(mod.Concepts) > 0 {
		b.WriteString("## 核心概念\n\n")
		var rows [][]string
		for _, c := range mod.Concepts {
			rows = append(rows, []string{"**" + c.Term + "**", c.Description})
		}
		b.WriteString(mdTable([]string{"概念", "说明"}, rows))
		b.WriteString("\n")
	}
	if len(mod.Invariants) > 0 {
		b.WriteString("## 业务规则与不变量\n\n")
		for i, inv := range mod.Invariants {
			fmt.Fprintf(&b, "%d. %s\n", i+1, inv)
		}
		b.WriteString("\n")
	}
	if ref.Docs != nil && len(mod.Services) > 0 {
		b.WriteString("## 关联接口\n\n")
		var rows [][]string
		svcSet := map[string]bool{}
		for _, s := range mod.Services {
			svcSet[s] = true
		}
		for _, s := range ref.Docs.Services {
			if !svcSet[s.FullName] {
				continue
			}
			for _, m := range s.Methods {
				route := "internal"
				if m.HTTPPath != "" {
					route = "`" + m.HTTPMethod + " " + m.HTTPPath + "`"
				}
				rows = append(rows, []string{"`" + s.Name + "`", "`" + m.Name + "`", route, authLabel(m), m.Comment})
			}
		}
		if len(rows) > 0 {
			b.WriteString(mdTable([]string{"服务", "RPC", "路由", "鉴权", "说明"}, rows))
		}
	}
	return b.String()
}

func sanitizeSeqActor(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "System"
	}
	return nonMermaidIdentRe.ReplaceAllString(s, "_")
}

func (ref *reference) workflowsMarkdown(site docSite) string {
	var b strings.Builder
	b.WriteString("# 关键业务流程\n\n")
	for _, wf := range site.Workflows {
		fmt.Fprintf(&b, "## %s\n\n", wf.Title)
		if wf.Description != "" {
			b.WriteString(wf.Description + "\n\n")
		}
		b.WriteString("```mermaid\nsequenceDiagram\n")
		for _, st := range wf.Steps {
			actor := sanitizeSeqActor(st.Actor)
			target := sanitizeSeqActor(st.Target)
			label := st.Action
			if st.RPC != "" {
				label += " [" + st.RPC + "]"
			}
			if st.Event != "" {
				label += " (event: " + st.Event + ")"
			}
			fmt.Fprintf(&b, "    %s->>%s: %s\n", actor, target, strings.ReplaceAll(label, "\n", " "))
		}
		b.WriteString("```\n\n")
	}
	return b.String()
}

func (ref *reference) acceptanceMarkdown(site docSite) string {
	var b strings.Builder
	b.WriteString("# 验收场景矩阵\n\n")
	var rows [][]string
	for _, a := range site.Acceptance {
		phase := a.Phase
		if phase == "" {
			phase = "p1"
		}
		testRef := "—"
		if a.TestRef != "" {
			testRef = "`" + a.TestRef + "`"
		}
		rows = append(rows, []string{"`" + a.ID + "`", phase, a.Scenario, a.Expected, testRef})
	}
	b.WriteString(mdTable([]string{"编号", "分期", "操作场景", "预期结果", "自动化验证"}, rows))
	return b.String()
}
