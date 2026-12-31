# 用 Protobuf 建模应用架构

`sf.arch.v2` 把服务、状态所有者、通信方式和部署意图放进 [Protobuf 扩展](../proto/sf/arch/v2/arch.proto)。[中间模型](../internal/archir/)供检查器、插件、生成器和文档共用。支持生成和执行的目标为 Go、Go + TypeScript 网页、TypeScript + Node.js。设计时区分三件事。

1. **表达能力**。描述符可以声明多语言部署、持久工作流或共享内存通道。
2. **可执行能力**。每项能力需要对应的后端、注册逻辑和生命周期。仅出现在 `topology.json` 中的声明不会创建消息代理、调度器或远端进程。
3. **验证能力**。应用和框架的正确性、可用性和吞吐依赖协议校验、架构约束、生成代码、手写逻辑、实际依赖与部署环境的测试。

## 1. 生成边界

接口签名、字段校验、RPC 策略、状态转移表、注册、启动和停止适合生成。分支判断、事务范围、跨节点故障恢复和权限判定需要应用提供。避免用固定生成比例衡量覆盖率。验收时看新增一种模型后能否生成、启动、处理请求、在并发下保持不变量并正常退出。

Schema 只补充无法从既有事实推导的静态关系和约束。例如，RPC 描述符已给出请求与响应类型，授权策略已指定作用域字段，`port.operation` 可关联交付守卫、查询视图、固定读依赖或命令影响的视图。项目模板通过 `.Operations` 读取当前输入的操作。业务判断、动态分支和写入顺序留在应用代码中，禁止将它们编码成脚本式注解，或把整段业务实现搬入等量模板。核算维护成本时，额外声明、应用专用模板及脚本都要计入。

### 操作的执行边界

