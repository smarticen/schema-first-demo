package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"schema-first-demo/internal/dbsnapshot"
)

var httpPathParamRe = regexp.MustCompile(`\{([^}]+)\}`)

// mdxEscapeText escapes JSX-sensitive characters ({, }, <, >) outside fenced
// code blocks and inline backtick code spans so arbitrary Protobuf comments and
// site.yaml descriptions can never break Astro MDX compilation.
func mdxEscapeText(s string) string {
	lines := strings.Split(s, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if isFenceLine(trimmed, &inFence, &fenceChar, &fenceLen) {
			continue
		}
		if inFence {
			continue
		}
		lines[i] = escapeInlineMDX(line)
	}
	return strings.Join(lines, "\n")
}

func isFenceLine(trimmed string, inFence *bool, fenceChar *byte, fenceLen *int) bool {
	if len(trimmed) < 3 {
		return false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return false
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	if count < 3 {
		return false
	}
	if !*inFence {
		*inFence = true
		*fenceChar = ch
		*fenceLen = count
		return true
	}
	if ch == *fenceChar && count >= *fenceLen {
		*inFence = false
		*fenceChar = 0
		*fenceLen = 0
	}
	return true
}

func escapeInlineMDX(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	i := 0
	// Preserve leading Markdown blockquote markers (e.g. "> note").
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		b.WriteByte(line[i])
		i++
	}
	if i < len(line) && line[i] == '>' {
		b.WriteByte('>')
		i++
		if i < len(line) && line[i] == ' ' {
			b.WriteByte(' ')
			i++
		}
	}
	for i < len(line) {
		if line[i] == '`' {
			j := i
			for j < len(line) && line[j] == '`' {
				j++
			}
			tickLen := j - i
			closer := strings.Repeat("`", tickLen)
			end := strings.Index(line[j:], closer)
			if end >= 0 {
				b.WriteString(line[i : j+end+tickLen])
				i = j + end + tickLen
				continue
			}
		}
		switch line[i] {
		case '{':
			b.WriteString("&#123;")
		case '}':
			b.WriteString("&#125;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(line[i])
		}
		i++
	}
	return b.String()
}

func mdxInlineSafe(s string) string {
	return mdxEscapeText(strings.TrimSpace(s))
}

func mdxTable(headers []string, rows [][]string) string {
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
				cells[i] = row[i]
			}
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	return b.String()
}

func mdxCell(s string) string {
	return mdxEscapeText(mdEscape(s))
}

func docsImportPrefix(slug string) string {
	return strings.Repeat("../", strings.Count(slug, "/")+2) + "components/docs/"
}

func sampleFieldValue(f richField) any {
	name := strings.ToLower(f.Name)
	if strings.HasPrefix(f.Type, "repeated ") {
		return []string{}
	}
	if strings.HasPrefix(f.Type, "map<") {
		return map[string]string{}
	}
	switch {
	case strings.Contains(name, "email"):
		return "dev@example.com"
	case strings.Contains(name, "password"):
		return "********"
	case strings.Contains(name, "slug"):
		return "engineering"
	case name == "id" || strings.HasSuffix(name, "_id"):
		return "demo_01"
	case strings.Contains(name, "version"):
		return 1
	case strings.Contains(name, "page_size") || strings.Contains(name, "limit"):
		return 20
	case strings.Contains(name, "page_token") || strings.Contains(name, "cursor"):
		return ""
	case strings.Contains(name, "query") || name == "q":
		return "getting started"
	case strings.Contains(name, "title") || strings.Contains(name, "name"):
		return "Example"
	case strings.Contains(name, "description") || strings.Contains(name, "summary"):
		return "Sample description"
	}
	switch f.Type {
	case "bool":
		return true
	case "int32", "int64", "uint32", "uint64", "sint32", "sint64", "fixed32", "fixed64", "sfixed32", "sfixed64":
		return 1
	case "float", "double":
		return 1.0
	case "string":
		return "example"
	default:
		return map[string]any{}
	}
}

func buildSampleJSON(fields []richField, pathParams map[string]bool) string {
	if len(fields) == 0 {
		return ""
	}
	payload := map[string]any{}
	count := 0
	for _, f := range fields {
		if pathParams[f.Name] || strings.HasPrefix(f.Name, "page_") {
			continue
		}
		if f.Name == "update_mask" || f.Name == "field_mask" {
			continue
		}
		payload[f.Name] = sampleFieldValue(f)
		count++
		if count >= 6 {
			break
		}
	}
	if len(payload) == 0 {
		return ""
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw)
}

func buildCurlExample(m richMethod) string {
	if m.HTTPPath == "" {
		return ""
	}
	method := strings.ToUpper(m.HTTPMethod)
	if method == "" {
		method = "POST"
	}
	pathParams := map[string]bool{}
	resolvedPath := httpPathParamRe.ReplaceAllStringFunc(m.HTTPPath, func(tok string) string {
		param := strings.TrimSuffix(strings.TrimPrefix(tok, "{"), "}")
		pathParams[param] = true
		if i := strings.LastIndex(param, "."); i >= 0 {
			pathParams[param[i+1:]] = true
		}
		return "demo_01"
	})
	var b strings.Builder
	fmt.Fprintf(&b, "curl -X %s \"http://127.0.0.1:8000%s\"", method, resolvedPath)
	if !m.Public {
		b.WriteString(" \\\n  -H \"Authorization: Bearer <token>\"")
	}
	if method == "POST" || method == "PUT" || method == "PATCH" {
		if body := buildSampleJSON(m.Request, pathParams); body != "" {
			b.WriteString(" \\\n  -H \"Content-Type: application/json\" \\\n  -d '" + body + "'")
		}
	}
	return b.String()
}

