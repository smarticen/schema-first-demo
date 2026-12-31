package cli

import (
	"encoding/json"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/plugin/sftopology"
)

func TestRoutingDocs(t *testing.T) {
	ref := &reference{C4: "model", Graph: &sftopology.Graph{
		Edges: []sftopology.Edge{
			{Kind: "depends_on", From: "store.v1.Orders", To: "store.v1.Rates"},
			{Kind: "channel", ChannelID: "billing|archive", From: "store.v1.Orders", SourcePort: "Submit", To: "ledger.v1.Records",
				MessageType: "orders.v1.Entry", Interaction: "INTERACTION_KIND_STREAM", Transport: "WIRE_TRANSPORT_GRPC",
				Combinator: "COMPOSITION_COMBINATOR_PIPELINE", Delivery: "DELIVERY_GUARANTEE_AT_LEAST_ONCE"},
		},
		Pipelines:        []sftopology.Pipeline{{Entry: "catalog.v1.Sanitize"}},
		PipelineWarnings: []string{"[WARN] pipeline orders.v1.Compute needs application routing: a fork"},
	}}
	for _, md := range []string{ref.topologyMarkdown(), ref.architectureMarkdown()} {
		for _, want := range []string{"显式服务通道", "billing\\|archive", "Orders.Submit` → `ledger.v1.Records`", "orders.v1.Entry", "`STREAM` / `GRPC` / `PIPELINE`", "`AT_LEAST_ONCE`", "需要应用接线", "orders.v1.Compute needs application routing", "本地流水线 `catalog.v1.Sanitize`"} {
			if strings.Count(md, want) != 1 {
				t.Errorf("missing or repeated route detail %q in %s", want, md)
			}
		}
	}
	if strings.Contains(ref.channelMarkdown(), "Rates") {
		t.Fatal("a dependency was documented as an explicit channel")
	}
	if ref.publicView().routingMarkdown() != "" {
		t.Fatal("internal routing leaked into public documentation")
	}
}

func TestExecutionDocsVisibility(t *testing.T) {
	worker := &richService{Name: "Ledger", FullName: "store.v1.Ledger", Slug: "ledger", Cell: &archir.Cell{
		HasArchV2: true, Internal: true, Deployment: archir.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_GO},
		Concurrency: archir.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, ShardCount: 7, PartitionKeyExpr: "msg.tenant"},
		Supervision: archir.SupervisionSpec{MaxRestarts: 3, WindowSeconds: 45},
		Ports:       []archir.PortDecl{{Name: "append", RPC: "Commit", MessageType: "store.v1.Entry", Direction: v2.PortDirection_PORT_DIRECTION_IN, Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE, Backpressure: archir.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, Capacity: 11}}},
		Behavior:    &v2.BehaviorSpec{States: []string{"open"}, Initial: "open", Transitions: []*v2.TransitionSpec{{Source: "open", Event: "append", Target: "open"}}},
	}}
	stage := &richService{Name: "Scan", FullName: "store.v1.Scan", Slug: "scan", Cell: &archir.Cell{
		Needs: &v2.EffectRequirements{Embeddings: true, Rpc: []string{"store.v1.Ledger.Commit", "archive.v1.Pricing.Quote"}},
		Effects: map[string]archir.RPCBinding{
			"store.v1.Ledger.Commit":   {Writer: true, TimeoutMS: 2200},
			"archive.v1.Pricing.Quote": {GRPCChannel: "pricing-client"},
		},
		HasArchV2: true, Internal: true, Deployment: worker.Cell.Deployment,
		Concurrency: archir.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE, Parallelism: 6},
		Ports:       []archir.PortDecl{{Name: "tick", MessageType: "store.v1.Tick", Direction: v2.PortDirection_PORT_DIRECTION_IN, Interaction: v2.InteractionKind_INTERACTION_KIND_TIMER_TICK, TimerIntervalMS: 1234, Backpressure: archir.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED, Defaulted: true}}},
	}}
	site := docSite{Name: "store", Reference: &reference{Docs: &richDocs{Services: []*richService{worker, stage}}}}
	check := func(site docSite, public bool) {
		t.Helper()
		var pages strings.Builder
		for _, p := range site.Reference.pagesForSite(site) {
			pages.WriteString(p.Markdown)
		}
		exported := renderExportMarkdown(site, public)
		if strings.Contains(exported, "#sf-execution") == public {
			t.Errorf("wrong execution link visibility, public=%t", public)
		}
		for name, md := range map[string]string{"site": pages.String(), "export": exported} {
			for _, want := range []string{"所需能力（Effect）", "LiteRT-LM", "store.v1.Ledger.Commit", "端口与执行机制", "Proto.Actor Go", "stateless", "Step", "45 秒内最多重启 3 次", "分片数为 7", "msg.tenant", "Commit", "store.v1.Entry", "ASYNC_MESSAGE | DROP_NEWEST | 11", "go-streams 阶段并行度为 6", "TIMER_TICK | 未指定", "store.v1.Tick", "1234", "timer_interval_ms", "省略背压策略", "2200 毫秒", "pricing-client", "gRPC 客户端"} {
				if strings.Contains(md, want) == public {
					t.Errorf("%s public=%t: wrong visibility for %q", name, public, want)
				}
			}
		}
	}
	check(site, false)
	check(site.publicCopyForTest(), true)
}

