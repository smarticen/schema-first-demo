package cli

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
)

// Keep explicit routes separate from edges inferred from dependencies and events.
func (ref *reference) channelMarkdown() string {
	endpoint := func(service, port string) string {
		if port != "" {
			service += "." + port
		}
		return contractLabel(service)
	}
	labels := func(values ...string) string {
		var parts []string
		for _, value := range values {
			if value != "" {
				parts = append(parts, contractLabel(value))
			}
		}
		if len(parts) == 0 {
			return "—"
		}
		return strings.Join(parts, " / ")
	}
	var rows [][]string
	for _, e := range ref.Graph.Edges {
		if e.Kind != "channel" {
			continue
		}
		rows = append(rows, []string{
			labels(e.ChannelID), endpoint(e.From, e.SourcePort) + " → " + endpoint(e.To, e.TargetPort),
			labels(e.MessageType),
			labels(strings.TrimPrefix(e.Interaction, "INTERACTION_KIND_"), strings.TrimPrefix(e.Transport, "WIRE_TRANSPORT_"), strings.TrimPrefix(e.Combinator, "COMPOSITION_COMBINATOR_")),
			labels(strings.TrimPrefix(e.Delivery, "DELIVERY_GUARANTEE_")),
		})
	}
	if len(rows) == 0 {
		return ""
	}
	return "\n## 显式服务通道\n\n投递要求来自契约声明。需要跨进程恢复或重放时，应核对实际传输、持久化和消费端幂等措施。\n\n" +
		mdTable([]string{"通道", "发送端 → 接收端", "消息", "交互 / 传输 / 组合", "投递要求"}, rows)
}

// Only an application binding selects a whole-RPC transaction.
func (ref *reference) policyMarkdown() string {
	if ref.Public || ref.Docs == nil {
		return ""
	}
	md := ref.Docs.rbacMarkdown()
	var rows [][]string
	bound := false
	for _, svc := range ref.Docs.Services {
		if svc.Internal {
			continue
		}
		for _, m := range svc.Methods {
			if m.Transaction == "" {
				continue
			}
			match := ref.GoHTTP && ref.TransactionRPCs[svc.FullName+"."+m.Name] && svc.Cell != nil &&
				svc.Cell.Deployment.Language == v2.TargetLanguage_TARGET_LANGUAGE_GO
			bound = bound || match
			rows = append(rows, []string{contractLabel(svc.FullName + "." + m.Name), contractLabel(m.Transaction), yesNo(match)})
		}
	}
	if len(rows) == 0 {
		return md
	}
	md += "\n\n## RPC 事务\n\n"
	if bound {
		md += "匹配 `transaction_effect` 的方法由 `TransactionEffects` 包装。应用在事务内执行处理函数，提交成功后才返回响应。\n\n"
	}
	return md + mdTable([]string{"RPC", "事务标签", "匹配整段事务模板"}, rows)
}