func buildGrpcurlExample(svcFull string, m richMethod) string {
	var b strings.Builder
	b.WriteString("grpcurl -plaintext")
	if !m.Public {
		b.WriteString(" \\\n  -H \"authorization: Bearer <token>\"")
	}
	if body := buildSampleJSON(m.Request, map[string]bool{}); body != "" {
		b.WriteString(" \\\n  -d '" + body + "'")
	}
	fmt.Fprintf(&b, " \\\n  127.0.0.1:9000 %s/%s", svcFull, m.Name)
	return b.String()
}

func htmlMethodPill(method string) string {
	u := strings.ToUpper(strings.TrimSpace(method))
	cls := "sf-mini-grpc"
	switch u {
	case "GET":
		cls = "sf-mini-get"
	case "POST":
		cls = "sf-mini-post"
	case "PUT":
		cls = "sf-mini-put"
	case "PATCH":
		cls = "sf-mini-patch"
	case "DELETE":
		cls = "sf-mini-delete"
	default:
		if u == "" {
			u = "gRPC"
		}
	}
	return fmt.Sprintf(`<span class="sf-mini-badge %s">%s</span>`, cls, u)
}

func htmlStatusPill(code uint32) string {
	cls := "sf-mini-grpc"
	switch {
	case code >= 500:
		cls = "sf-mini-delete"
	case code == 409 || code == 429:
		cls = "sf-mini-put"
	case code >= 400:
		cls = "sf-mini-post"
	case code >= 200 && code < 300:
		cls = "sf-mini-get"
	}
	return fmt.Sprintf(`<span class="sf-mini-badge %s">%d</span>`, cls, code)
}

func htmlBoolPill(v bool, yes, no string) string {
	if v {
		return fmt.Sprintf(`<span class="sf-mini-badge sf-mini-get">%s</span>`, yes)
	}
	return fmt.Sprintf(`<span class="sf-mini-muted">%s</span>`, no)
}

func htmlPhasePill(phase string) string {
	p := strings.ToUpper(strings.TrimSpace(phase))
	if p == "" {
		p = "P1"
	}
	cls := "sf-mini-accent"
	if p != "P1" {
		cls = "sf-mini-put"
	}
	return fmt.Sprintf(`<span class="sf-mini-badge %s">%s</span>`, cls, p)
}

func mdxFieldBadges(f richField) string {
	var parts []string
	if f.PII {
		parts = append(parts, `<span class="sf-mini-badge sf-mini-delete">PII</span>`)
	}
	if f.Unique {
		parts = append(parts, `<span class="sf-mini-badge sf-mini-accent">unique</span>`)
	}
	if f.Index {
		parts = append(parts, `<span class="sf-mini-badge sf-mini-post">index</span>`)
	}
	if f.Filterable {
		parts = append(parts, `<span class="sf-mini-badge sf-mini-get">filterable</span>`)
	}
	if f.Sortable {
		parts = append(parts, `<span class="sf-mini-badge sf-mini-grpc">sortable</span>`)
	}
	if f.Immutable {
		parts = append(parts, `<span class="sf-mini-badge sf-mini-put">immutable</span>`)
	}
	if f.Column != "" {
		parts = append(parts, "`col="+f.Column+"`")
	}
	if f.SQLType != "" {
		parts = append(parts, "`"+f.SQLType+"`")
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " ")
}

func mdxFieldTable(fields []richField) string {
	if len(fields) == 0 {
		return "_无字段。_\n"
	}
	rows := make([][]string, 0, len(fields))
	for _, f := range fields {
		rows = append(rows, []string{
			"`" + f.Name + "`",
			"`" + f.Type + "`",
			mdxCell(f.Comment),
			mdxFieldBadges(f),
		})
	}
	return mdxTable([]string{"字段", "类型", "说明", "约束 / 元数据"}, rows)
}

func authInfo(m richMethod) (label, kind string) {
	if !m.HasAuth {
		return "未声明", "undeclared"
	}
	if m.Public {
		return "公开", "public"
	}
	var parts []string
	if len(m.Roles) > 0 {
		parts = append(parts, "角色 "+strings.Join(m.Roles, "/"))
	}
	if len(m.Permissions) > 0 {
		parts = append(parts, strings.Join(m.Permissions, ", "))
	}
	if m.ScopeField != "" {
		parts = append(parts, "scope:"+m.ScopeField)
	}
	if len(parts) == 0 {
		return "已声明", "rbac"
	}
	return strings.Join(parts, " · "), "rbac"
}

func (ref *reference) knownMaps() (svcs map[string]string, tables map[string]bool) {
	svcs = map[string]string{}
	if ref.Docs != nil {
		for _, s := range ref.Docs.Services {
			svcs[s.FullName] = s.Slug
			svcs[s.Name] = s.Slug
		}
	}
	tables = map[string]bool{}
	if ref.DB != nil {
		for _, t := range ref.DB.Tables {
			tables[t.Name] = true
		}
	}
	return svcs, tables
}

