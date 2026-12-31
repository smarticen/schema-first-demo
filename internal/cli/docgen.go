package cli

import (
	"bytes"
	"embed"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"text/template"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/dbsnapshot"
	"schema-first-demo/internal/plugin/sftopology"
)

//go:embed docgen_templates/*.md.tmpl
var docTemplatesFS embed.FS

var docTemplates = template.Must(template.New("").Funcs(template.FuncMap{
	"mdTable":             mdTable,
	"fieldTable":          fieldTable,
	"authLabel":           authLabel,
	"codeList":            codeList,
	"yesNo":               yesNo,
	"behaviorMarkdown":    behaviorMarkdown,
	"sanitizeMermaidType": sanitizeMermaidType,
	"sanitizeSeqActor":    sanitizeSeqActor,
	"join":                strings.Join,
	"trim":                strings.TrimSpace,
	"add1":                func(i int) int { return i + 1 },
}).ParseFS(docTemplatesFS, "docgen_templates/*.md.tmpl"))

func renderDocTemplate(name string, data any) string {
	var b bytes.Buffer
	if err := docTemplates.ExecuteTemplate(&b, name, data); err != nil {
		panic(fmt.Sprintf("render doc template %s: %v", name, err))
	}
	return b.String()
}

// The CLI owns site formatting. The topology plugin owns contract projection.
type richDocs sftopology.Reference
type richService = sftopology.Service
type richMethod = sftopology.Method
type richField = sftopology.Field
type richError = sftopology.Error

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