// Private service pages and the offline export share the same projection.
// Port declarations describe the contract, not proof of a live route.
func executionMarkdown(s *richService) string {
	c := s.Cell
	if c == nil || !c.HasArchV2 {
		return ""
	}
	var b strings.Builder
	if needs := c.Needs; needs != nil {
		b.WriteString("**所需能力（Effect）**\n\n")
		for _, rpc := range needs.Rpc {
			binding := c.Effects[rpc]
			fmt.Fprintf(&b, "- %s ", contractLabel(rpc))
			switch {
			case binding.GRPCChannel != "":
				fmt.Fprintf(&b, "通过通道 %s 绑定已有 gRPC 客户端，连接与凭证由应用管理。", contractLabel(binding.GRPCChannel))
			case binding.Writer:
				b.WriteString("通过本地 Proto.Actor 单写者执行并等待处理回执。")
			default:
				b.WriteString("由应用注入强类型处理器，调用返回消息。")
			}
			if binding.TimeoutMS > 0 {
				fmt.Fprintf(&b, " 超时 %d 毫秒。", binding.TimeoutMS)
			}
			b.WriteByte('\n')
		}
		if needs.Embeddings {
			b.WriteString("- 图文向量支持文档、检索查询和相似度任务。部署时可绑定 LiteRT-LM 或已有编码器，业务决定超时与降级。\n")
		}
		b.WriteString("\n")
	}
	if len(c.Ports) > 0 {
		rows := make([][]string, 0, len(c.Ports))
		var implicit bool
		for _, p := range c.Ports {
			name := contractLabel(p.Name)
			policy := strings.TrimPrefix(p.Backpressure.Kind.String(), "BACKPRESSURE_KIND_")
			if p.Backpressure.Implicit() {
				implicit = true
				policy = "未指定"
			}
			if p.RPC != "" && p.RPC != p.Name {
				name += " (" + contractLabel(p.RPC) + ")"
			}
			rows = append(rows, []string{name,
				strings.TrimPrefix(p.Direction.String(), "PORT_DIRECTION_"),
				contractLabel(p.MessageType),
				strings.TrimPrefix(p.Interaction.String(), "INTERACTION_KIND_"),
				policy,
				declaredNumber(p.Backpressure.Capacity), declaredNumber(p.TimerIntervalMS)})
		}
		b.WriteString(mdTable([]string{"端口（RPC）", "方向", "消息", "交互", "背压", "声明容量", "定时间隔（`timer_interval_ms`）"}, rows))
		b.WriteString("\n表中 — 表示未声明数值。")
		if implicit {
			b.WriteString("省略背压策略时可继承通道设置，本地邮箱可使用有界默认值。")
		}
		b.WriteString("\n\n")
	}

	co, sup := c.Concurrency, c.Supervision
	goCell := c.Deployment.Language == v2.TargetLanguage_TARGET_LANGUAGE_GO && c.IsInput()
	custom := c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM
	actorCell := goCell && !custom && (co.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER ||
		co.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED)
	goPipeline := goCell && !custom && co.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE
	model := codegen.ServiceModel{Cell: c}
	if goCell && c.HasGoBehavior() {
		b.WriteString("- 生成的 Go `Step` 函数使用 stateless 校验状态转移。同一状态和事件有多个目标时，由应用指定目标。应用负责副作用与状态持久化。\n")
	}
	switch {
	case custom:
		b.WriteString("- `FULL_CUSTOM` 由应用实现执行逻辑和路由。\n")
	case actorCell:
		fmt.Fprintf(&b, "- Proto.Actor Go 在进程内串行处理每个邮箱的消息。单个 Actor 在 %d 秒内最多重启 %d 次，失败消息不会自动重放。\n", model.WindowSeconds(), model.MaxRestarts())
		if s.SubscribedEvent != "" {
			fmt.Fprintf(&b, "- 本地订阅校验并复制 %s，发送成功表示已进入邮箱。发布方决定何时投递及如何处理入队失败。\n", contractLabel(s.SubscribedEvent))
		}
		if co.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED {
			fmt.Fprintf(&b, "- 分片数为 %d，每个分片独立写入。\n", model.ShardCount())
		}
		if !sup.OneForOne() {
			b.WriteString("- 组监督、父级监督和熔断策略需要应用接线。\n")
		}
	case goPipeline:
		fmt.Fprintf(&b, "- go-streams 阶段并行度为 %d。并行执行时结果可能乱序。\n", model.CellParallelism())
	}
	if !actorCell {
		if co.ShardCount != 0 {
			fmt.Fprintf(&b, "- 声明分片数为 %d。\n", co.ShardCount)
		}
		if sup.MaxRestarts != 0 || sup.WindowSeconds != 0 {
			fmt.Fprintf(&b, "- 声明重启上限 %s 次，窗口 %s 秒，需应用落实。\n", declaredNumber(sup.MaxRestarts), declaredNumber(sup.WindowSeconds))
		}
	}
	if co.Parallelism != 0 && (!goPipeline || co.PinCPUCore) {
		fmt.Fprintf(&b, "- 声明并行度为 %d。\n", co.Parallelism)
	}
	if co.PartitionKeyExpr != "" {
		fmt.Fprintf(&b, "- 分区键为 %s。\n", contractLabel(co.PartitionKeyExpr))
	}
	if c.Concurrency.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_DURABLE_WORKFLOW || c.State.WALEnabled || c.State.SnapshotEveryNEvents != 0 {
		b.WriteString("- 应用负责持久化检查点和故障恢复。\n")
	}
	if len(c.Ports) > 0 && !custom {
		b.WriteString("- 应用负责接入业务处理函数和未自动绑定的消息路由。\n")
	}
	if d := c.PipelineDispatch; d != nil {
		b.WriteString("\n### Actor 调用流水线\n\n")
		b.WriteString(mdTable([]string{"流水线入口", "触发事件", "成功事件", "失败事件", "超时（ms）"}, [][]string{{
			contractLabel(d.Pipeline), contractLabel(d.Event), contractLabel(d.OnSuccess), contractLabel(d.OnFailure), declaredNumber(d.TimeoutMs),
		}}))
		b.WriteString(renderDocTemplate("dispatch.md.tmpl", struct{ Actor, Pipeline, Trigger, Success, Failure string }{
			sequenceLabel(s.FullName, "Actor"), sequenceLabel(d.Pipeline, "Pipeline"),
			sequenceLabel(d.Event, "触发事件"), sequenceLabel(d.OnSuccess, "成功事件"), sequenceLabel(d.OnFailure, "失败事件"),
		}))
	}
	return strings.TrimSpace(b.String())
}

func declaredNumber(n uint32) string {
	if n == 0 {
		return "—"
	}
	return fmt.Sprint(n)
}

// Keep Mermaid syntax fixed. The table retains the original contract labels.
func sequenceLabel(s, fallback string) string {
	if len(s) > 120 || !diagramLabel.MatchString(s) || strings.Contains(" "+s+" ", " end ") {
		return fallback
	}
	return s
}