func (ref *reference) productOverviewMDX(site docSite, slug string) string {
	imp := docsImportPrefix(slug)
	var b strings.Builder
	fmt.Fprintf(&b, "import PersonaGrid from %s;\n", jsonString(imp+"PersonaGrid.astro"))
	fmt.Fprintf(&b, "import ModuleCards from %s;\n", jsonString(imp+"ModuleCards.astro"))
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))

	svcCount := 0
	rpcCount := 0
	if ref.Docs != nil {
		svcCount = len(ref.Docs.Services)
		for _, s := range ref.Docs.Services {
			rpcCount += len(s.Methods)
		}
	}
	tableCount := 0
	if ref.DB != nil {
		tableCount = len(ref.DB.Tables)
	}
	metrics := []map[string]any{
		{"label": "产品模块", "value": len(site.Modules)},
		{"label": "领域服务", "value": svcCount},
		{"label": "RPC 接口", "value": rpcCount},
		{"label": "数据表", "value": tableCount},
	}
	if len(site.Acceptance) > 0 {
		metrics = append(metrics, map[string]any{"label": "验收场景", "value": len(site.Acceptance)})
	}
	rawMetrics, _ := json.Marshal(metrics)
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	if site.Overview != nil {
		if pos := strings.TrimSpace(site.Overview.Positioning); pos != "" {
			b.WriteString(":::note[产品定位]\n")
			b.WriteString(mdxInlineSafe(pos) + "\n")
			b.WriteString(":::\n\n")
		}
		if len(site.Overview.PainPoints) > 0 || len(site.Overview.Principles) > 0 {
			b.WriteString("<div class=\"sf-two-col\">\n")
			if len(site.Overview.PainPoints) > 0 {
				b.WriteString("<section class=\"sf-surface-panel\">\n<h3>背景与痛点</h3>\n<ol>\n")
				for _, p := range site.Overview.PainPoints {
					fmt.Fprintf(&b, "<li>%s</li>\n", mdxInlineSafe(p))
				}
				b.WriteString("</ol>\n</section>\n")
			}
			if len(site.Overview.Principles) > 0 {
				b.WriteString("<section class=\"sf-surface-panel\">\n<h3>核心原则</h3>\n<ul>\n")
				for _, p := range site.Overview.Principles {
					fmt.Fprintf(&b, "<li>%s</li>\n", mdxInlineSafe(p))
				}
				b.WriteString("</ul>\n</section>\n")
			}
			b.WriteString("</div>\n\n")
		}
	}

	if len(site.Personas) > 0 {
		b.WriteString("## 目标角色\n\n")
		type jsPersona struct {
			Name        string   `json:"name"`
			Role        string   `json:"role"`
			Description string   `json:"description"`
			Permissions []string `json:"permissions"`
		}
		list := make([]jsPersona, 0, len(site.Personas))
		for _, p := range site.Personas {
			list = append(list, jsPersona{
				Name:        p.Name,
				Role:        p.Role,
				Description: p.Description,
				Permissions: p.Permissions,
			})
		}
		raw, _ := json.Marshal(list)
		fmt.Fprintf(&b, "<PersonaGrid personas={%s} />\n\n", string(raw))
	}

	if len(site.Modules) > 0 {
		b.WriteString("## 产品模块全景\n\n")
		type jsMod struct {
			ID       string   `json:"id"`
			Name     string   `json:"name"`
			Phase    string   `json:"phase"`
			Summary  string   `json:"summary"`
			Services []string `json:"services"`
		}
		list := make([]jsMod, 0, len(site.Modules))
		for _, m := range site.Modules {
			list = append(list, jsMod{
				ID:       m.ID,
				Name:     m.Name,
				Phase:    m.Phase,
				Summary:  m.Summary,
				Services: m.Services,
			})
		}
		raw, _ := json.Marshal(list)
		fmt.Fprintf(&b, "<ModuleCards modules={%s} />\n\n", string(raw))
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
			var links []string
			for _, s := range svcs {
				links = append(links, fmt.Sprintf("[`%s`](/services/%s/)", s.Name, s.Slug))
				rpcCount += len(s.Methods)
			}
			rows = append(rows, []string{"`" + d + "`", strings.Join(links, ", "), fmt.Sprint(rpcCount)})
		}
		b.WriteString(mdxTable([]string{"领域", "服务 / 模块", "RPC 数"}, rows))
	}
	return b.String()
}

