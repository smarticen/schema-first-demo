# 用 Effect 连接应用与已有组件

一个组件可以声明“我需要写一条审计记录”，由宿主选择实现。已有库、Proto.Actor 单写者和测试替身都可以接在这个位置。[固定的只读调用链与汇合](architecture-composition.md#运行履约样例)可以从声明生成。动态分支、写入顺序和补偿由普通 Go 函数处理。

[Blood 的 Effects 指南](https://github.com/anomalyco/blood/blob/dev/docs/guide/effects.md)用 `needs`、`fails` 和可替换的服务层表达依赖和失败。这里借鉴前一项和服务装配。另一个 [Blood 的代数效应规范](https://github.com/jkindrix/blood/blob/main/docs/spec/SPECIFICATION.md)还包含捕获与恢复后续计算的机制。Go 生成物沿用 `context.Context`、接口、函数值和 `error`。它能检查声明与处理器的类型，不能证明任意 Go 函数没有访问文件或网络，也不提供恢复任意调用栈的能力。已有错误仍按 [Protobuf 错误契约](architecture-v2-design.md)处理。

## 选择一个已有方法

在消费方的 [CellOptions](../proto/sf/arch/v2/arch.proto) 中使用完整方法名。下面两处分别取自 [Wiki 编译](../examples/wiki/proto/api/compiler/v1/compiler.proto)和[审计](../examples/wiki/proto/api/audit/v1/audit.proto)。

```proto
// CompilerService 的 (sf.arch.v2.cell)
needs: { rpc: "audit.v1.AuditService.RecordAudit" }

// RecordAudit 的 (sf.arch.v2.port)
interaction: INTERACTION_KIND_ASYNC_MESSAGE
backpressure: { kind: BACKPRESSURE_KIND_BOUNDED_BLOCK capacity: 64 }
policy: { timeout_ms: 5000 }
```

生成器把提供方纳入拓扑，供循环依赖和部署检查使用。只写 `needs.rpc` 时，构造函数不会另外接收提供方的整个 Usecase。生成器检查方法、部署单元、交互方式和 Go 名称冲突，只把选中的方法放进 `CompilerEffects`。重复声明、把本应用的公开入口直接当作内部处理器、流式方法、缺少显式绑定的远端调用以及缺少确定回执的异步端口会报错。其余纯查询或 CRUD 仍可以原样运行。

本地调用不经过 RPC 中间件，只直接执行 `timeout_ms`。对声明了鉴权、限速、缓存、幂等、审计、事件或工作流策略的方法，生成器会拒绝直接绑定。需要这些策略时应保留原入口，或给受信任的组件提供职责更窄的内部方法。同步直调只能承诺至多调用一次。声明背压队列、共享内存或更强投递保证时，生成会失败。需要排队和回执的写入可使用下面的单写者。

| 形态 | 框架和生成物做什么 | 应用做什么 |
| --- | --- | --- |
| 内部同步一元 RPC | 从真实消息类型生成 `XHandler` 和 `X(ctx, input)`，检查上下文、输入、输出和声明的超时 | 注入已有库的函数，或包装已有客户端。特定权限与业务约束仍需处理器落实 |
| 已导入的 gRPC 方法 | 解析既有描述符和显式通道，生成只调用所选方法的适配器 | 提供官方客户端、已认证的连接与超时。远端服务保留原有策略 |
| 本地追加写入 | [Proto.Actor Go](https://github.com/asynkron/protoactor-go) 串行运行写入，由 `RequestFuture` 确认写入函数完成 | 传入借用的事务上下文，决定失败是否回滚。成功回执不代表事务已提交 |
| 图文向量 | 按 `needs.embeddings` 生成任务类型、批量处理器、HTTP 适配、输入边界及响应校验 | 选可信端点、模型版本、调用时限与降级方式 |
| 完整 RPC 的事务 | 基于已有数据库 `InTx` 和显式匹配的 `policy.transaction` 生成适配器 | 在一次事务处理函数里完成检查、写入和审计 |

未绑定的 Effect 返回 `ErrEffectUnavailable`。未给事务适配器绑定数据库或应用时也会返回这个错误。单写者会校验命令，并在处理器返回成功时核对截止时间。框架不会因为出现 `needs` 就开启重试、对外注册服务或自动执行一次写入。超时依赖被调函数遵守上下文。绑定处理器时应确认取消、幂等和借用内存的语义。

### 把一个处理器换成测试替身

```go
calls := 0
effects := gen.CompilerEffects{
    RecordAuditHandler: func(_ context.Context, event *gen.AuditCommand) error {
        calls++
        return errAuditUnavailable
    },
}
err := effects.RecordAudit(ctx, command)
```

生产装配用 [RegisterAuditWriter](../examples/wiki/src/internal/biz/architecture.go) 替换该函数。每个 Kratos 应用生命周期按需创建一个 Proto.Actor 系统，分组保留各自的监督策略。若应用已有自己的 ActorSystem，可使用生成的原生 Props。未经授权的公开调用仍应通过原 API 入口进行。

## 跨语言 gRPC 调用

以 [gRPC 标准健康检查](https://github.com/grpc/grpc-proto/blob/master/grpc/health/v1/health.proto) 为例。服务端可继续用 Python 的 `grpcio-health-checking`，客户端复用 `google.golang.org/grpc/health/grpc_health_v1`。服务端的 Proto 和代码都无需引用脚手架。

把既有服务的 Proto 放在应用的导入路径中，保留它的 `go_package`，使用与服务契约匹配的官方 Go 客户端。应用只生成消费方代码。下面是消费方和通道所需的两个注解。

```proto
// monitor.v1.MonitorService 的 (sf.arch.v2.cell)
needs: { rpc: "grpc.health.v1.Health.Check" }

// (sf.arch.v2.file_arch).manifest.topology
channels: {
  id: "catalog-health"
  src: { cell: "monitor.v1.MonitorService" port: "probe" }
  dst: { cell: "grpc.health.v1.Health" port: "Check" }
  interaction: INTERACTION_KIND_SYNC_RPC
  transport: WIRE_TRANSPORT_GRPC
}
```

在应用启动时接线。这里的 `pb` 是健康检查客户端的包名，`conn` 是宿主提供的连接。

```go
var monitor gen.MonitorEffects
monitor.BindCheckGRPC(pb.NewHealthClient(conn))
status, err := monitor.Check(ctx, &pb.HealthCheckRequest{Service: "catalog"})
```

只接受导入的公开一元 RPC，消费方须允许依赖公开服务。方法需要唯一、显式、同名目标端口的同步 gRPC 通道，指定了请求消息时类型也要一致。连接发现、认证、超时和重试由调用双方约定。模板不自动连接网络，不把导入的服务生成为本地业务模块。上例只依赖 `Check(context.Context, *pb.HealthCheckRequest, ...grpc.CallOption)` 这一项方法及其响应类型，客户端无需实现 `List` 和 `Watch`。只导入消息绑定的项目也能生成和编译。要发起真实调用，宿主需提供符合该签名的客户端，例如用 `protoc-gen-go-grpc` 从相同的消息包生成。编译通过只保证所选方法的签名一致，部署前仍要验证实际服务版本。

[独立测试](../internal/codegen/effects_test.go)默认使用 gRPC 官方的内存传输。若本机有测试服务，将 `catalog` 设为 `SERVING`，让不存在的服务返回 `NOT_FOUND`，再运行下列命令。这个测试仅允许本机回环上的明文连接，生产连接由宿主按项目要求配置。

```sh
SF_TEST_GRPC_HEALTH_ADDR=127.0.0.1:19427 \
  go test -count=1 -run '^TestImportedEffectBindsExistingGRPCClient$' ./internal/codegen
```

## Kratos 自动注册公开服务

默认情况下，[生成的服务](../templates/codegen/go/service_noncrud.go.tmpl)已嵌入官方生成的 `Unimplemented…Server`，由 [Wire](../templates/codegen/go/app_wire.go.tmpl) 装配。Kratos 的 [`NewGRPCServer`](../templates/codegen/go/app_grpc.go.tmpl) 调用 [`Registrar.RegisterGRPC`](../templates/codegen/go/server_register.go.tmpl)，通过生成的 `Register…Server` 函数注册公开服务。应用无需手写嵌入和注册代码，非 CRUD 方法的业务逻辑通常仍由应用实现。

## 在数据库中完成一次操作

在 [app.yaml](../examples/wiki/schema/bindings/app.yaml) 中选择一个事务标签。

```yaml
transaction_effect: atomic
```

在需要整段事务的 RPC 的 `(sf.arch.v2.port).policy` 内写 `transaction: "atomic"`。该标签只是显式绑定键。未绑定时不生成事务适配器。选中的方法必须是公开的、非标准 CRUD 的一元 RPC。未匹配、无数据库或名称冲突在生成时报错。

在应用结构体中嵌入 `gen.TransactionEffects`，再用 `gen.BindTransactionEffects(store, app)` 绑定。生成的同名 RPC 分配响应，调用 `Apply方法名(ctx, req, reply) error` 并等待提交。启动事务、处理或提交失败均不返回草稿。例子见 [ShareMedia](../examples/wiki/src/internal/biz/grants.go) 和 [ClassifyDocument](../examples/wiki/src/internal/biz/classification.go)。绑定只负责包装调用，应用仍须在同一个事务上下文中访问存储和核对权限。

内部站点和离线文档中的“RBAC 与策略矩阵”按 RPC 列出事务标签及其与 `transaction_effect` 的匹配情况。未匹配的标签不会生成 RPC 事务包装。非 CRUD 服务通过构造器获取所需的 `Transaction`，CRUD 服务通过仓储访问事务。

涉及外部模型推理、长时间网络请求或提交后再发布事件的操作需要显式分段。Wiki 在事务里读取索引版本，离开事务后编码，再开事务核对版本并写入。这里不能把整个检索过程包成一次长事务。

## 在应用外运行模型

在消费组件里声明 `needs: { embeddings: true }`，即可注入 `EmbeddingHandler`。同一份输入可选择查询、文档或语义相似度任务。可选预设为部署者生成独立的 Taskfile。

```yaml
codegen:
  custom:
    - name: local-encoder
      preset: embeddinggemma2
      out: gen/encoder
```

[部署模板](../templates/codegen/models/embeddinggemma2.yml.tmpl)固定 Google 发布的图文模型版本与摘要。[处理器模板](../templates/codegen/go/embedding_effect.go.tmpl)默认通过 LiteRT-LM 的多模态接口调用 EmbeddingGemma2。启动、复测与数据边界见 [Wiki 图文向量](../examples/wiki/docs/retrieval.md)。模型服务本身不依赖本仓库。

记录已带本地键时，可以将 `gen.BatchEmbeddings` 与现有处理器组合。调用方只传入提取输入、调用编码器和接收结果三个函数。生成代码通过 Go 标准库 `slices.Chunk` 按顺序分批，处理完一批再读取下一批图片。每批都检查结果数和向量维度，在收集前拒绝零向量、非有限值和超出范围的坐标。HTTP 处理器会归一化向量，自定义处理器应在返回前调用 `NormalizeEmbedding` 或提供已归一化的结果。LiteRT-LM 的结果还会按返回索引还原顺序。已接收的批次不会自动回滚。[Wiki 附件](../examples/wiki/src/internal/biz/embedding_window.go)在内存中合并结果后统一写入，模型只收到资料和帧。[语义归类](../examples/wiki/src/internal/biz/semantic_routing.go)复用同一套批处理，向量调用前后各核对一次授权和快照。

## 组合与验证

[状态机](architecture-v2-design.md)决定一次转移能否发生，[流水线](pipeline.md)组织并行计算，Effect 限定要交给外部组件的工作。只需要其一时可以单独启用。对过期任务仅丢弃结果无法撤销已经发送的邮件或已经提交的事务，故异步协调器只适合可安全丢弃的计算。

在[异步预览](pipeline.md#用-protoactor-协调异步计算)里，假设第一步要借助已有的只读档案库检查一批数据，第二步仍是普通计算函数。在同一个 `frames.proto` 补充档案库的内部契约。

```proto
service ArchiveService {
  option (sf.arch.v2.cell) = { internal: true };
  rpc Inspect (FramesBatchRef) returns (FramesBatchRef) {
    option (sf.arch.v2.port) = { policy: { timeout_ms: 5000 } };
  }
}
```

在实际调用档案库的 `FramesInspectService` 的 `cell` 中加入 `needs: { rpc: "frames.v1.ArchiveService.Inspect" }`。这项调用发生在阶段内部，不会增加流水线的输出分支。重新生成后，已有函数与阶段的入参和返回类型相同时，装配只用两行。

```go
effects := biz.FramesInspectEffects{InspectHandler: archive.Inspect}
props, pipe := biz.NewFramesCoordinatorDispatch(effects.Inspect, compute)
```

显式传入的方法值确定运行顺序。同一段业务函数仍可独立测试。脚手架生成五秒的调用时限、输入输出校验、阶段之间的队列和结果回传。由 Proto.Actor 管理的协调器可以在失败后按状态图重新接收提交。[端到端用例](../internal/cli/testdata/dispatch_effects_test.go)先触发档案库错误，再提交有效请求，核对原始错误、返回结果和输入隔离。

`sf docs export` 的内部版列出所需能力与端口，公开版省略内部接线。生成的 Go 测试覆盖缺失处理器。脚手架另有[方法绑定](../internal/codegen/effects_test.go)、[事务](../internal/codegen/bindings_transaction_test.go)和[向量协议](../internal/codegen/embedding_effect_test.go)的独立回归。应用仍应对提交、授权、取消和真实模型质量设置自己的验收样例。