公开一元 RPC 可声明 `KIND_QUERY` 或 `KIND_COMMAND`。查询的 `view` 名必须唯一，`projection` 依赖该视图，只能引用响应的顶层字段。只有命令能用 `invalidates` 引用已声明的视图。两类操作均可声明 `delivery_guard`。[后端计划](../internal/backend/capabilities.go)区分声明、生成的执行点和应用负责的判断。Go 和全栈目标提供交付复核，全栈目标另提供 Web 投影和失效通知。目标不具备所需能力时拒绝生成。详见[库房示例](guide.md#库房查询与视图失效)。

## 2. SF-Core 的六个建模维度

`SF-Core` 用六个维度描述软件架构。[arch.proto](../proto/sf/arch/v2/arch.proto) 在标准 `google.protobuf.*Options` 上定义六个扩展，编号为 `51001` 至 `51006`。并发、组合等维度由扩展内的嵌套消息表达。

`CellOptions.cell_id` 缺省时使用 Protobuf 服务全名（如 `catalog.v1.Reader`）。其他包新增同名服务不会改变已有 ID。同一架构内的所有 Cell ID（含默认值）必须唯一。部署单元成员和通道端点按服务全名引用，`cell_id` 不提供服务别名。

```mermaid
flowchart TB
  T["1. 类型与契约代数 T<br/>(type_contract / field_contract)<br/>Product / Sum(oneof) / Event / Command / CRDT"]
  C["2. 状态迁移单元 Cell C<br/>(sf.arch.v2.cell)<br/>私有状态访问模式 · 监督策略 · 代码生成边界"]
  K["3. 通道与数据流语义 K<br/>(sf.arch.v2.port / ChannelSpec)<br/>交互形态 · 投递语义 · 背压 · 局部性"]
  X["4. 执行与并发纪律 X<br/>(ConcurrencySpec)<br/>无状态并行 / 单写者 / 分片 / 流水线 / 工作流 / CRDT"]
  G["5. 组合代数与部署局部性 G<br/>(file_arch / CompositionCombinator)<br/>parallel · pipe · feedback · shard · 多语言单元"]
  P["6. 横切策略与故障代数 P<br/>(PolicySpec / error_contract)<br/>鉴权 · 限流 · 幂等 · 审计 · 重试 · 补偿 · 重启"]

  T --> C
  T --> K
  X --> C
  P --> K
  C --> G
  K --> G
```

| 原语 | Protobuf 扩展 | 关键枚举 / 字段 | 回答的架构问题 |
| :--- | :--- | :--- | :--- |
| **类型与契约** | `type_contract` (51004)<br/>`field_contract` (51005) | `TypeAlgebraKind`（`PRODUCT` / `SUM_ONEOF` / `EVENT` / `COMMAND` / `STATE_SNAPSHOT` / `CRDT_STATE`）、`CrdtJoinSemantics`、`MemoryLayoutHint`（`PROTO_WIRE` / `PACKED_SOA` / `ARROW_BATCH`）、`partition_key`、`causal_clock` | “数据长什么样？内存怎么排布？如何合并？” |
| **计算单元 Cell** | `cell` (51001) | `StateAccessMode`、`SupervisionStrategy`、`CodegenBoundary`（`GENERATED_ONLY` / `PURE_KERNEL_HOOK` / `FULL_CUSTOM`）、`ports` | “谁拥有状态？失败了怎么恢复？业务代码写在哪里？” |
| **通道与端口** | `port` (51002)<br/>`ChannelSpec` | `InteractionKind`、`DeliveryGuarantee`、`BackpressureKind`（含 `BOUNDED_RING_BUFFER_SPSC/MPSC`）、`LocalityMode`、`WireTransport` | “数据怎么流动？队列满了怎么办？搬数据还是搬计算？” |
| **并发与执行** | `ConcurrencySpec` | `STATELESS_PARALLEL`、`SINGLE_WRITER`、`PARTITIONED_SHARDED`、`DATAFLOW_PIPELINE`、`DURABLE_WORKFLOW`、`CRDT_CONCURRENT`、`pin_cpu_core` | “并发度和状态访问如何约束？” |
| **组合与部署** | `file_arch` (51003) | `COMPOSITION_COMBINATOR_{PARALLEL,PIPELINE,FEEDBACK,SHARDED,SUPERVISED}`、`DeploymentUnitSpec`（语言、区域、运行时画像） | “系统如何从小模块长成大系统？跨语言怎么连？” |
| **策略与故障** | `PolicySpec`<br/>`error_contract` (51006) | Auth / RateLimit / Cache / Idempotent / Audit / Retry / Saga `compensation_method`、`FaultClass` | “哪些非功能性约束由生成外壳统一执行？” |

> `arch.proto` **仅**依赖 `google/protobuf/descriptor.proto`，不绑定任何语言或运行时。生成后的应用只使用目标语言的开源生态库（零自研运行时锁定）。

---

## 3. 架构范式与实际支持

| 模型场景 | 关键声明 | 自动化程度与开发责任 |
| --- | --- | --- |
| 请求与响应 | `SYNC_RPC`、`EXTERNAL_STORE` | Go 生成常规 CRUD 分层、sqlc 查询和 Wire 接线。Node 生成服务表和类型化方法入口。所有本地 CRUD 资源共享 SQLite 工作线程和关联约束，其他服务自行实现存储。 |
| [Effect](effects.md) | `needs.rpc`、`needs.embeddings`、事务绑定 | 依赖从完整 RPC 名推导，绑定已有函数、导入契约的 gRPC 客户端、单写者回执与图文模型 |
| [静态查询组合](architecture-composition.md#运行履约样例) | `operation.compose` | Go 生成类型匹配的串行链或有并发上限的汇合。应用提供只读处理器。 |
| Actor | `OWNED_EXCLUSIVE`、`SINGLE_WRITER` | [Proto.Actor Go](https://github.com/asynkron/protoactor-go) 提供邮箱、PID、单写者调度、Future 与监督。Node 使用本地串行任务队列。应用提供处理函数。 |
| 显式状态机 | `behavior` | Go 用 [stateless](https://github.com/qmuntal/stateless) 生成无副作用的 `Step`。单写者、工作流和普通服务都可使用。Node 和 `FULL_CUSTOM` 仅使用模型。 |
| 分片并发 | `PARTITIONED_SHARDED`、`partition_key_expr` | 按键路由到进程内单写者。重新分片和状态迁移属于应用责任。 |
| 环形缓冲 | `BOUNDED_RING_BUFFER_SPSC/MPSC` | Go 复用 go-disruptor。检查容量是大于等于 2 的二次幂。不能据此推断端到端无锁、CPU 亲和性或持久化。 |
| 流水线 | `DATAFLOW_PIPELINE`、`COMPOSITION_COMBINATOR_PIPELINE` | [本地线性流水线](pipeline.md)按端口类型生成有界调度、背压、错误短路与取消。Go 使用 go-streams，Node 使用 p-queue，CPU 核心计算可交给 Piscina。 |
| 数据局部性 | `MOVE_COMPUTE_TO_DATA`、`deployment.unit`、`locality_zone` | 可与流水线、分片或其他执行模型组合。部署保证实际共置，应用负责分配和租用内存。跨进程 Arrow 或共享内存传输需专门实现。 |
| 事件溯源与 CQRS | `APPEND_ONLY_LOG`、`PUBSUB` | 记录事件关系，验证消息类型。可靠投递、重放和去重需选配存储及消息代理。 |
| 协同编辑与 CRDT | `CRDT_REPLICATED`、`CRDT_CONCURRENT` | Go 提供带应用合并函数的副本。Wiki 由浏览器中的 Yjs 合并。Node 的 CRDT 单元目前只进入拓扑。 |
| 工作流与 Saga | `DURABLE_WORKFLOW`、`compensation_method` | 可表达步骤、失败和补偿意图。持久定时器、工作流重放和补偿实现需要专门的执行引擎。 |
| 多语言部署 | `deployment`、显式传输 | 按语言选择本地实现。跨语言或跨部署依赖必须使用远程传输。服务发现、请求转发和集群编排需要应用配置。 |

### 行为契约

单写者、行为表和计算阶段可以独立使用。需要异步衔接时，在同一个 `CellOptions` 中声明 [`pipeline_dispatch`](pipeline.md#用-protoactor-协调异步计算)。`pipeline` 是首段服务全名，`event`、`on_success`、`on_failure` 引用已有事件，`timeout_ms` 限定单次工作的时间。[协议](../proto/sf/arch/v2/arch.proto)定义字段，[架构模型](../internal/archir/dispatch.go)检查端口、拓扑、部署和转移，生成器按类型接入已有函数。

状态所有权说明谁保管数据。`CellOptions.behavior` 进一步描述一个实例可以经历哪些控制状态。下面的[作业示例](../proto/testdata/behavior/v1/behavior.proto)允许一次尝试成功，也允许它回到队列。

```protobuf
behavior: {
  states: ["queued", "running", "done", "cancelled"]
  initial: "queued"
  terminal: ["done", "cancelled"]
  transitions: [
    { source: "queued" event: "start" target: "running" },
    { source: "queued" event: "cancel" target: "cancelled" },
    { source: "running" event: "attempt" target: "done" },
    { source: "running" event: "attempt" target: "queued" }
  ]
}
```

同一事件可以对应多个结果。允许有环，也允许没有终态的常驻服务。状态和事件名不能为空或带首尾空白。每个状态必须从初始状态可达，终态无出边，其余状态至少有一条出边。生成器拒绝重复状态、重复终态、相同的转移三元组和未声明的状态引用。拓扑插件在 `topology.json` 的节点上保留行为表，`sf docs` 为声明了行为的 Cell 生成状态图和转移表。

Go 目标为本地声明生成 [状态机](../templates/codegen/go/arch_behavior.go.tmpl)与[逐边测试](../templates/codegen/go/arch_behavior_test.go.tmpl)。上面的测试协议特意声明了 `FULL_CUSTOM`，所以它只保留模型。去掉该声明后，调用 `JobStep(JobInitialState, JobEventStart)` 得到 `running`。再调用 `JobStep("running", "attempt", "done")` 明确本次尝试成功。省略多分支事件的目标、传入非法目标或从终态继续都会返回原状态和错误。状态值与事件值保留协议中的原始字符串。

[Wiki 刷新](../examples/wiki/src/internal/biz/pipeline.go)使用 `RefreshStep`。接收触发事件时分配一个运行 ID，排队回执已经是 `running`。编译结束后根据中断、已提交批次和待重试项选取成功、部分成功或失败事件。持久化时仍按空间、运行 ID 和预期旧状态条件更新，拒绝迟到的结果。重试创建新的运行记录。生成的状态机不会自行调用 RPC 或写库。

实例数据、重试次数、操作守卫与副作用由业务实现决定。某个状态存在抽象出边，无法保证调用者一定触发它，也无法保证重试最终成功。

## 4. 生成与校验

[archir](../internal/archir/) 解析架构声明，建立服务、资源和依赖关系。权限声明发生冲突时生成失败。同步 RPC 循环会被拒绝。异步反馈环可以建模，仍需为拥塞、重试与反馈放大设计限额。

### 4.1 后端与扩展

- CLI 与独立应用插件使用[同一后端计划](architecture.md#后端计划与能力)，按产物注册适配器。运行时、默认语言、Web 输出和验证顺序分别由计划指定。
- Go 的接口实现由 Kratos 官方插件和 Wire 接线。`RegisterArchitecture` 是业务把本地单元注册给 Kratos 的入口。参见 [Wiki 的业务注册](../examples/wiki/src/internal/biz/architecture.go)。
- 浏览器使用 Protobuf-ES、Connect-Web 和 Connect Query。`fullstack` 的 `/rpc` 经 Connect-Go 进入同一套 Kratos 策略。Node 使用 Connect Node，通过 `openServices` 创建处理器和本地单元。
- `sf _plugin typescript` 生成服务索引、策略、注册表和初始方法，消息编解码由 Protobuf-ES 负责。Java、Rust 可作为远程依赖建模，当前 CLI 没有这两种应用生成目标。
- 插件使用标准 `CodeGeneratorRequest` / `CodeGeneratorResponse`。可通过 `buf.gen.yaml`、`buf.gen.typescript.yaml` 和 `sf template export` 定制。详见[生态对照](ecosystem.md)。

### 4.2 协议测试

[测试输入](../proto/testdata/)覆盖控制状态、反馈、环形缓冲、分片、远端调用与流水线。应用级验证见[维护说明](HANDOFF.md)。

## 5. 进一步扩展的准入条件

新增运行后端时，先给出真实业务样本和无法用现有插件满足的需求。定义支持的状态、并发和失败语义，给不支持的声明提供明确诊断。再增加生成项目的独立构建、契约互通、拥塞、取消、停机和故障恢复测试。部署前按目标数据、并发和机器规模测量延迟分位数、吞吐、资源消耗及错误率。