func (ref *reference) moduleMDX(mod docModule, slug string) string {
	_ = slug
	var b strings.Builder
	b.WriteString("<div class=\"sf-meta-strip not-content\">\n")
	if mod.Phase != "" {
		b.WriteString(htmlPhasePill(mod.Phase) + "\n")
	}
	for _, d := range mod.Domains {
		fmt.Fprintf(&b, "<code class=\"sf-chip\">domain:%s</code>\n", mdxInlineSafe(d))
	}
	b.WriteString("</div>\n\n")

	if len(mod.Concepts) > 0 {
		b.WriteString("## 核心概念\n\n")
		b.WriteString("<div class=\"sf-card-grid-2 not-content\">\n")
		for _, c := range mod.Concepts {
			b.WriteString("<div class=\"sf-surface-panel\">\n")
			fmt.Fprintf(&b, "<h3 class=\"sf-card-title\">%s</h3>\n", mdxInlineSafe(c.Term))
			fmt.Fprintf(&b, "<p class=\"sf-card-desc\">%s</p>\n", mdxInlineSafe(c.Description))
			b.WriteString("</div>\n")
		}
		b.WriteString("</div>\n\n")
	}
	if len(mod.Invariants) > 0 {
		b.WriteString("## 业务规则与不变量\n\n")
		b.WriteString(":::tip[强制约束]\n")
		for i, inv := range mod.Invariants {
			fmt.Fprintf(&b, "%d. %s\n", i+1, mdxInlineSafe(inv))
		}
		b.WriteString(":::\n\n")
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
				anchor := strings.ToLower(m.Name)
				route := htmlMethodPill("gRPC") + " internal"
				if m.HTTPPath != "" {
					route = htmlMethodPill(m.HTTPMethod) + " `" + m.HTTPPath + "`"
				}
				auth, _ := authInfo(m)
				rows = append(rows, []string{
					fmt.Sprintf("[`%s`](/services/%s/)", s.Name, s.Slug),
					fmt.Sprintf("[`%s`](/services/%s/#%s)", m.Name, s.Slug, anchor),
					route,
					mdxCell(auth),
					mdxCell(m.Comment),
				})
			}
		}
		if len(rows) > 0 {
			b.WriteString(mdxTable([]string{"服务", "RPC", "路由", "鉴权", "说明"}, rows))
		}
	}
	return b.String()
}

func (ref *reference) workflowsMDX(site docSite, slug string) string {
	_ = slug
	var b strings.Builder
	b.WriteString("import { Steps } from \"@astrojs/starlight/components\";\n\n")
	knownSvcs, _ := ref.knownMaps()
	for _, wf := range site.Workflows {
		fmt.Fprintf(&b, "## %s\n\n", mdxInlineSafe(wf.Title))
		if wf.Description != "" {
			b.WriteString(mdxInlineSafe(wf.Description) + "\n\n")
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
		if len(wf.Steps) > 0 {
			b.WriteString("<Steps>\n\n")
			for _, st := range wf.Steps {
				line := fmt.Sprintf("1. **%s → %s**：%s", mdxInlineSafe(st.Actor), mdxInlineSafe(st.Target), mdxInlineSafe(st.Action))
				if st.RPC != "" {
					if idx := strings.LastIndex(st.RPC, "."); idx > 0 {
						svcFull := st.RPC[:idx]
						rpcName := st.RPC[idx+1:]
						if sSlug, ok := knownSvcs[svcFull]; ok {
							line += fmt.Sprintf(" · [`%s`](/services/%s/#%s)", st.RPC, sSlug, strings.ToLower(rpcName))
						} else {
							line += fmt.Sprintf(" · `%s`", st.RPC)
						}
					} else {
						line += fmt.Sprintf(" · `%s`", st.RPC)
					}
				}
				if st.Event != "" {
					line += fmt.Sprintf(" · 事件 `%s`", st.Event)
				}
				b.WriteString(line + "\n\n")
			}
			b.WriteString("</Steps>\n\n")
		}
	}
	return b.String()
}

func (ref *reference) acceptanceMDX(site docSite, slug string) string {
	imp := docsImportPrefix(slug)
	var b strings.Builder
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))
	p1, p2, withRef := 0, 0, 0
	for _, a := range site.Acceptance {
		if strings.EqualFold(a.Phase, "P2") {
			p2++
		} else {
			p1++
		}
		if a.TestRef != "" {
			withRef++
		}
	}
	rawMetrics, _ := json.Marshal([]map[string]any{
		{"label": "验收场景", "value": len(site.Acceptance)},
		{"label": "P1 核心", "value": p1},
		{"label": "P2 演进", "value": p2},
		{"label": "关联验证项", "value": withRef},
	})
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	var rows [][]string
	for _, a := range site.Acceptance {
		testRef := "—"
		if a.TestRef != "" {
			testRef = "`" + a.TestRef + "`"
		}
		rows = append(rows, []string{
			"`" + a.ID + "`",
			htmlPhasePill(a.Phase),
			mdxCell(a.Scenario),
			mdxCell(a.Expected),
			testRef,
		})
	}
	b.WriteString(mdxTable([]string{"编号", "分期", "操作场景", "预期结果", "自动化验证"}, rows))
	return b.String()
}