func TestExecutionDocsBoundaries(t *testing.T) {
	cell := &archir.Cell{HasArchV2: true, Behavior: &v2.BehaviorSpec{}, Concurrency: archir.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER}, Deployment: archir.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_GO}}
	svc := &richService{Cell: cell}
	if md := executionMarkdown(svc); !strings.Contains(md, "60 秒内最多重启 5 次") {
		t.Error(md)
	}
	cell.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM
	if md := executionMarkdown(svc); !strings.Contains(md, "FULL_CUSTOM") || strings.Contains(md, "Proto.Actor") || strings.Contains(md, "stateless") {
		t.Error(md)
	}
	cell.CodegenBoundary = 0
	cell.Deployment.Language = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	if md := executionMarkdown(svc); strings.Contains(md, "Proto.Actor") || strings.Contains(md, "stateless") {
		t.Error(md)
	}
	cell.Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE
	if md := executionMarkdown(svc); strings.Contains(md, "go-streams") {
		t.Error(md)
	}
}

func TestPipelineDispatchDocs(t *testing.T) {
	binding := &v2.PipelineDispatchSpec{
		Pipeline: "check.v1.Classify", Event: "start.scan", OnSuccess: "scan.finished", OnFailure: "scan.failed", TimeoutMs: 7500,
	}
	svc := &richService{Name: "Gate", FullName: "check.v1.Gate", Slug: "gate", Internal: true, Cell: &archir.Cell{
		HasArchV2: true, Internal: true, Deployment: archir.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_GO},
		Concurrency:      archir.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER},
		PipelineDispatch: binding,
	}}
	site := docSite{Name: "check", Reference: &reference{Docs: &richDocs{Services: []*richService{svc}}}}
	render := func(site docSite) map[string]string {
		var pages strings.Builder
		for _, p := range site.Reference.pagesForSite(site) {
			pages.WriteString(p.Markdown)
		}
		return map[string]string{"site": pages.String(), "export": renderExportMarkdown(site, site.Reference.Public)}
	}
	for name, md := range render(site) {
		for _, part := range []string{"check.v1.Classify", "start.scan", "scan.finished", "scan.failed", "7500", "participant A as check.v1.Gate", "ReenterAfter", "忽略过期结果", "当前任务成功", "当前任务失败"} {
			if !strings.Contains(md, part) {
				t.Errorf("%s missing %q", name, part)
			}
		}
		if strings.Count(md, "sequenceDiagram") != 1 {
			t.Errorf("%s should have one sequence", name)
		}
	}
	for name, md := range render(site.publicCopyForTest()) {
		for _, term := range []string{"check.v1.Classify", "scan.failed", "7500", "ReenterAfter", "sequenceDiagram"} {
			if strings.Contains(md, term) {
				t.Errorf("public %s leaks %q", name, term)
			}
		}
	}
	binding.Event = "go|unsafe\x60\nend\nA->>P: injected"
	md := executionMarkdown(svc)
	table, diagram, ok := strings.Cut(md, "sequenceDiagram")
	if !ok || !strings.Contains(table, "go\\|unsafe\x60\\nend") || strings.Contains(diagram, "injected") || !strings.Contains(diagram, "触发事件") {
		t.Errorf("unsafe dispatch label: %s", md)
	}
	svc.Cell.PipelineDispatch = nil
	if md := executionMarkdown(svc); strings.Contains(md, "ReenterAfter") || strings.Contains(md, "sequenceDiagram") {
		t.Error(md)
	}
}

