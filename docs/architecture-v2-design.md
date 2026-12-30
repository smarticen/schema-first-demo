# 用 Protobuf 建模应用架构

`sf.arch.v2` 把服务、状态所有者、通信方式和部署意图放进 [Protobuf 扩展](../proto/sf/arch/v2/arch.proto)。[中间模型](../internal/archir/)供检查器、插件、生成器和文档共用。支持生成和执行的目标为 Go、Go + TypeScript 网页、TypeScript + Node.js。设计时区分三件事。

1. **表达能力**。描述符可以声明多语言部署、持久工作流或共享内存通道。
2. **可执行能力**。每项能力需要对应的后端、注册逻辑和生命周期。仅出现在 `topology.json` 中的声明不会创建消息代理、调度器或远端进程。
3. **验证能力**。Lean 检查抽象语义。应用的正确性、可用性和吞吐依赖生成代码、手写逻辑、实际依赖与部署环境的测试。

## 1. 生成边界

接口签名、字段校验、RPC 策略、注册、启动和停止适合生成。状态转移、事务范围、跨节点故障恢复和权限判定需要应用提供。避免用固定生成比例衡量覆盖率。验收时看新增一种模型后能否生成、启动、处理请求、在并发下保持不变量并正常退出。

## 2. SF-Core 的六个建模维度

`SF-Core` 用六个维度描述软件架构。[arch.proto](../proto/sf/arch/v2/arch.proto) 在标准 `google.protobuf.*Options` 上定义六个扩展，编号为 `51001` 至 `51006`。旧版 `sf.v1` 使用 `50001` 至 `50004`。并发、组合等维度由扩展内的嵌套消息表达。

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
| Actor | `OWNED_EXCLUSIVE`、`SINGLE_WRITER` | Go 的有界邮箱和 suture 监督，Node 的本地串行任务队列。应用提供状态转换函数。 |
| 分片并发 | `PARTITIONED_SHARDED`、`partition_key_expr` | 按键路由到进程内单写者。重新分片和状态迁移属于应用责任。 |
| 环形缓冲 | `BOUNDED_RING_BUFFER_SPSC/MPSC` | Go 复用 go-disruptor。检查容量是大于等于 2 的二次幂。不能据此推断端到端无锁、CPU 亲和性或持久化。 |
| 流水线 | `DATAFLOW_PIPELINE`、`COMPOSITION_COMBINATOR_PIPELINE` | [本地线性流水线](pipeline.md)按端口类型生成有界调度、背压、错误短路与取消。Go 使用 go-streams，Node 使用 p-queue，CPU 核心计算可交给 Piscina。 |
| 数据局部性 | `MOVE_COMPUTE_TO_DATA`、`deployment.unit`、`locality_zone` | 可与流水线、分片或其他执行模型组合。部署保证实际共置，应用负责分配和租用内存。跨进程 Arrow 或共享内存传输需专门实现。 |
| 事件溯源与 CQRS | `APPEND_ONLY_LOG`、`PUBSUB` | 记录事件关系，验证消息类型。可靠投递、重放和去重需选配存储及消息代理。 |
| 协同编辑与 CRDT | `CRDT_REPLICATED`、`CRDT_CONCURRENT` | Go 提供带应用合并函数的副本。Wiki 由浏览器中的 Yjs 合并。Node 的 CRDT 单元目前只进入拓扑。 |
| 工作流与 Saga | `DURABLE_WORKFLOW`、`compensation_method` | 可表达步骤、失败和补偿意图。持久定时器、工作流重放和补偿实现需要专门的执行引擎。 |
| 多语言部署 | `deployment`、显式传输 | 按语言选择本地实现。跨语言或跨部署依赖必须使用远程传输。服务发现、请求转发和集群编排需要应用配置。 |

### 行为契约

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

同一事件可以对应多个结果。允许有环，也允许没有终态的常驻服务。状态和事件名不能为空或带首尾空白。每个状态必须从初始状态可达，终态无出边，其余状态至少有一条出边。生成器拒绝重复状态、重复终态、相同的转移三元组和未声明的状态引用。拓扑插件在 `topology.json` 的节点上保留行为表。

框架维护者从仓库根目录执行以下步骤，在临时目录生成作业模型的描述符与证书。