func fieldMetadata(f richField) string {
	var parts []string
	if f.Required {
		parts = append(parts, "必填")
	}
	parts = append(parts, f.Constraints...)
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
		rows = append(rows, []string{"`" + f.Name + "`", "`" + f.Type + "`", f.Comment, fieldMetadata(f)})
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

func architectureRows(s *richService) [][]string {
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

// Only use plain labels in Mermaid source. For arbitrary punctuation or a
// graph beyond Mermaid's limits, the explorer and table still show all data.
var diagramLabel = regexp.MustCompile(`^[\p{L}\p{N}_. -]+$`)

func behaviorDiagram(model *v2.BehaviorSpec) string {
	if len(model.Transitions) > 500 {
		return ""
	}
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart LR\n")
	ids := make(map[string]int, len(model.States))
	for i, state := range model.States {
		if !diagramLabel.MatchString(state) {
			return ""
		}
		ids[state] = i
		label := state
		if state == model.Initial {
			label += " · 初态"
		}
		if slices.Contains(model.Terminal, state) {
			label += " · 终态"
		}
		fmt.Fprintf(&b, "  s%d([\"%s\"])\n", i, label)
	}
	// Mermaid overwrites parallel self-loops. Combine their labels (and
	// other parallel edges) in declaration order, only in this diagram.
	type edge struct{ from, to int }
	var order []edge
	events := make(map[edge][]string)
	for _, step := range model.Transitions {
		if !diagramLabel.MatchString(step.Event) {
			return ""
		}
		key := edge{ids[step.Source], ids[step.Target]}
		if events[key] == nil {
			order = append(order, key)
		}
		events[key] = append(events[key], step.Event)
	}
	for _, key := range order {
		fmt.Fprintf(&b, "  s%d -->|\"%s\"| s%d\n", key.from, strings.Join(events[key], " / "), key.to)
	}
	if b.Len() > 50000 {
		return ""
	}
	return b.String() + "```\n\n"
}

// Contract labels can contain Markdown delimiters and line breaks.
func contractLabel(s string) string {
	s = strings.NewReplacer("\r", `\r`, "\n", `\n`).Replace(s)
	fence := "`"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	if len(fence) > 1 {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

// Keep the text export usable without JavaScript. State and event names
// are arbitrary labels, not identifiers or Markdown fragments.
func behaviorMarkdown(model *v2.BehaviorSpec) string {
	label := contractLabel
	var b strings.Builder
	fmt.Fprintf(&b, "初态 %s", label(model.Initial))
	if len(model.Terminal) > 0 {
		terminal := make([]string, len(model.Terminal))
		for i, state := range model.Terminal {
			terminal[i] = label(state)
		}
		b.WriteString("　终态 " + strings.Join(terminal, "、"))
	}
	b.WriteString("\n\n")
	b.WriteString(behaviorDiagram(model))
	if len(model.Transitions) > 0 {
		rows := make([][]string, 0, len(model.Transitions))
		for _, step := range model.Transitions {
			rows = append(rows, []string{label(step.Source), label(step.Event), label(step.Target)})
		}
		b.WriteString(mdTable([]string{"源状态", "事件", "目标状态"}, rows))
	}
	return b.String()
}

func serviceMarkdown(s *richService) string {
	rows := [][]string{
		{"**全名**", "`" + s.FullName + "`"},
		{"**域**", s.Domain},
		{"**负责人**", s.Owner},
		{"**部署单元**", s.DeploymentUnit},
	}
	rows = append(rows, architectureRows(s)...)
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
	type methodView struct {
		Method   richMethod
		MetaText string
	}
	methods := make([]methodView, 0, len(s.Methods))
	for _, m := range s.Methods {
		var metaText string
		if len(m.Meta) > 0 {
			keys := sortedKeys(m.Meta)
			parts := make([]string, 0, len(keys))
			for _, k := range keys {
				parts = append(parts, fmt.Sprintf("`%s=%s`", k, m.Meta[k]))
			}
			metaText = strings.Join(parts, ", ")
		}
		methods = append(methods, methodView{Method: m, MetaText: metaText})
	}
	var behavior *v2.BehaviorSpec
	if s.Cell != nil {
		behavior = s.Cell.Behavior
	}
	return renderDocTemplate("service.md.tmpl", struct {
		Service         *richService
		OverviewHeaders []string
		OverviewRows    [][]string
		Execution       string
		Behavior        *v2.BehaviorSpec
		Methods         []methodView
	}{
		Service:         s,
		OverviewHeaders: []string{"属性", "值"},
		OverviewRows:    rows,
		Execution:       executionMarkdown(s),
		Behavior:        behavior,
		Methods:         methods,
	})
}

func aiContextMarkdown(s *richService) string {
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
	return renderDocTemplate("ai_context.md.tmpl", struct {
		Service         *richService
		ArchRows        [][]string
		ContractHeaders []string
		ContractRows    [][]string
	}{
		Service:         s,
		ArchRows:        architectureRows(s),
		ContractHeaders: []string{"方法", "HTTP", "请求", "响应", "鉴权", "发出事件"},
		ContractRows:    rows,
	})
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
	if ref.GoHTTP {
		b.WriteString("使用 OpenAPI 中的 ProtoJSON 字段名发送消息时，请将 `Content-Type` 和 `Accept` 均设为 `application/protojson`。默认的 `application/json` 按 Go 结构体标签读写，字段名见数据模型。\n\n")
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
	if ref.GoHTTP && len(schemas) > 0 {
		b.WriteString("HTTP 消息体使用 `application/protojson` 时按 OpenAPI 字段名读写，使用默认 `application/json` 时按 Proto 源字段名读写。前者按 Protobuf 规范处理枚举和 64 位整数。两种编码的路径与查询参数均遵循各接口定义。\n\n")
	}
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
		// Standard OpenAPI generation does not include Protovalidate.
		// OpenAPI keys are ProtoJSON names (including json_name overrides).
		fields := map[string]richField{}
		if ref.Docs != nil {
			for _, f := range ref.Docs.Models[name] {
				fields[f.JSONName] = f
			}
		}
		rows := make([][]string, 0, len(props))
		for _, p := range sortedKeys(props) {
			pv := anyMap(props[p])
			req := "否"
			field := fields[p]
			if required[p] || field.Required {
				req = "是"
			}
			label := "`" + p + "`"
			if ref.GoHTTP && field.Name != "" && field.Name != p {
				label += "（Proto 源字段 `" + field.Name + "`）"
			}
			rows = append(rows, []string{label, schemaLabel(pv), req, anyString(pv["description"]), codeList(field.Constraints)})
		}
		b.WriteString(mdTable([]string{"字段", "类型", "必填", "说明", "长度与集合约束"}, rows))
		b.WriteString("\n")
	}
	return b.String()
}

func (ref *reference) routingMarkdown() string {
	if ref.Public || ref.Graph == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(ref.channelMarkdown())
	for _, plan := range ref.Graph.Pipelines {
		fmt.Fprintf(&b, "\n## 本地流水线 `%s`\n\n", plan.Entry)
		var rows [][]string
		for i, step := range plan.Stages {
			rows = append(rows, []string{fmt.Sprint(i + 1), "`" + step.Service + "`", "`" + step.Input + "`", "`" + step.Output + "`", fmt.Sprint(step.Parallelism), fmt.Sprint(step.Capacity)})
		}
		b.WriteString(mdTable([]string{"顺序", "阶段", "输入", "输出", "并行度", "输入队列容量"}, rows))
	}
	if len(ref.Graph.PipelineWarnings) != 0 {
		b.WriteString("\n## 需要应用接线的流水线\n\n以下声明未生成完整的本地线性流水线。应用仍可复用独立的计算阶段。\n\n")
		for _, warning := range ref.Graph.PipelineWarnings {
			fmt.Fprintf(&b, "- %s\n", contractLabel(strings.TrimPrefix(warning, "[WARN] ")))
		}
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
	g := ref.Graph
	empty := g == nil || (len(g.Nodes) == 0 && len(g.Edges) == 0)
	var nodeRows, edgeRows [][]string
	var behaviorNodes []sftopology.Node
	var order, events []string
	var pipelineTables string
	if !empty {
		nodeRows = make([][]string, 0, len(g.Nodes))
		for _, n := range g.Nodes {
			nodeRows = append(nodeRows, []string{"`" + n.ID + "`", n.Kind, n.DeploymentUnit, n.Domain, n.Owner, n.Summary})
			if n.Behavior != nil {
				behaviorNodes = append(behaviorNodes, n)
			}
		}
		edgeRows = make([][]string, 0, len(g.Edges))
		for _, e := range g.Edges {
			edgeRows = append(edgeRows, []string{"`" + e.From + "`", e.Kind + " → " + e.Label, "`" + e.To + "`"})
		}
		pipelineTables = ref.routingMarkdown()
		order = ref.dependencyOrder()
		events = g.Events
	}
	return renderDocTemplate("topology.md.tmpl", struct {
		Empty          bool
		NodeHeaders    []string
		NodeRows       [][]string
		BehaviorNodes  []sftopology.Node
		EdgeHeaders    []string
		EdgeRows       [][]string
		PipelineTables string
		Order          []string
		Events         []string
		Mermaid        string
	}{
		Empty:          empty,
		NodeHeaders:    []string{"节点", "类型", "部署单元", "域", "负责人", "说明"},
		NodeRows:       nodeRows,
		BehaviorNodes:  behaviorNodes,
		EdgeHeaders:    []string{"起点", "关系", "终点"},
		EdgeRows:       edgeRows,
		PipelineTables: pipelineTables,
		Order:          order,
		Events:         events,
		Mermaid:        ref.Mermaid,
	})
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
		"[在新窗口打开 LikeC4 架构图](/likec4/index.html#/view/index)\n" + ref.routingMarkdown() + ref.behaviorIndex()
}

func (ref *reference) behaviorIndex() string {
	if ref.Public || ref.Docs == nil {
		return ""
	}
	var rows [][]string
	for _, svc := range ref.Docs.Services {
		if svc.Cell == nil || svc.Cell.Behavior == nil {
			continue
		}
		model := svc.Cell.Behavior
		rows = append(rows, []string{
			fmt.Sprintf("[`%s`](/services/%s/#behavior)", svc.FullName, svc.Slug),
			fmt.Sprint(len(model.States)), fmt.Sprint(len(model.Transitions)),
		})
	}
	if len(rows) == 0 {
		return ""
	}
	return "\n## Cell 行为模型\n\n选择一个服务，从初态开始演练契约允许的状态变化。\n\n" +
		mdTable([]string{"服务", "状态数", "迁移数"}, rows)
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

func catalogMarkdown(title, lead, empty string, headers []string, rows [][]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	if lead != "" {
		fmt.Fprintf(&b, "> %s\n\n", lead)
	}
	if len(rows) == 0 {
		if empty != "" {
			fmt.Fprintf(&b, "_%s_\n", empty)
		}
		return b.String()
	}
	b.WriteString(mdTable(headers, rows))
	return b.String()
}

func (d *richDocs) errorMarkdown() string {
	rows := make([][]string, 0, len(d.Errors))
	for _, e := range d.Errors {
		rows = append(rows, []string{"`" + e.Code + "`", fmt.Sprint(e.HTTPStatus), yesNo(e.Retryable), e.Message, "`" + e.I18nKey + "`"})
	}
	return catalogMarkdown(
		"错误目录",
		"自动提取自 `(errors.code)` / `(sf.arch.v2.error_contract)` 枚举值，Go 与 HTTP 错误映射共用这份目录。",
		"未声明错误原因。",
		[]string{"错误码", "HTTP", "可重试", "默认消息", "i18n Key"},
		rows,
	)
}

func (d *richDocs) eventMarkdown() string {
	rows := make([][]string, 0, len(d.Events))
	for _, e := range d.Events {
		rows = append(rows, []string{"`" + e.Name + "`", codeList(e.Producers), codeList(e.Consumers)})
	}
	return catalogMarkdown(
		"领域事件目录",
		"自动提取自 `(sf.arch.v2.port).emits_events` 与 `(sf.arch.v2.cell).consumes_events`。",
		"未声明领域事件。",
		[]string{"事件", "生产者", "消费者"},
		rows,
	)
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
	rows := make([][]string, 0, len(d.Config))
	for _, c := range d.Config {
		rows = append(rows, []string{"`" + c.Key + "`", "`" + c.Type + "`", c.Comment})
	}
	return catalogMarkdown(
		"配置参考",
		"自动提取自 `conf/conf.proto` 的字段。",
		"未定义配置项。",
		[]string{"配置键", "类型", "说明"},
		rows,
	)
}

func (d *richDocs) piiMarkdown() string {
	rows := make([][]string, 0, len(d.PII))
	for _, p := range d.PII {
		rows = append(rows, []string{"`" + p.Field + "`", "`" + p.Type + "`", p.Protection})
	}
	return catalogMarkdown(
		"PII 数据治理清单",
		"标记 `(sf.arch.v2.field_contract).pii = true` 的字段会在生成的策略层自动脱敏。",
		"未声明 PII 字段。",
		[]string{"Proto 字段", "类型", "保护方式"},
		rows,
	)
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
	rows := make([][]string, 0, len(t.Columns))
	for _, c := range t.Columns {
		def := "—"
		if c.Default != nil {
			def = "`" + *c.Default + "`"
		}
		rows = append(rows, []string{"`" + c.Name + "`", "`" + c.Type + "`", yesNo(c.Nullable), def})
	}
	return renderDocTemplate("table.md.tmpl", struct {
		Table      dbsnapshot.Table
		ColHeaders []string
		ColRows    [][]string
		Relations  []dbsnapshot.Relation
	}{
		Table:      t,
		ColHeaders: []string{"列名", "类型", "可空", "默认值"},
		ColRows:    rows,
		Relations:  relations,
	})
}

func (d *richDocs) aiIndexMarkdown() string {
	rows := make([][]string, 0, len(d.Services))
	for _, s := range d.Services {
		rows = append(rows, []string{"`" + s.FullName + "`", s.Domain, s.DeploymentUnit, s.Summary})
	}
	return catalogMarkdown(
		"AI 上下文索引",
		"将对应服务的上下文包交给编码助手，再开始修改业务实现。",
		"未定义服务。",
		[]string{"服务", "域", "部署单元", "说明"},
		rows,
	)
}
