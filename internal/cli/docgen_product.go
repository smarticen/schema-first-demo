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
	type erRel struct {
		ParentTable, Table, Label string
	}
	var rels []erRel
	for _, r := range ref.DB.Relations {
		if r.Table == "" || r.ParentTable == "" {
			continue
		}
		label := strings.Join(r.Columns, ",")
		if label == "" {
			label = "fk"
		}
		rels = append(rels, erRel{ParentTable: r.ParentTable, Table: r.Table, Label: label})
	}
	return renderDocTemplate("er_diagram", struct {
		Tables    []dbsnapshot.Table
		Relations []erRel
	}{Tables: tables, Relations: rels})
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
	data := struct {
		Name           string
		Positioning    string
		PainPoints     []string
		Principles     []string
		PersonaHeaders []string
		PersonaRows    [][]string
		ModuleHeaders  []string
		ModuleRows     [][]string
		DomainHeaders  []string
		DomainRows     [][]string
	}{
		Name:           site.Name,
		PersonaHeaders: []string{"角色", "标识", "说明", "关键权限"},
		ModuleHeaders:  []string{"模块", "分期", "职责", "关联服务"},
		DomainHeaders:  []string{"领域", "服务 / 模块", "RPC 数"},
	}
	if site.Overview != nil {
		data.Positioning = strings.TrimSpace(site.Overview.Positioning)
		data.PainPoints = site.Overview.PainPoints
		data.Principles = site.Overview.Principles
	}
	for _, p := range site.Personas {
		perms := "—"
		if len(p.Permissions) > 0 {
			perms = codeList(p.Permissions)
		}
		data.PersonaRows = append(data.PersonaRows, []string{p.Name, "`" + p.Role + "`", p.Description, perms})
	}
	for _, m := range site.Modules {
		svcs := "—"
		if len(m.Services) > 0 {
			svcs = codeList(m.Services)
		}
		phase := m.Phase
		if phase == "" {
			phase = "p1"
		}
		data.ModuleRows = append(data.ModuleRows, []string{m.Name, phase, m.Summary, svcs})
	}
	if ref.Docs != nil && len(ref.Docs.Services) > 0 {
		byDomain := map[string][]*richService{}
		for _, s := range ref.Docs.Services {
			byDomain[s.Domain] = append(byDomain[s.Domain], s)
		}
		for _, d := range sortedKeys(byDomain) {
			svcs := byDomain[d]
			rpcCount := 0
			var names []string
			for _, s := range svcs {
				names = append(names, s.Name)
				rpcCount += len(s.Methods)
			}
			data.DomainRows = append(data.DomainRows, []string{"`" + d + "`", codeList(names), fmt.Sprint(rpcCount)})
		}
	}
	return renderDocTemplate("product_overview", data)
}

func (ref *reference) moduleMarkdown(mod docModule) string {
	data := struct {
		Name           string
		Phase          string
		Summary        string
		ConceptHeaders []string
		ConceptRows    [][]string
		Invariants     []string
		APIHeaders     []string
		APIRows        [][]string
	}{
		Name:           mod.Name,
		Phase:          mod.Phase,
		Summary:        mod.Summary,
		ConceptHeaders: []string{"概念", "说明"},
		Invariants:     mod.Invariants,
		APIHeaders:     []string{"服务", "RPC", "路由", "鉴权", "说明"},
	}
	for _, c := range mod.Concepts {
		data.ConceptRows = append(data.ConceptRows, []string{"**" + c.Term + "**", c.Description})
	}
	if ref.Docs != nil && len(mod.Services) > 0 {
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
				data.APIRows = append(data.APIRows, []string{"`" + s.Name + "`", "`" + m.Name + "`", route, authLabel(m), m.Comment})
			}
		}
	}
	return renderDocTemplate("module", data)
}

func sanitizeSeqActor(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "System"
	}
	return nonMermaidIdentRe.ReplaceAllString(s, "_")
}

func (ref *reference) workflowsMarkdown(site docSite) string {
	type stepView struct{ Actor, Target, Label string }
	type wfView struct {
		Title, Description string
		Steps              []stepView
	}
	views := make([]wfView, 0, len(site.Workflows))
	for _, wf := range site.Workflows {
		v := wfView{Title: wf.Title, Description: wf.Description, Steps: make([]stepView, 0, len(wf.Steps))}
		for _, st := range wf.Steps {
			label := st.Action
			if st.RPC != "" {
				label += " [" + st.RPC + "]"
			}
			if st.Event != "" {
				label += " (event: " + st.Event + ")"
			}
			v.Steps = append(v.Steps, stepView{
				Actor:  sanitizeSeqActor(st.Actor),
				Target: sanitizeSeqActor(st.Target),
				Label:  strings.ReplaceAll(label, "\n", " "),
			})
		}
		views = append(views, v)
	}
	return renderDocTemplate("workflows", views)
}

func (ref *reference) acceptanceMarkdown(site docSite) string {
	rows := make([][]string, 0, len(site.Acceptance))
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
	return catalogMarkdown(
		"验收场景矩阵",
		"",
		"",
		[]string{"编号", "分期", "操作场景", "预期结果", "自动化验证"},
		rows,
	)
}

// operationMarkdown reads the same validated operations as the Go guards
// and SDK. It deliberately leaves undeclared side effects unspecified.
func (d *richDocs) operationMarkdown() string {
	var rows, calls [][]string
	code := func(value string) string {
		if value == "" {
			return "—"
		}
		return codeList([]string{value})
	}
	for _, op := range d.Operations {
		rpc := code(op.Service + "." + op.Method)
		kind := "查询"
		if op.Kind == "command" {
			kind = "命令"
		}
		rows = append(rows, []string{
			rpc, kind, code(op.ScopeField), code(op.View),
			codeList(op.Projection), codeList(op.Invalidates), code(op.DeliveryGuard),
		})
		plan := op.Compose
		if plan == nil {
			continue
		}
		for i, call := range plan.Calls {
			target := code(call.Field)
			if plan.Shape == "chain" {
				target = fmt.Sprintf("第 %d 步", i+1)
			}
			calls = append(calls, []string{
				rpc, code(plan.Shape), fmt.Sprint(max(1, plan.Parallelism)), target,
				code(call.RPC), code(call.Input), code(call.Output),
			})
		}
	}
	md := "# 操作与视图\n\n仅列出声明了 operation 的 RPC。查询投影决定客户端读取哪些响应字段。命令成功后，生成的调用通知应用刷新列出的视图。交付复核由服务端执行。空栏表示契约未声明该项。\n\n" +
		mdTable([]string{"RPC", "类型", "作用域字段", "视图", "投影字段", "写后失效", "交付复核"}, rows)
	if len(calls) == 0 {
		return md
	}
	return md + "\n## 查询组合\n\n" +
		"`chain` 按步骤串行调用，前一步的输出作为下一步的输入。`join` 各分支共享请求，分别填充响应字段。字段排列不代表执行顺序。并行上限为 1 时串行执行。\n\n" +
		"宿主需为下列提供方 RPC 绑定实现。只读约束依赖提供方的 `NO_SIDE_EFFECTS` 声明，无法保证实现不会写入数据。\n\n" +
		mdTable([]string{"查询 RPC", "执行模式", "每请求并行上限", "步骤或目标字段", "提供方 RPC", "输入类型", "输出类型"}, calls)
}
