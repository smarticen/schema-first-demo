# Protobuf、Lean 与生成代码的语义一致性

本页供框架维护者复核生成器的语义一致性。`sf verify` 负责生成、质量检查、测试和构建。`sf prove` 单独检查原始描述符与中间模型，加上 `--generated DIR` 可复核已构建的测试工程。排查现有产物是否漂移时，先运行 `sf prove --generated DIR`，避免重新生成覆盖现场。

## 用一份模型验收前后端

需要 [Elan](https://github.com/leanprover/elan)、仓库指定的 Go 和 Node.js 环境，以及 `sf tools install` 安装的插件。在仓库根目录执行，输出目录选用新路径。

```sh
go install ./cmd/sf
sf tools install
sf new ../inventory-model --schema-only --target fullstack \
  --module example.com/inventory --resource stock_item \
  --fields "label:string,available:bool,count:int64,release_date:timestamp"
sf add pipeline frames --dir ../inventory-model \
  --stages decode:2,gray:4,collect:1 --capacity 32
sf lint --dir ../inventory-model --strict-auth

sf verify --dir ../inventory-model --target fullstack --out ../inventory-app
sf prove --dir ../inventory-model --generated ../inventory-app \
  --require-pipeline --out ../Application.lean
sf prove --dir ../inventory-model --generated ../inventory-app \
  --require-pipeline --check ../Application.lean

sf verify --dir ../inventory-model --target typescript --out ../inventory-node
sf prove --dir ../inventory-model --target typescript --generated ../inventory-node \
  --require-pipeline --out ../Node.lean

sf prove --dir ../inventory-model --generated ../inventory-app --peer ../inventory-node \
  --require-pipeline --out ../Paired.lean
sf prove --dir ../inventory-model --generated ../inventory-app --peer ../inventory-node \
  --require-pipeline --check ../Paired.lean
```

`fullstack` 检查 Go 服务、TypeScript SDK 和浏览器客户端。若目标是 `typescript`，同样的流程检查 Node 服务及其客户端。`go` 只检查 Go 后端。目录模式默认从 `sf.yaml` 读取目标。纯模型支持用 `--target` 临时选择目标。所选目标只写入对应的输出工程。上面这条链有 3 个阶段，队列上限合计 96，并行执行上限合计 7，最多接纳 103 个在途任务。

| 目的 | 命令 | 成功条件 |
| --- | --- | --- |
| 提交设计前检查 | `sf prove --dir ../inventory-model` | 描述符、模型、类型、图和适用的本地工作单元满足证明义务 |
| 生成并验收 | `sf verify --dir ../inventory-model --target fullstack --out ../inventory-app` | 项目生成、lint、配置要求的质量检查、测试和构建通过 |
| 复核现有项目 | `sf prove --dir ../inventory-model --generated ../inventory-app` | 重新读取源模型，重新编译项目协议，检查实际接线和反射结果 |
| 跨语言核对 | 在 `--generated` 后加 `--peer ../inventory-node` | 两个已构建的后端实现同一模型的同一组服务和本地工作单元，所有共有观测满足联合定理 |
| 复核证书 | 在相应的 `prove` 命令后加 `--check ../Application.lean` | 新计算的模块与保存版本逐字节相等，并通过当前 Lean 内核检查 |
| 复核证据包 | 同一次 `prove` 的参数加 `--check-evidence DIR` | 使用当前工具和可信项目重新采样，逐字节核对输入、原始报告、检验器源码和证明 |
| 要求所有工作单元接线 | 加 `--require-bindings` | 目标上的本地单元全部有 RPC、已绑定工作单元或可执行流水线，未解决路由为零 |
| 要求行为覆盖 | 加 `--require-behavior` | 所有输入 Cell（含分配给其他后端的 Cell）均声明行为图，且至少有一张图。仅作为依赖导入的服务不在此范围 |
| 验证程序精化 | 加 `--refinement FILE` | 至少一张行为图，且每张图都有命名的 Lean 程序、逐步映射证明和所有转移的可达见证 |
| 验证生产决策 | `--refinement FILE --decisions DIR` | [提取的函数](behavior-decisions.md)在所有建模输入上符合独立业务规则，每个可观测效果满足对应 Cell 的程序转移 |
| 验证执行轨迹 | `sf prove --traces FILE` | [样本](behavior-traces.md)从初态连续运行，覆盖所有声明转移。与 `--refinement` 合用时逐条还原具体执行 |
| 要求完整流水线 | 加 `--require-pipeline` | 至少一条可执行的本地线性链，所有本目标的 `PIPELINE` 路由均已解决。单个算子不能满足此条件 |

以上证明选项只适用于 `sf prove`。`prove --out` 和 `prove --check` 互斥。只检查模型时无需安装应用依赖。`--descriptor-set` 输入须包含传递依赖，可重复使用 `--file-to-generate` 传入入口的导入路径并指定 `--target`。缺少入口清单时按全部文件处理。

**只对可信应用使用 `--generated` 和 `--peer`**。探针在临时目录编译 Go，并执行项目初始化、服务器构造、生成的中间件和本地 Node 模块。探针不启动监听端口，不调用用户业务 RPC。它会在内存中调用官方插件作对照，不会把应用重新生成后当作被检对象。`--check` 只把指定文件当作字节读取，交给 Lean 的源码由当前工具重新导出。

**只对可信 Lean 源码使用 `--refinement`**。框架在临时工程中编译指定的文件，按输入服务全名从独立模块检查它的证明。它不会自动读取项目目录或旧证据包中的实现。复核时需再次指定同一份实现。与 `--peer` 联用时，Lean 还要求两份行为表相等，项目只提供一份程序模型。两种语言的手写业务代码仍需分别验证。

复核接线时，`--generated DIR` 应指向带有项目配置和绑定的完整测试工程。用 `sf prove --generated DIR --check-evidence EVIDENCE` 重新采样并比对已有证据。只需复核行为模型时，框架内置的[作业模型](../formal/lean/README.md#作业模型的独立重放)可以直接使用描述符。

## 三条独立的数据路径

```mermaid
flowchart TD
  P[Protobuf 源文件] --> D[Buf 描述符和入口清单]
  D --> R[直接读取扩展选项]
  D --> I[archir 解析及生成计划]
  R --> A{逐项比对}
  I --> A
  A --> G[标准 protoc 插件和项目模板]
  G --> O[构建后的 Go 与 TypeScript 项目]
  O --> E[Go 反射和 AST、TS 编译器和运行时探针]
  R --> L[Lean 应用证书]
  I --> L
  E --> L
  L --> C[独立导入模块核对数据和定理类型]
  O --> T[实测消息、回执和状态快照]
  T --> F[样本行为验证和独立重放]
  C --> F
```

1. [描述符读取器](../internal/semantics/)直接读取原始扩展和文件清单。它独立计算部署、默认值、服务依赖、事件、通道、端口、方法策略和本地工作单元。线性链从入度为零的节点顺向走完整条路径。[生成计划](../internal/archir/pipeline.go)从无向连通分量识别整条链。两者在入口、顺序、容量、类型或并行度上有分歧，生成或证明都会停止。七个插件都检查 `FileToGenerate` 的存在性、唯一性和[扩展定义](../internal/sfopts/schema.go)。扩展编号、类型、默认值和枚举取值必须兼容。拒绝 `RETENTION_SOURCE`，防止编译器在生成前丢弃权限等语义。
2. [产物检查](../internal/cli/prove_generated.go)重新编译已物化工程的协议，检查 API 文件清单、传递导入和 `topology.json`。来源是用户指定的模型与应用目录。`.sf` 缓存和生成注释都不能代替实际观察。Go 读取注册表、编译期反射和构造函数。Node 和浏览器检查 TypeScript 声明、编译输出和实际创建的客户端。
3. [证书生成器](../internal/modelproof/)把原始 `FileDescriptorSet` 按固定字节数切成常量，保留全部字节。[Lean 读取器](../formal/lean/SfCore/ProtoSource.lean)自行解码所有文件，按入口和目标语言计算服务、策略、通道、类型闭包与错误。[第二个模块](../internal/modelproof/obligations.lean.tmpl)导入证书，核对每条声明的值和定理类型。替换为空命题也会失败。
4. [复核程序](../formal/lean/SfCore/ReadInput.lean)用独立偏移扫描再次读取二进制，核对报告里的反射数据、注册表、构造器和挑战。任意切分都要按顺序还原原文，每段只能消费一个字段。Go 探针用 `grpc.ServiceRegistrar` 记录实际提交给服务器的处理函数和消息类型。TypeScript 样本核对解码、重编码和合并后的字段、未知标记和重复项。

### 可选的原始证据复核

```sh
sf prove --dir ../inventory-model --generated ../inventory-app --peer ../inventory-node \
  --require-bindings --require-pipeline --evidence-out ../inventory-evidence
sf prove --dir ../inventory-model --generated ../inventory-app --peer ../inventory-node \
  --require-bindings --require-pipeline --check-evidence ../inventory-evidence
```

导出必须指向新目录。使用 `--check-evidence` 时，`sf` 只比对包里的文件，不运行其中的代码。只有自己生成或已审阅的导出才适合执行 `sh ../inventory-evidence/replay.sh`。脚本在临时目录重放已有记录，不重新运行应用。

## 结论和范围

| 关注点 | Lean 检查 | 代码侧检查 |
| --- | --- | --- |
| 字段与消息 | [Wire](../formal/lean/SfCore/Wire.lean) 检查字段号、类型、基数、枚举值、嵌套、map、oneof、可选性、JSON 名、打包与默认值。保证被检查的双端对任意消息名和字段号的查找一致 | 从所有本地消息、公开 RPC 及类型化工作单元追踪字段引用，纳入实际依赖的外部消息、枚举和标准类型。核对官方插件输出、编译后的 Go 与 Protobuf-ES 描述符和被擦除的 TS 类型。对每个可达的具体消息做带未知字段的 `dynamicpb → Protobuf-ES → dynamicpb` 二进制往返 |
| RPC 与 SDK | [Interfaces](../formal/lean/SfCore/Interfaces.lean) 检查精确方法集合、请求、响应、流方向及双方共有的策略值。可供浏览器发送的本地公开方法必须出现在浏览器客户端 | [Go 探针](../internal/conformance/goprobe/)检查 Kratos HTTP、gRPC、Connect 的注册和处理方法、权限挑战、校验器和中间件链。[TS 探针](../internal/conformance/tsprobe/)检查生成的 SDK、Connect Query、传输和 Node 注册 |
| 请求准入 | [Access](../formal/lean/SfCore/Access.lean) 证明全部权限与任一角色的准入条件，并从方法表推导每项挑战的预期结果。每个方法都要有一次实际到达校验器的记录 | 对每个方法使用合成身份和非法输入。记录实际服务、方法、权限、角色、校验次数、gRPC 或 Connect 状态及错误原因 |
| 缓存失效 | 从主 HTTP 动词、同服务的缓存读取和当前方法的 TTL 重新推导写入影响，检查两种语言实际生成的策略值 | 探针和集成测试覆盖未缓存的 GET、普通写入、幂等重放和写入前发起的慢读取 |
| 错误响应 | [Faults](../formal/lean/SfCore/Faults.lean) 从枚举和注解推导规范名称、HTTP、gRPC、默认消息与元数据。存在本地浏览器路由时检查 Connect 默认响应，证明 Internal 和 Unknown 的消息已隐藏 | 实际调用 Go 错误助手和 Connect 适配器、TS SDK 的 `rpcError` 与 `serviceError`。记录返回码、消息及四个响应头 |
| 覆盖范围 | [Coverage](../formal/lean/SfCore/Coverage.lean) 从服务清单核对方法、独立算子、邮箱与流水线。没有待接线的本地流水线边时，`realized` 证明每条这样的边落在一条已观察且满足约束的链上 | 核对整个构造器集合，检查遗漏、重复和交换。这包括容量和并行度完全相同的两条不同链 |
| 调用图 | [Correspondence](../formal/lean/SfCore/Correspondence.lean)核对内部边、外部端点和同步秩。[Routing](../formal/lean/SfCore/Routing.lean)保留端口区分和背压类别，证明同步图无环、有限队列不超过声明容量 | 检查服务可见性、部署、显式及合成边、方向、重数、传输、局部性和事件 |
| 多段流水线 | 按服务身份、输入输出端口、消息类型、部署单元、阶段顺序、并行度和队列证明已观察的绑定对应同一条链。已接收数量等于在途加终止数量，正常执行在停止接收后有条件排空 | 读取 Go 构造函数中的真实参数和回调位置，或对 Node `openCells` 的入口、内核、后继和输出类型取证。逐段校验消息 |
| 单写者、分片和独立算子 | [Mailboxes](../formal/lean/SfCore/Mailboxes.lean) 检查命令、状态、分片键、工作者、容量、满队列策略和默认值。证明分片下标合法、单分片写者唯一、抽象排队和并发上界 | 查找类型化构造器和注册表中的每个工作单元。测试超载、拒绝、快照、取消、关闭及状态提交 |
| 业务行为 | [Behavior](../formal/lean/SfCore/Behavior.lean) 证明可达状态与转移的投影集合和声明相等，具体轨迹满足行为图，终态无法继续转移 | [作业程序](../formal/lean/tests/Job.lean)通过重试成功和取消两条[输入轨迹](../formal/lean/tests/job-traces.json)覆盖四条转移。轨迹重放无法证明编译后的程序与 Lean 程序等价 |
| 运行行为 | [Trace](../formal/lean/SfCore/Trace.lean) 按请求 ID 投影，允许不同请求交错。[ActorTrace](../formal/lean/SfCore/ActorTrace.lean) 校验样本中的成功提交、失败回滚和分片隔离 | 使用真实生成的应用记录执行结果。独立的输入和期望值防止两端同错也通过 |

### 同一份业务模型分别生成 Go 和 Node

`--peer` 适用于通用项目。`--generated` 指向当前目标的主应用，`--peer` 指向另一种后端。可以用 Go 服务或全栈应用对照独立的 TypeScript 应用。工具只编译一次源模型，在同一份描述符和相同入口上分别执行两次投影，再从两个实际工程重新读取协议与接线。两份生成工程各自携带的 `sf.yaml` 决定其布局，无法为对方另选一份“正确答案”。

[联合证明](../internal/modelproof/paired.lean.tmpl)包含 `Go.Application` 与 `Node.Application` 两份完整证书。`Comparison` 核对图、服务、工作单元、准入、错误和消息。`field` 对任意消息名和字段号成立。两端都有 SDK 时还检查浏览器入口、客户端字段及有实际路由的 Connect 错误响应。`occupied` 排除两端都没有 RPC、邮箱、独立算子或流水线的情况。[第二个模块](../internal/modelproof/paired_obligations.lean.tmpl)单独核对两套证书的输入与定理，并且要求联合结论也存在。

纯模型的 `--target` 保留契约中显式指定的部署语言。两个目标各自只负责一部分服务时，本地工作单元不同，联合证明会拒绝这种比较。请分别对两个目标运行 `prove --generated`，对跨服务传输另做集成测试。Go 独立后端没有网页，和 Node 比较时会核对服务端契约、消息和错误表，浏览器方法由 Node 的实际客户端验证。

[`task test:polyglot`](../tests/polyglot/run.sh) 在临时目录创建库存应用。它保持 `sf.yaml` 和所有输入不变，通过 `--target` 切换目标语言，依次生成全栈应用与独立 Node 应用。两次都启用 `--generated --require-pipeline`。两个模块的命名空间分别改名，证明体和所有数据保持原样。

[跨端定理](../tests/polyglot/Compare.lean) 要求消息、策略、图、服务清单、实际构造器、RPC、浏览器入口和 Connect 响应相等。还要满足 5 个服务方法、20 个准入结果、2 项错误、1 条三段流水线和 103 个在途名额。`admission` 通过方法契约和两侧实测推导结果相等。

[进程间测试](../tests/polyglot/cross.mjs) 在回环地址启动两个服务，各用一个 SQLite 文件。两套编译后的 TypeScript SDK 分别访问两端，检查认证、字段校验、幂等键、业务错误和缓存。每轮 16 次同键请求只能产生一次创建和 15 个重放标记。另一个[Go 客户端](../tests/polyglot/testdata/client.go)用生成的消息类型重放该请求。数量 `9007199254740993` 与相邻整数必须区分，纳秒时间戳必须保留，字段掩码要能清空非零值。

最后，测试只改 Node 模型的国际化键并重新生成。新应用必须仍能通过自身的校验，同时跨端的响应相等定理必须失败。`--peer` 还会在复核另一端的已物化模型时拒绝这个差异。正常样例的联合证明由六个检查器重放。

### 准入和缓存如何核对

`sf prove --generated` 在进程内为每个实际注册的本地公开 RPC 单独构造调用，不执行应用的业务处理器。受保护方法先测匿名，再对每项声明的权限分别测试缺失和等量替换。移除或替换权限时，探针同时去掉会直接或间接授予该权限的候选角色。Lean 检查替换值不属于当前方法的权限、角色或应用角色名称。除无角色、无关角色和逐项满足角色要求的试验外，还对每个声明角色测试一次仅凭角色得到的有效授权。公开方法也必须触发一次输入校验。每次挑战使用独立策略实例，避免不同试验消耗彼此的限流额度。

- 身份或授权被拒绝时，消息校验次数须为零。认证、权限和角色拒绝具有不同的原因。允许访问的身份发送非法消息时，校验器必须执行一次并返回 `VALIDATOR`。这组结果写入 `Application.access`，通过 `accessMatches` 和 `validationReached` 检查。把所有请求都拒绝的实现无法通过。`substitutedDenied` 和 `foreignRoleDenied` 要求同数量的错误权限与无关角色实际遭到拒绝。
- Go 探针使用合成校验失败，Node 探针保留真实的校验错误，输入本来合法时注入失败。实际 AIP 必填校验、UUID、数值边界及自定义 CEL 规则另由 HTTP 集成用例覆盖。Go 和 Node 都只返回首个违规项。未解码的非法报文由各自的传输库处理。
- 主 HTTP 动词为 GET 或 HEAD 的方法不会清读缓存。若服务存在缓存，未缓存且未声明为只读的 RPC 视作潜在写入。一次成功的新写入使旧缓存失效，单纯重放不重复失效。跨进程缓存、数据库唯一性以及由外部写入触发的刷新需要部署方实现。
- 频率按每分钟可补充的令牌数解释，初始容量等于该值。流式调用建流时扣一次额度，上传的每条消息仍需校验。每个服务默认最多保留 4096 个限流桶和 1024 个在途幂等写入键。相同用户在同一方法上复用幂等键时，不同输入立即返回 `IDEMPOTENCY_CONFLICT`。

### 错误码如何跨语言核对

`Faults.Decl` 保留上游的每层声明。错误表覆盖入口文件中顶层枚举的非零、非 `_UNSPECIFIED` 错误成员。枚举有别名时，按声明名选择助手，线上原因使用该数值的第一个名字。

保留错误定义时，即使只剩状态码，Go 插件也会生成 `DefaultError*`。这样添加或去掉可选元数据后，不用重写已创建的业务文件。默认文案缺省时，Go 和 TypeScript 的助手都保留空消息。`serviceError` 仅在找不到声明时使用调用方的备用文案。内部错误按下列规则处理。

1. Kratos 的 `errors.code` 优先，其次是 `errors.default_code`、v2 `status_code`、v1 `http_status`，最后才使用兼容推断值。有效错误码必须位于 400 至 599。测试按这个范围的每一个值对照 Kratos 的 gRPC 映射。
2. 对照实际编译出的错误表。使用本地浏览器路由时，探针还回读 Connect 状态、默认消息和 `X-Error-Reason`、`X-I18n-Key`、`X-Retryable`、`X-Fault-Class`。空值省略。文本头只接受首尾无空格的可打印 ASCII。`fullstack` 的 `connectAgree` 要求 Go 和 TS 两组观测相等。探针还会拒绝默认响应附带额外头或结构化错误详情。
3. 只有 HTTP 409 且原因为 `IDEMPOTENCY_CONFLICT` 时，Connect 才返回 `AlreadyExists`。其他 409 仍为 `Aborted`。同名的 500 必须保持 `Internal`，响应只含公开错误消息。测试会把两端同时改错，确认即使它们一致也过不了独立的 Lean 规则。

### 不能从证书推出的结论

- Lean 在内核中检查 Protobuf 原文与模型的对应关系。对真实 Go 和 TypeScript 的检查基于实际构建、反射和采样，不覆盖所有业务输入、时序或运行环境。Buf 将源文件编译为描述符、生成的机器码及探针运行环境都没有得到通用正确性证明。仅凭离线报告无法辨别伪造的整套输入和观测。
- Go 侧支持内置源路径、标准插件生成的 API 绑定及默认运行时。TS 侧检查项目锁定的 Protobuf-ES、Connect 和 TypeScript 输出。自定义模板即使功能等价也可能无法通过严格的产物检查。比如 Go 探针拒绝把中间件或服务配置切片交给无法追踪的函数或别名。修改受检模板应同步增加观察逻辑和反例。错误响应检查针对生成的默认助手。业务自行构造的错误、打包后的网页、网络网关与生产部署另行验收。
- 策略的跨语言投影包含公开性、角色、权限、作用域、超时、幂等、限流、审计和缓存。事务名、重试参数和补偿 RPC 作为元数据传递并核对，Lean 也会检查退避时间和本服务内的补偿方法引用。外部身份源、重试、补偿、跨副本幂等和持久化投递依赖业务和基础设施实现。超时不会撤销已发生的副作用。Go 处理器若忽略上下文取消，当前调用要等处理结束才能返回超时。Node 会先结束等待。两端都保留尚未结束的幂等写入，已完成的成功写入仍可重放。
- 图的通道容量证明针对逻辑缓冲区。阻塞时尚未获准进入的生产者、扩展库内部资源和消息大小不计入。端口和投递标签得到检查，消息真实到达次数、调度公平、处理时间和无死锁仍需要更强的假设。复杂分支、反馈、远端连接、共享内存和持久工作流需要专用实现。
- HTTP 检查能识别被前序变量路由拦截的固定路径、相同动词下的重复路径和等价路径模板。不同正则之间的任意包含、应用自定义过滤器及按主机或请求头分流仍需单独测试。

## 复现和定位故障

专项语义检查与应用启动分开执行。下列目标可以单独运行。

| 命令 | 主要检查 |
| --- | --- |
| `task proto:check` | Buf 构建、lint、全新生成后逐项比对框架 Go 绑定及目录 |
| `task test:formal` | [独立重放](../formal/replay.sh)证明库、[三段流水线](../proto/testdata/pipeline/v1/pipeline.proto)与[作业契约](../proto/testdata/behavior/v1/behavior.proto)，审计公理依赖并用六个检查器复核导出 |
| `task test:models` | 运行 `go test -v ./internal/archir/... ./internal/semantics/... ./internal/modelproof/...`，检查选项解析、语义投影和证书，覆盖作业程序、轨迹与 Go 决策的正反例 |
| `task verify` | 依次生成、测试和编译 Todo 与 Wiki，执行严格质量检查，应用无需提供模型证明或轨迹 |
| `task test:framework` | CLI、七个插件、真实生成工程、篡改反例、长链与负向证明 |
| `task test:polyglot` | 同一库存模型生成 Go 与 Node，核对两份真实应用证书，交叉调用两个服务并检查独立合法却不一致的反例 |
| `task test:wire` | Go 与 Protobuf-ES 双向交换含极值、未知字段、嵌套映射与不同合法编码的消息，回读结果由 Lean 检查 |
| `task test:semantics` | 同一份契约生成 Go 与 Node，比对证明条款，用实测轨迹和状态快照实例化定理并独立重放 |
| `task test:capacity` | 两端各十轮阻塞末段，核对 103 个唯一回执和第 104 个提交的等待 |

出现 `descriptor/IR mismatch` 时先对照入口清单和扩展定义。出现 `materialized model` 时对照源和目标的 `proto/`。编译绑定或接线不符时先保留现场，检查对应插件、版本和生成文件。证书不匹配时用另一个 `--out` 文件复验并比较差异。只在确认新契约与实测结论都符合预期后替换保存的证书。