func TestPipelineDispatchNodeJSON(t *testing.T) {
	node := sftopology.Node{ID: "check.v1.Gate"}
	raw, err := json.Marshal(node)
	if err != nil || strings.Contains(string(raw), "pipeline_dispatch") {
		t.Fatalf("node without dispatch %s: %v", raw, err)
	}
	node.PipelineDispatch = &v2.PipelineDispatchSpec{Pipeline: "check.v1.Classify", Event: "start", OnSuccess: "ok", OnFailure: "fail", TimeoutMs: 200}
	raw, err = json.Marshal(node)
	if err != nil || !strings.Contains(string(raw), `"pipeline_dispatch":{"pipeline":"check.v1.Classify","event":"start","on_success":"ok","on_failure":"fail","timeout_ms":200}`) {
		t.Fatalf("node %s: %v", raw, err)
	}
}

func TestTransactionDocsRespectApplicationBindings(t *testing.T) {
	s := &richService{Name: "Library", FullName: "library.v1.Library", Slug: "library",
		Cell: &archir.Cell{Deployment: archir.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_GO}},
		Methods: []richMethod{
			{Name: "Reserve", Transaction: "atomic"},
			{Name: "Lookup", Transaction: "read|index"},
			{Name: "Unselected", Transaction: "atomic"},
		},
	}
	ref := &reference{GoHTTP: true, TransactionRPCs: map[string]bool{"library.v1.Library.Reserve": true}, Docs: &richDocs{Services: []*richService{s}}}
	site := docSite{Name: "library", Reference: ref}
	check := func(site docSite, public bool) {
		t.Helper()
		var pages strings.Builder
		for _, page := range site.Reference.pagesForSite(site) {
			pages.WriteString(page.Markdown)
		}
		for _, md := range []string{pages.String(), renderExportMarkdown(site, public)} {
			for _, want := range []string{
				"TransactionEffects", "library.v1.Library.Reserve` | `atomic` | 是",
				"library.v1.Library.Lookup` | `read\\|index` | 否", "library.v1.Library.Unselected` | `atomic` | 否",
			} {
				if strings.Contains(md, want) == public {
					t.Errorf("public=%v, incorrect visibility for %q", public, want)
				}
			}
		}
	}
	check(site, false)
	check(site.publicCopyForTest(), true)
	ref.TransactionRPCs = nil
	if md := ref.policyMarkdown(); strings.Contains(md, "TransactionEffects") || !strings.Contains(md, "`atomic` | 否") {
		t.Fatal("declaration without binding enabled a transaction")
	}
	ref.TransactionRPCs = map[string]bool{"library.v1.Library.Reserve": true}
	s.Cell.Deployment.Language = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	if strings.Contains(ref.policyMarkdown(), "TransactionEffects") {
		t.Fatal("a different target inherited a Go binding")
	}
}