func (ref *reference) architectureMDX(slug string) string {
	imp := docsImportPrefix(slug)
	knownSvcs, knownTables := ref.knownMaps()
	var b strings.Builder
	b.WriteString("import { Tabs, TabItem } from \"@astrojs/starlight/components\";\n")
	if strings.TrimSpace(ref.C4) != "" {
		fmt.Fprintf(&b, "import LikeC4Canvas from %s;\n\n", jsonString(imp+"LikeC4Canvas.astro"))
		b.WriteString("<LikeC4Canvas />\n\n")
	} else {
		b.WriteString("\n")
	}
	g := ref.Graph
	if g == nil || (len(g.Nodes) == 0 && len(g.Edges) == 0) {
		return b.String() + "_未定义服务依赖或事件。_\n"
	}

	b.WriteString("<Tabs>\n")
	b.WriteString("<TabItem label=\"节点与依赖\">\n\n")
	rows := make([][]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		idCell := "`" + n.ID + "`"
		if sSlug, ok := knownSvcs[n.ID]; ok {
			idCell = fmt.Sprintf("[`%s`](/services/%s/)", n.ID, sSlug)
		} else if strings.HasPrefix(n.ID, "db:") && knownTables[strings.TrimPrefix(n.ID, "db:")] {
			idCell = fmt.Sprintf("[`%s`](/database/%s/)", n.ID, strings.TrimPrefix(n.ID, "db:"))
		}
		rows = append(rows, []string{idCell, n.Kind, n.DeploymentUnit, n.Domain, n.Owner, mdxCell(n.Summary)})
	}
	b.WriteString(mdxTable([]string{"节点", "类型", "部署单元", "域", "负责人", "说明"}, rows))
	if len(g.Edges) > 0 {
		b.WriteString("\n### 依赖与事件边\n\n")
		eRows := make([][]string, 0, len(g.Edges))
		for _, e := range g.Edges {
			eRows = append(eRows, []string{"`" + e.From + "`", mdxCell(e.Kind + " → " + e.Label), "`" + e.To + "`"})
		}
		b.WriteString(mdxTable([]string{"起点", "关系", "终点"}, eRows))
	}
	if len(g.TopologicalOrder) > 0 {
		b.WriteString("\n### 拓扑顺序\n\n")
		fmt.Fprintf(&b, "`%s`\n", strings.Join(g.TopologicalOrder, "` → `"))
	}
	b.WriteString("\n</TabItem>\n")
	if strings.TrimSpace(ref.Mermaid) != "" {
		b.WriteString("<TabItem label=\"Mermaid 静态图\">\n\n```mermaid\n")
		b.WriteString(strings.TrimSpace(ref.Mermaid))
		b.WriteString("\n```\n\n</TabItem>\n")
	}
	b.WriteString("</Tabs>\n")
	return b.String()
}

