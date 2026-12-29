package cli

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/dbsnapshot"
	"schema-first-demo/internal/plugin/sftopology"
)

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

// Keep the text export usable without JavaScript. State and event names
// are arbitrary labels, not identifiers or Markdown fragments.
func behaviorMarkdown(model *v2.BehaviorSpec) string {
	label := func(s string) string {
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
	b.WriteString(mdTable([]string{"属性", "值"}, rows))
	if s.Cell != nil && s.Cell.Behavior != nil {
		b.WriteString("\n## 行为模型\n\n" + behaviorMarkdown(s.Cell.Behavior))
	}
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

func aiContextMarkdown(s *richService) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# AI Context Pack: %s\n\n", s.FullName)
	b.WriteString("> 由 `sf docs` 根据 Protobuf、服务策略与拓扑自动生成。编辑业务代码前先把本页交给编码助手。\n\n")
	b.WriteString("## 职责\n\n")
	fmt.Fprintf(&b, "- **服务**：`%s`\n- **域**：%s\n- **负责人**：%s\n- **部署单元**：%s\n", s.FullName, s.Domain, s.Owner, s.DeploymentUnit)
	for _, row := range architectureRows(s) {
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
	for _, n := range g.Nodes {
		if n.Behavior != nil {
			fmt.Fprintf(&b, "\n### `%s` 行为模型\n\n%s", n.ID, behaviorMarkdown(n.Behavior))
		}
	}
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
		"[在新窗口打开 LikeC4 架构图](/likec4/index.html#/view/index)\n" + ref.behaviorIndex()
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