```sh
work=$(mktemp -d)
buf build --config tests/buf.architecture.yaml --as-file-descriptor-set \
  --path proto/testdata/behavior/v1/behavior.proto -o "$work/job.binpb"
go run ./cmd/sf prove --descriptor-set "$work/job.binpb" \
  --file-to-generate behavior/v1/behavior.proto --require-behavior \
  --traces formal/lean/tests/job-traces.json --refinement formal/lean/tests/Job.lean \
  --out "$work/Application.lean" --evidence-out "$work/evidence"
```

`--traces` 读取独立的轨迹文件。命令将重试后成功、取消两条轨迹关联到描述符中的服务，并验证它们能在作业程序中完整重放。输入格式与拒绝条件见[业务轨迹协议](behavior-traces.md)。

`--refinement` 会执行显式传入的可信 Lean 文件。框架从描述符确定要检查的服务，要求每张已声明的行为图都有具体程序、初始状态和每一步的映射证明，以及每条边的可达见证。缺少任一服务或没有行为图都会失败。见[接入与复核步骤](../formal/lean/README.md#作业模型的独立重放)。

`--require-behavior` 要求所有输入服务都有行为契约，包括指定其他目标语言的输入服务。仅作为依赖导入的服务无需声明。默认按实际覆盖数报告，不会给未声明的服务补一张空图。该示例显式选择了自定义业务代码，因此会报告未绑定的作业单元。需要可执行绑定时另加 `--require-bindings`。

Lean 从原始字节重新读取每张行为表，检查其与中间模型一致，再证明可达状态集合和终态条件。实例数据、重试次数、操作守卫与副作用由业务实现决定。某个状态存在抽象出边，无法保证调用者一定触发它，也无法保证重试最终成功。[作业的 Lean 实现](../formal/lean/tests/Job.lean) 直接引用生成的行为表，用无上限的失败次数示范如何证明每一步都符合契约。通用证明见[转移系统与抽象映射](../formal/lean/README.md#表达能力与应用证明)。

## 4. 兼容与生成

### 4.1 兼容 `sf.v1`

[archir](../internal/archir/parse.go) 先读取旧服务、资源和依赖，再叠加 v2。策略、字段与错误的兼容逻辑在 [sfopts](../internal/sfopts/options.go)。新模型只需 v2。迁移时使用以下对应关系，避免长期维护两套注解。

| 旧声明 | 新声明 |
| --- | --- |
| `(sf.v1.service)` 的领域、内部服务、依赖、事件 | `(sf.arch.v2.cell)` 的 `domain`、`internal`、`depends_on`、`consumes_events` |
| `deployment_unit` | `cell.deployment` 的单元和语言 |
| `resource.table` | `cell.state.durability.storage_ref` 取 `db:<表名>` |
| `(sf.v1.method)` | `(sf.arch.v2.port)` 的 `policy`、`emits_events` 和元数据 |
| `(sf.v1.field)` | `(sf.arch.v2.field_contract)` |
| `(sf.v1.error)` | `(sf.arch.v2.error_contract)` 配合官方 `(errors.code)` |

权限声明发生冲突时生成失败。同步 RPC 循环会被拒绝。异步反馈环可以建模，仍需为拥塞、重试与反馈放大设计限额。

### 4.2 后端与扩展

- CLI 与独立应用插件使用[同一后端计划](architecture.md#后端计划与能力)，按产物注册适配器。运行时、默认语言、Web 输出和验证顺序分别由计划指定。
- Go 的接口实现由 Kratos 官方插件和 Wire 接线。`RegisterArchitecture` 是业务把本地单元注册给 Kratos 的入口。参见 [Wiki 的业务注册](../examples/wiki/src/internal/biz/architecture.go)。
- 浏览器使用 Protobuf-ES、Connect-Web 和 Connect Query。`fullstack` 的 `/rpc` 经 Connect-Go 进入同一套 Kratos 策略。Node 使用 Connect Node，通过 `openServices` 创建处理器和本地单元。
- `sf _plugin typescript` 生成服务索引、策略、注册表和初始方法，消息编解码由 Protobuf-ES 负责。Java、Rust 可作为远程依赖建模，当前 CLI 没有这两种应用生成目标。
- 插件使用标准 `CodeGeneratorRequest` / `CodeGeneratorResponse`。可通过 `buf.gen.yaml`、`buf.gen.typescript.yaml` 和 `sf template export` 定制。详见[生态对照](ecosystem.md)。

### 4.3 协议测试

[测试输入](../proto/testdata/)覆盖控制状态、反馈、环形缓冲、分片、远端调用与流水线。应用级验证见[维护说明](HANDOFF.md)。

## 5. Lean 4 证明与工程验收

### 5.1 从应用到定理

1. 框架维护者使用 `sf prove --dir <测试工程>` 通过 Buf 编译应用入口和传递依赖。[选项检查](../internal/sfopts/schema.go) 对照 CLI 绑定检查扩展、字段和枚举。编译完成的描述符可以通过 `--descriptor-set` 输入。原始集合不携带 `FileToGenerate` 清单。可以用 `--file-to-generate` 指定入口，用 `--target` 指定目标。默认按 Go 处理全部服务。
2. [中间模型](../internal/archir/inputs.go) 从应用文件选择服务和应用级部署清单，追踪显式依赖。仅导入的同进程服务没有本地提供方时会报错。远程依赖要声明传输。外部端点单独计数，排除在内部边证书之外。
3. [独立读取器](../internal/semantics/)从原始选项重建另一份契约，逐项比对中间模型。[证书生成器](../internal/modelproof/certificate.go)写出符号表、端口声明、RPC 策略、消息及字段、边、同步秩、队列和本地工作单元。服务和类型的全名是证书数据。
4. `--generated` 通过[产物探针](../internal/conformance/)检查已生成应用的 Go、TypeScript 代码、实际反射描述符、服务注册、SDK 与队列绑定。核对第三方消息时，沿公开 RPC、应用消息和类型化工作单元的字段追踪完整引用。
5. [Lean](../formal/lean/README.md) 直接从完整的二进制描述符推导模型，核对入口、方法、类型闭包、错误与部署。可执行复核独立检查原始观测。第二个模块[导入应用证书](../internal/modelproof/obligations.lean.tmpl)，核对具体数据及每条定理的类型，避免缺失、弱化或替换证明对象后仍报告成功。`--require-pipeline` 还要求存在完整的本地线性链，不能有待接线的本地路由。

### 5.2 形式化边界

| 证明文件 | 条件和结论 | 工程验收仍需覆盖 |
| --- | --- | --- |
| [Certificate](../formal/lean/SfCore/Certificate.lean) | 秩沿每条同步边严格下降，故同步调用无环。端点、正容量、相邻类型与全部关联内部边必须一致 | 描述符到有限图的提取是否完整，外部调用和运行时部署是否正确 |
| [Correspondence](../formal/lean/SfCore/Correspondence.lean) 与 [Routing](../formal/lean/SfCore/Routing.lean) | 核对源声明、端口、部署与局部链的接线。按原始通道的交互和背压类别解释图，含外部端点 | 真实传输、调度与投递 |
| [Coverage](../formal/lean/SfCore/Coverage.lean) | 根据完整服务清单核对工作单元与路径。总接线证明要求每条本地流水线边都在实际构造的链中 | 清单的抽取、运行时调度和远程拓扑 |
| [Faults](../formal/lean/SfCore/Faults.lean) | 检查错误定义、gRPC 状态、Connect 默认消息与响应头，证明内部错误消息已隐藏 | 业务代码返回了哪个错误、网关的响应转换 |
| [Interfaces](../formal/lean/SfCore/Interfaces.lean) 与 [Wire](../formal/lean/SfCore/Wire.lean) | 核对服务、SDK、浏览器的方法集合与策略，检查具体字段与引用的类型 | 探针忠实性、外部动态消息与业务权限映射 |
| [Mailboxes](../formal/lean/SfCore/Mailboxes.lean)、[ActorTrace](../formal/lean/SfCore/ActorTrace.lean) 与 [Trace](../formal/lean/SfCore/Trace.lean) | 单写者、分片、独立算子、流水线与实测样本的逐请求对应 | 样本之外的执行与任意用户代码 |
| [Flow](../formal/lean/SfCore/Flow.lean) 和 [Progress](../formal/lean/SfCore/Progress.lean) | 从空态开始，在途加终止数等于已接收数。在途数不超过各段容量与并行度之和。无新准入或失败时，正常步骤数有界，任何无法继续的正常执行均已排空 | 真实调度公平性、内核返回、外部提交者、字节占用、任务身份和吞吐 |
| [Software](../formal/lean/SfCore/Software.lean) 与 [Behavior](../formal/lean/SfCore/Behavior.lean) | 任意给定 LTS 的有限与无限运行对应。声明的行为图具有精确的可达状态集合和显式终态 | 实现与抽象之间的状态、事件映射和每一步模拟条件 |
| [Deployment](../formal/lean/SfCore/Deployment.lean) | 每个服务和方法唯一归属，跨单元边界成对、传输和已声明端口兼容 | 网络可达性、远程路由和实际部署 |
| [Roles](../formal/lean/SfCore/Roles.lean) 与 [Access](../formal/lean/SfCore/Access.lean) | 角色继承闭包、有效授权与受测身份的准入决定 | 真实用户的身份来源、成员关系与业务作用域 |
| [Universality](../formal/lean/SfCore/Universality.lean) | 双计数器程序有限步模拟、串行交互轨迹嵌入、分布式有限轨迹对应 | 业务转移、计算资源和目标语言能否实现这些行为 |
| [Paradigms](../formal/lean/SfCore/Paradigms.lean) | Actor 定向路由、状态隔离、有界缓冲和分片性质。半格律成立且副本收到相同更新时，合并结果一致 | 引用共享、故障恢复、分片热点、网络重试和业务合并律 |
| [CodegenSoundness](../formal/lean/SfCore/CodegenSoundness.lean) | 从解码、内核计算、再编码和往返律推出 `wrap_sound_and_complete`。多语言双模拟要求彼此能解码对方的编码并还原逻辑消息，允许编码字节不同 | 真实 Go、TypeScript 和各插件的输出、数据库、协议栈及编译器 |

[反例](../formal/lean/SfCore/Examples.lean) 涵盖同步调用无环却无法前进、异步响应乱序和两个各自无损的编解码器不兼容。`retry` 与 `compensation_method` 目前检查参数和 RPC 引用，重试、事务补偿和恰好一次处理仍需应用与存储系统提供保证。

### 5.3 防止证明退化

框架维护使用 [proto/testdata](../proto/testdata/) 中的独立契约。修改行为语义时在仓库根目录执行以下两项检查。

1. `task test:models` 运行 `go test -v ./internal/archir/... ./internal/semantics/... ./internal/modelproof/...`。测试从原始选项核对中间模型和证书，覆盖错误容量、遗漏转移、缺失定理、私有公理和占位证明等反例。[作业决策测试](../internal/modelproof/decisions_test.go)还会反转 Go 函数的返回值，检查一致性证明能否发现偏差。
2. `task test:formal` 执行[传递公理审计](../formal/lean/SfCore/Audit.lean)，只允许 `propext`、`Classical.choice` 和 `Quot.sound`。[重放脚本](../formal/replay.sh)用[流水线](../proto/testdata/pipeline/v1/pipeline.proto)和[作业契约](../proto/testdata/behavior/v1/behavior.proto)生成证书，并核验[作业程序](../formal/lean/tests/Job.lean)与[两条轨迹](../formal/lean/tests/job-traces.json)。脚本回读导出文件，核对声明、类型和证明体，再用六个检查器独立重放。

应用交付单独运行 `task verify`。该任务对 Todo 和 Wiki 执行严格质量验收，不参与模型证明。跨语言测试见[消息互通、逐请求轨迹与负载对照](semantic-consistency.md#复现和定位故障)。证明边界见[复现步骤](../formal/lean/README.md)。

## 6. 进一步扩展的准入条件

新增运行后端时，先给出真实业务样本和无法用现有插件满足的需求。定义支持的状态、并发和失败语义，给不支持的声明提供明确诊断。再增加生成项目的独立构建、契约互通、拥塞、取消、停机和故障恢复测试。部署前按目标数据、并发和机器规模测量延迟分位数、吞吐、资源消耗及错误率。