func (ref *reference) serviceMDX(s *richService, slug string) string {
	imp := docsImportPrefix(slug)
	knownSvcs, knownTables := ref.knownMaps()
	var b strings.Builder
	b.WriteString("import { Tabs, TabItem } from \"@astrojs/starlight/components\";\n")
	fmt.Fprintf(&b, "import MethodCard from %s;\n", jsonString(imp+"MethodCard.astro"))
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))

	httpCount := 0
	for _, m := range s.Methods {
		if m.HTTPPath != "" {
			httpCount++
		}
	}
	kindLabel := "公开服务"
	if s.Internal {
		kindLabel = "内部模块"
	}
	rawMetrics, _ := json.Marshal([]map[string]any{
		{"label": "RPC 方法", "value": len(s.Methods)},
		{"label": "HTTP 路由", "value": httpCount},
		{"label": "部署单元", "value": s.DeploymentUnit},
		{"label": "访问级别", "value": kindLabel},
	})
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	fmt.Fprintf(&b, ":::note[契约来源]\n由 `sf docs` 从 `%s` 自动生成，请勿手工编辑。\n:::\n\n", s.Source)

	rows := [][]string{
		{"**全名**", "`" + s.FullName + "`"},
		{"**域**", mdxCell(s.Domain)},
		{"**负责人**", mdxCell(s.Owner)},
		{"**部署单元**", "`" + s.DeploymentUnit + "`"},
	}
	if len(s.DependsOn) > 0 {
		links := make([]string, 0, len(s.DependsOn))
		for _, dep := range s.DependsOn {
			if sSlug, ok := knownSvcs[dep]; ok {
				links = append(links, fmt.Sprintf("[`%s`](/services/%s/)", dep, sSlug))
			} else if strings.HasPrefix(dep, "db:") && knownTables[strings.TrimPrefix(dep, "db:")] {
				links = append(links, fmt.Sprintf("[`%s`](/database/%s/)", dep, strings.TrimPrefix(dep, "db:")))
			} else {
				links = append(links, "`"+dep+"`")
			}
		}
		rows = append(rows, []string{"**依赖**", strings.Join(links, ", ")})
	}
	if len(s.ConsumesEvents) > 0 {
		rows = append(rows, []string{"**消费事件**", codeList(s.ConsumesEvents)})
	}
	b.WriteString(mdxTable([]string{"属性", "值"}, rows))

	if len(s.Methods) == 0 {
		b.WriteString("\n_未定义 RPC 方法。_\n")
		return b.String()
	}

	b.WriteString("\n## 接口速览\n\n")
	qRows := make([][]string, 0, len(s.Methods))
	for _, m := range s.Methods {
		route := htmlMethodPill("gRPC") + " `/" + s.FullName + "/" + m.Name + "`"
		if m.HTTPPath != "" {
			route = htmlMethodPill(m.HTTPMethod) + " `" + m.HTTPPath + "`"
		}
		auth, _ := authInfo(m)
		qRows = append(qRows, []string{
			fmt.Sprintf("[`%s`](#%s)", m.Name, strings.ToLower(m.Name)),
			route,
			mdxCell(auth),
			mdxCell(m.Comment),
		})
	}
	b.WriteString(mdxTable([]string{"方法", "路由", "鉴权", "说明"}, qRows))

	b.WriteString("\n## RPC 方法\n\n")
	for _, m := range s.Methods {
		fmt.Fprintf(&b, "### %s\n\n", m.Name)
		auth, authKind := authInfo(m)
		rate := ""
		if m.RateLimit > 0 {
			rate = fmt.Sprintf("%d/min (%s)", m.RateLimit, m.RateScope)
		}
		cache := ""
		if m.CacheTTL > 0 {
			cache = fmt.Sprintf("%ds (%s)", m.CacheTTL, strings.Join(m.CacheKeys, ", "))
		}
		timeout := ""
		if m.TimeoutMS > 0 {
			timeout = fmt.Sprintf("%dms", m.TimeoutMS)
		}
		emitsJSON, _ := json.Marshal(m.EmitsEvents)
		if len(m.EmitsEvents) == 0 {
			emitsJSON = []byte("[]")
		}
		fmt.Fprintf(&b, "<MethodCard\n  name={%s}\n  httpMethod={%s}\n  httpPath={%s}\n  grpcPath={%s}\n  auth={%s}\n  authKind={%s}\n  idempotent={%t}\n  audit={%t}\n  rateLimit={%s}\n  cache={%s}\n  transaction={%s}\n  timeout={%s}\n  emits={%s}\n  summary={%s}\n/>\n\n",
			jsonString(m.Name),
			jsonString(m.HTTPMethod),
			jsonString(m.HTTPPath),
			jsonString("/"+s.FullName+"/"+m.Name),
			jsonString(auth),
			jsonString(authKind),
			m.Idempotent,
			m.AuditLog,
			jsonString(rate),
			jsonString(cache),
			jsonString(m.Transaction),
			jsonString(timeout),
			string(emitsJSON),
			jsonString(m.Comment),
		)

		curlEx := buildCurlExample(m)
		grpcEx := buildGrpcurlExample(s.FullName, m)
		b.WriteString("<Tabs>\n")
		if curlEx != "" {
			b.WriteString("<TabItem label=\"cURL\">\n\n```sh\n" + curlEx + "\n```\n\n</TabItem>\n")
		}
		b.WriteString("<TabItem label=\"grpcurl\">\n\n```sh\n" + grpcEx + "\n```\n\n</TabItem>\n")
		b.WriteString("</Tabs>\n\n")

		b.WriteString("#### 请求字段\n\n")
		b.WriteString(mdxFieldTable(m.Request))
		if len(m.Response) > 0 && m.Output != "google.protobuf.Empty" {
			b.WriteString("\n#### 响应字段\n\n")
			b.WriteString(mdxFieldTable(m.Response))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (ref *reference) rbacMDX(slug string) string {
	imp := docsImportPrefix(slug)
	d := ref.Docs
	var b strings.Builder
	b.WriteString("import { Tabs, TabItem } from \"@astrojs/starlight/components\";\n")
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))

	publicOps := 0
	rbacOps := 0
	roles := map[string]bool{}
	perms := map[string]bool{}
	for _, svc := range d.Services {
		if svc.Internal {
			continue
		}
		for _, m := range svc.Methods {
			if m.HasAuth && m.Public {
				publicOps++
			} else if len(m.Roles) > 0 || len(m.Permissions) > 0 {
				rbacOps++
			}
			for _, r := range m.Roles {
				roles[r] = true
			}
			for _, p := range m.Permissions {
				perms[p] = true
			}
		}
	}
	rawMetrics, _ := json.Marshal([]map[string]any{
		{"label": "公开接口", "value": publicOps},
		{"label": "鉴权接口", "value": rbacOps},
		{"label": "角色数", "value": len(roles)},
		{"label": "权限点", "value": len(perms)},
	})
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	b.WriteString("<Tabs>\n")
	b.WriteString("<TabItem label=\"按接口路由\">\n\n")
	if len(d.RBAC) == 0 {
		b.WriteString("_未声明公开 RPC 方法。_\n")
	} else {
		rows := make([][]string, 0, len(d.RBAC))
		for _, r := range d.RBAC {
			rows = append(rows, []string{
				"`" + r.Service + "`",
				"`" + r.RPC + "`",
				mdxCell(r.Route),
				mdxCell(r.Auth),
				mdxCell(r.Cache),
				mdxCell(r.RateLimit),
				htmlBoolPill(r.Idempotent, "是", "—"),
				htmlBoolPill(r.Audit, "是", "—"),
			})
		}
		b.WriteString(mdxTable([]string{"服务", "RPC", "HTTP 路由", "鉴权 / 权限", "缓存", "限流", "幂等", "审计"}, rows))
	}
	b.WriteString("\n</TabItem>\n")
	pivot := strings.TrimPrefix(d.roleCapabilityMarkdown(), "\n## 按角色与权限透视\n\n")
	if strings.TrimSpace(pivot) != "" {
		b.WriteString("<TabItem label=\"按角色与权限透视\">\n\n")
		b.WriteString(mdxEscapeText(pivot) + "\n</TabItem>\n")
	}
	b.WriteString("</Tabs>\n")
	return b.String()
}

func (ref *reference) errorMDX(slug string) string {
	imp := docsImportPrefix(slug)
	d := ref.Docs
	var b strings.Builder
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))

	c4, c5, retryable := 0, 0, 0
	for _, e := range d.Errors {
		if e.HTTPStatus >= 500 {
			c5++
		} else if e.HTTPStatus >= 400 {
			c4++
		}
		if e.Retryable {
			retryable++
		}
	}
	rawMetrics, _ := json.Marshal([]map[string]any{
		{"label": "错误码总数", "value": len(d.Errors)},
		{"label": "4xx 客户端错误", "value": c4},
		{"label": "5xx 服务端错误", "value": c5},
		{"label": "可重试", "value": retryable},
	})
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	if len(d.Errors) == 0 {
		return b.String() + "_未声明错误原因。_\n"
	}
	rows := make([][]string, 0, len(d.Errors))
	for _, e := range d.Errors {
		rows = append(rows, []string{
			"`" + e.Code + "`",
			htmlStatusPill(e.HTTPStatus),
			htmlBoolPill(e.Retryable, "可重试", "不重试"),
			mdxCell(e.Message),
			"`" + e.I18nKey + "`",
		})
	}
	b.WriteString(mdxTable([]string{"错误码", "HTTP", "重试策略", "默认消息", "i18n Key"}, rows))
	return b.String()
}

func (ref *reference) eventMDX(slug string) string {
	imp := docsImportPrefix(slug)
	d := ref.Docs
	knownSvcs, _ := ref.knownMaps()
	var b strings.Builder
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))

	producers, consumers := 0, 0
	for _, e := range d.Events {
		producers += len(e.Producers)
		consumers += len(e.Consumers)
	}
	rawMetrics, _ := json.Marshal([]map[string]any{
		{"label": "领域事件", "value": len(d.Events)},
		{"label": "生产入口", "value": producers},
		{"label": "消费订阅", "value": consumers},
	})
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	if len(d.Events) == 0 {
		return b.String() + "_未声明领域事件。_\n"
	}
	linkItems := func(items []string, isMethod bool) string {
		if len(items) == 0 {
			return "—"
		}
		out := make([]string, 0, len(items))
		for _, it := range items {
			if isMethod {
				if idx := strings.LastIndex(it, "."); idx > 0 {
					if sSlug, ok := knownSvcs[it[:idx]]; ok {
						out = append(out, fmt.Sprintf("[`%s`](/services/%s/#%s)", it, sSlug, strings.ToLower(it[idx+1:])))
						continue
					}
				}
			} else if sSlug, ok := knownSvcs[it]; ok {
				out = append(out, fmt.Sprintf("[`%s`](/services/%s/)", it, sSlug))
				continue
			}
			out = append(out, "`"+it+"`")
		}
		return strings.Join(out, ", ")
	}
	rows := make([][]string, 0, len(d.Events))
	for _, e := range d.Events {
		rows = append(rows, []string{
			"`" + e.Name + "`",
			linkItems(e.Producers, true),
			linkItems(e.Consumers, false),
		})
	}
	b.WriteString(mdxTable([]string{"事件", "生产者", "消费者"}, rows))
	return b.String()
}

func (ref *reference) piiMDX(slug string) string {
	_ = slug
	d := ref.Docs
	var b strings.Builder
	b.WriteString(":::caution[自动脱敏保障]\n标记 `(sf.v1.field).pii = true` 的字段会在生成的 `sf policy` 中间件层自动脱敏，防止敏感数据进入日志或审计载荷。\n:::\n\n")
	if len(d.PII) == 0 {
		return b.String() + "_未声明 PII 字段。_\n"
	}
	rows := make([][]string, 0, len(d.PII))
	for _, p := range d.PII {
		rows = append(rows, []string{
			"`" + p.Field + "`",
			"`" + p.Type + "`",
			`<span class="sf-mini-badge sf-mini-delete">PII</span> ` + mdxCell(p.Protection),
		})
	}
	b.WriteString(mdxTable([]string{"Proto 字段", "类型", "保护方式"}, rows))
	return b.String()
}

func (ref *reference) databaseOverviewMDX(slug string) string {
	imp := docsImportPrefix(slug)
	var b strings.Builder
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))
	if ref.DB == nil || len(ref.DB.Tables) == 0 {
		return b.String() + "_未定义数据库表。_\n"
	}
	cols, idxs := 0, 0
	for _, t := range ref.DB.Tables {
		cols += len(t.Columns)
		idxs += len(t.Indexes)
	}
	rawMetrics, _ := json.Marshal([]map[string]any{
		{"label": "数据表", "value": len(ref.DB.Tables)},
		{"label": "字段总数", "value": cols},
		{"label": "索引总数", "value": idxs},
		{"label": "外键关系", "value": len(ref.DB.Relations)},
	})
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	fmt.Fprintf(&b, "数据库：`%s`", ref.DB.Name)
	if ref.DB.Driver.Name != "" {
		fmt.Fprintf(&b, " · 驱动：`%s`", ref.DB.Driver.Name)
	}
	b.WriteString("\n\n")

	tables := append([]dbsnapshot.Table(nil), ref.DB.Tables...)
	sort.Slice(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })
	rows := make([][]string, 0, len(tables))
	for _, t := range tables {
		rows = append(rows, []string{
			fmt.Sprintf("[`%s`](/database/%s/)", t.Name, t.Name),
			fmt.Sprint(len(t.Columns)),
			fmt.Sprint(len(t.Indexes)),
			fmt.Sprint(len(t.Constraints)),
		})
	}
	b.WriteString(mdxTable([]string{"表", "列数", "索引", "约束"}, rows))
	if er := ref.erDiagramMarkdown(); er != "" {
		b.WriteString("\n## 实体关系图（ER）\n\n")
		b.WriteString(er)
	}
	return b.String()
}

func (ref *reference) tableMDX(t dbsnapshot.Table, relations []dbsnapshot.Relation, slug string) string {
	imp := docsImportPrefix(slug)
	_, knownTables := ref.knownMaps()
	var b strings.Builder
	b.WriteString("import { Tabs, TabItem } from \"@astrojs/starlight/components\";\n")
	fmt.Fprintf(&b, "import MetricBar from %s;\n\n", jsonString(imp+"MetricBar.astro"))

	rawMetrics, _ := json.Marshal([]map[string]any{
		{"label": "列数", "value": len(t.Columns)},
		{"label": "索引", "value": len(t.Indexes)},
		{"label": "约束", "value": len(t.Constraints)},
		{"label": "外键关系", "value": len(relations)},
	})
	fmt.Fprintf(&b, "<MetricBar items={%s} />\n\n", string(rawMetrics))

	b.WriteString("## 列定义\n\n")
	rows := make([][]string, 0, len(t.Columns))
	for _, c := range t.Columns {
		def := "—"
		if c.Default != nil {
			def = "`" + *c.Default + "`"
		}
		rows = append(rows, []string{"`" + c.Name + "`", "`" + c.Type + "`", htmlBoolPill(c.Nullable, "可空", "非空"), mdxCell(def)})
	}
	b.WriteString(mdxTable([]string{"列名", "类型", "可空", "默认值"}, rows))

	if len(t.Indexes) > 0 || len(t.Constraints) > 0 || len(relations) > 0 {
		b.WriteString("\n## 结构细节\n\n<Tabs>\n")
		if len(t.Indexes) > 0 {
			b.WriteString("<TabItem label=\"索引\">\n\n")
			for _, idx := range t.Indexes {
				fmt.Fprintf(&b, "### `%s`\n\n```sql\n%s\n```\n\n", idx.Name, strings.TrimSpace(idx.Def))
			}
			b.WriteString("</TabItem>\n")
		}
		if len(t.Constraints) > 0 {
			b.WriteString("<TabItem label=\"约束\">\n\n")
			for _, c := range t.Constraints {
				fmt.Fprintf(&b, "### `%s`\n\n```sql\n%s\n```\n\n", c.Name, strings.TrimSpace(c.Def))
			}
			b.WriteString("</TabItem>\n")
		}
		if len(relations) > 0 {
			b.WriteString("<TabItem label=\"外键关系\">\n\n")
			for _, r := range relations {
				parent := "`" + r.ParentTable + "`"
				if knownTables[r.ParentTable] {
					parent = fmt.Sprintf("[`%s`](/database/%s/)", r.ParentTable, r.ParentTable)
				}
				fmt.Fprintf(&b, "- `%s(%s)` → %s(`%s`)\n", r.Table, strings.Join(r.Columns, ", "), parent, strings.Join(r.ParentColumns, ", "))
			}
			b.WriteString("\n</TabItem>\n")
		}
		b.WriteString("</Tabs>\n")
	}
	return b.String()
}

func (ref *reference) aiIndexMDX(slug string) string {
	imp := docsImportPrefix(slug)
	d := ref.Docs
	var b strings.Builder
	b.WriteString("import { CardGrid, LinkCard } from \"@astrojs/starlight/components\";\n")
	fmt.Fprintf(&b, "import CopyContextBanner from %s;\n\n", jsonString(imp+"CopyContextBanner.astro"))
	b.WriteString("<CopyContextBanner\n  title=\"全站 AI 上下文索引\"\n  description=\"可一键复制全站纯净 Markdown（llms-full.txt）或打开 llms.txt 索引，直接供编码助手与 Agent 读取。\"\n  fullUrl=\"/llms-full.txt\"\n  indexUrl=\"/llms.txt\"\n/>\n\n")
	if len(d.Services) == 0 {
		return b.String() + "_未定义服务。_\n"
	}
	b.WriteString("## 按服务选择上下文包\n\n<CardGrid>\n")
	for _, s := range d.Services {
		desc := s.Summary
		if desc == "" {
			desc = fmt.Sprintf("domain: %s · %d 个 RPC", s.Domain, len(s.Methods))
		}
		fmt.Fprintf(&b, "<LinkCard title={%s} description={%s} href={%s} />\n",
			jsonString(s.Name+" · "+s.DeploymentUnit),
			jsonString(desc),
			jsonString("/ai-context/"+s.Slug+"/"),
		)
	}
	b.WriteString("</CardGrid>\n")
	return b.String()
}

func (ref *reference) aiContextMDX(s *richService, slug string) string {
	imp := docsImportPrefix(slug)
	var b strings.Builder
	fmt.Fprintf(&b, "import CopyContextBanner from %s;\n\n", jsonString(imp+"CopyContextBanner.astro"))
	fmt.Fprintf(&b, "<CopyContextBanner\n  title={%s}\n  description=\"编辑该服务业务代码前，先一键复制纯净 Markdown 上下文交给编码助手。\"\n  rawUrl={%s}\n  indexUrl=\"/llms.txt\"\n/>\n\n",
		jsonString("AI Context Pack · "+s.Name),
		jsonString("/raw/ai-context/"+s.Slug+".md"),
	)
	body := stripLeadingH1(s.aiContextMarkdown())
	if strings.HasPrefix(body, "> ") {
		if nl := strings.IndexByte(body, '\n'); nl >= 0 {
			body = strings.TrimLeft(body[nl+1:], "\n")
		}
	}
	// Escape any dynamic braces/angles outside code spans/fences.
	b.WriteString(mdxEscapeText(body))
	return b.String()
}
