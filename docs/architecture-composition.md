# 从业务约束选择生成能力

先问三个问题。哪些操作可以独立读？谁有权改变状态？调用失败时，哪些结果已经对外生效？以履约为例，库存、运费、到达时间可以分别读，确认发货要检查当前状态，扣库存还要处理并发写和重复提交。这三件事可以共用消息类型，各自采用不同的执行方式。

```mermaid
flowchart LR
  F["契约事实<br/>Proto、SQL、应用绑定"] --> I["archir<br/>类型、依赖、状态与执行约束"]
  I --> P["目标计划<br/>处理器、能力与宿主责任"]
  P --> G["官方插件、库与静态模板"]
  G --> A["完整应用"]
  G --> H["独立 Go 组件"]
  G --> D["接口文档与内部执行图"]
  A & H & D --> V["行为回归、性能与维护量"]
  V --> F
```

Proto 决定接口、策略和依赖，SQL 决定已有查询，应用绑定决定实现来源。[中间模型](../internal/archir/)解析 `sf.arch.v2`。各[目标](architecture.md#后端计划与能力)按输入文件和部署语言选择能力。计划用于生成前检查，运行中的程序直接调用生成的函数和库。

## 选择最小的执行方式

| 何时选用 | 生成物与依赖 | 手写职责、代价与失败边界 |
| --- | --- | --- |
| 标准资源 CRUD | [资源契约](guide.md#建立第一个业务资源)、存储、策略和页面。存量 SQL 可另选 [sqlc 适配](buf.md#查询与响应) | 核对索引、分页、作用域和并发更新。跨资源业务约束留在应用 |
| 依赖一个已有方法 | [Effect](effects.md) 的 `needs.rpc` 生成类型化直调或 gRPC 适配，复用 Protovalidate | 宿主绑定函数或客户端。直调省去传输，入口中间件不会执行。未绑定返回 `ErrEffectUnavailable` |
| 固定的读依赖 | `compose.chain` 串行传值，`compose.join` 聚合独立结果，按需用 [errgroup](https://github.com/golang/sync/blob/v0.25.0/errgroup/errgroup.go) | 提供只读实现。分支复制请求，出错不返回部分结果。多个读可能看到不同版本 |
| 合法状态转移 | 生成的转移函数用 [stateless](https://github.com/qmuntal/stateless/tree/v1.8.0) 检查来源、事件和目标 | 应用选择业务结果、持久化和核对版本。两个进程都通过检查时仍需条件写入 |
| 单写者拥有可变状态 | Go 的 Actor 实现采用 [Proto.Actor Go](schema-ecosystem-research.md#actorfsm-和-pipeline-能减少哪些工作)，生成邮箱准入、监督和回执适配 | 应用选所有者和容量。同一 PID 串行处理，排队增加延迟。重启不保证消息重放或恢复内存状态 |
| 多批次分阶段计算 | [go-streams 流水线](pipeline.md)生成分段并发、背压、结果关联与排空 | 应用提供算子并管理批次寿命。慢段限制吞吐，多路完成可能乱序。取消后等实际计算结束再复用内存 |
| 同库原子写 | [事务绑定](effects.md#在数据库中完成一次操作)将匹配的 RPC 包入 `InTx`，提交成功才交付结果 | 应用在同一上下文中检查权限、版本并写入。远端调用不随本地回滚，可靠通知需另做事务发件箱、幂等和恢复 |
| 查询视图与命令 | [全栈 View](guide.md#库房查询与视图失效) 生成投影、失效通知和[命令表单](buf.md#挂载命令表单) | 宿主选择页面和刷新范围。浏览器投影不减少传输量，服务器仍须过滤敏感数据。通知失败不能撤销写入 |

只描述能在生成前校验的关系。[gRPC Federation](https://github.com/mercari/grpc-federation#readme) 适合用 Proto 和 CEL 描述跨服务聚合、字段转换与条件。已有这样的网关可直接复用其 RPC。这里仅生成类型完全匹配的固定读组合。折扣分支、循环、补偿和冲突合并仍写普通函数，避免再维护一种语言的类型系统、调试器和执行器。[Blood](schema-ecosystem-research.md#blood-能借鉴什么) 的启发在于把需求与实现分开。Go 类型可以检查处理器签名，无法证明其中没有副作用。

## 运行履约样例

在仓库根目录按[工具说明](ecosystem.md#版本基线)准备 Go、Buf、官方插件和 Wire，安装当前 CLI。以下命令使用临时目录，不需要启动数据库。

```sh
export PATH="$(go env GOPATH)/bin:$PATH"
go install ./cmd/sf
sf plan --presets
demo="$(mktemp -d)"
cp -R proto/testdata/fulfillment "$demo/"
mkdir -p "$demo/schema/bindings"
printf 'application: Application\n' > "$demo/schema/bindings/app.yaml"
sf plan --dir "$demo"
sf plan --dir "$demo" --format json
go test -count=1 -run '^TestGeneratedComposition$' ./internal/cli
```

[计划](../internal/cli/plan.go)在临时目录编译模型，不执行迁移、自定义插件或应用实现。包含 `compose` 时，完整 Go 或全栈应用必须在 `schema/bindings/app.yaml` 指定 `application`，否则检查失败。独立组件插件无需这项绑定。

项目计划列出公开 RPC 的 `handler`、事务是否包装、能力和已配置预设。`--presets` 单独列出内置模板、输出和前置条件，无需项目或 Buf。CI 可先核对 JSON 的 `version`，再审查新增的 `application-required`、仅有声明的 `model-only` 和不支持的能力。冲突配置可能直接导致命令失败。`generated` 只表示该部分有生成实现。

[履约契约](../proto/testdata/fulfillment/v1/fulfillment.proto)中应看到两条公开查询。应用提供五个处理函数，可以直接用 `ShippingEffects` 满足此例的 `Application` 接口。[测试](../internal/cli/composition_test.go)从同一契约分别生成 Kratos 应用和独立组件，走 [HTTP 入口](../internal/cli/testdata/fulfillment/transport_test.go)并检查[短路、取消、并发峰值和重复发货](../internal/cli/testdata/fulfillment/composition_test.go)。

- `Delivery` 是 `query-chain`。先用 `Locate(Request)` 得到 `Zone`，再用 `Estimate(Zone)` 得到 `ETA`。每次只执行一步，失败即停。单步链可直接转交一个查询。链上不能配置非零 `parallelism`。
- `Overview` 是 `query-join`。三个读接收同型请求，分别填满 `Summary` 的三个独立消息字段。每个分支独享一份请求副本。省略并行度、填 0 或 1 均内联串行执行。此例填 2，**每个请求**至多同时运行两个分支，上限不能超过分支数。首次失败取消同组上下文并等待已启动分支退出。宿主另设全局并发预算和截止时间，处理器必须响应取消。

[生成前检查](../internal/archir/composition.go)要求二选一、同步一元、被调方法显式声明 [NO_SIDE_EFFECTS](https://github.com/protocolbuffers/protobuf/blob/main/src/google/protobuf/descriptor.proto)，禁止组合事务、事件、重试或补偿。链的相邻类型必须相同。汇合字段须为单个消息，排除集合和 oneof，字段与提供方法均不能重复。所需 Effect 从引用推导，`WarehouseService.Reserve` 不会随 `Get` 一起暴露。内部文档列出步骤、字段和每请求并行上限。`sf docs export --public` [移除组合细节](../internal/cli/docs_composition_test.go)，发布前仍须审查公开注释、示例和错误。

## 独立生成 Go 组件

**生成处理器或状态机。** 用官方 Go 插件生成消息绑定。在能解析全部导入的 Buf 模块中，把以下条目加入 `buf.gen.yaml` 的 `plugins`，按需选一项或两项。对履约输入执行 `buf generate`，随后在宿主模块执行 `go mod tidy` 和 `go test -race ./...`，审查版本变动。

```yaml
- local: [sf, _plugin, template]
  strategy: all
  out: components
  opt: [preset=go-effects]
- local: [sf, _plugin, template]
  strategy: all
  out: components
  opt: [preset=go-fsm]
```

`effects_gen.go` 生成一元处理器和可选组合，按[样例](../internal/cli/testdata/fulfillment/composition_test.go)填充 `ShippingEffects` 后调用 `ComposeOverview(ctx, req)`。不支持单写者运行时或向量处理器。`fsm_gen.go` 提供 `ShippingStep(state, event)`，需要可生成的行为图。两者都用 `package components`，无需复制应用布局或生成服务桩。

**生成工作单元。** 用以下条目替换上面的预设，避免重复定义。填入宿主模块名，沿用 `protoc-gen-go` 的 `go_package` 或对应的 `M文件名=导入路径` 映射。

```yaml
- local: [sf, _plugin, go]
  strategy: all
  out: workers
  opt: [components=true, go_module=example.org/host]
```

插件只输出 `package components` 的架构代码和测试，不更新宿主的 `go.mod`。省略数据库和 Connect 选项，至少选择一项 Go 工作单元、行为或 Effect。[宿主测试](../internal/cli/testdata/components_test.go)用 `NewScanCoordinatorDispatch` 绑定两个算子，把流水线注册到 `NewArchRuntime`，由已有 ActorSystem 启动 PID。结束时等待 PID 停止，调用 `Stop` 并等待 `Start` 返回。在本仓运行 `go test -count=1 -run '^TestBufGoComponents$' ./internal/cli` 可复现[完整配置和依赖检查](../internal/cli/components_test.go)。

**生成服务或调用远端方法。** 完整 Go 应用由 [Kratos 自动注册公开服务](effects.md#kratos-自动注册公开服务)。调用 Python 等语言提供的 RPC 时，用 `needs.rpc` 选择方法，声明[显式 gRPC 通道](effects.md#跨语言-grpc-调用)并绑定官方客户端。其他语言可复用协议生成客户端，服务端需自行实现注册、授权、存储和生命周期管理。

## 验收与反馈

能力包只共享跨应用稳定的接口、模板和行为测试。行业团队在自己的契约、SQL、模板数据和函数里维护状态名、费率、审批规则和术语。用第二个无关业务验证可复用性，固定生成工具、库和契约版本，升级时比较计划、生成差异和新旧客户端行为。

- **功能与文档分别计算。** 在动工前列明验收行为和文档条目，分别统计可由声明完整重建且通过测试或审阅的条目数占比。部分生成单列，同时记录声明、定制模板、手写逻辑、测试和共享层的净维护量。80%–90% 是待验证的目标。生成文件行数、处理器数量和工作时间各有不同含义。
- **维护量按同一行为比较。** 备好上述工具和 Python 3，在仓库根目录运行 [`python3 tests/composition/measure.py`](../tests/composition/measure.py)。两个临时 Go 模块使用相同依赖、五个处理函数及测试，分别生成 Effect 和状态机，以 `go test -race -count=3 ./...` 验证串行短路、并发峰值 2、请求隔离、失败取消与排空、缺失处理器、非法输入输出及并行分支 panic。
  - 共同契约 90 行，处理函数及组装 15 行。A 用 `needs.rpc` 增加 9 行协议和 [57 行手写 Go](../tests/composition/testdata/manual.go)。B 用 `compose` 增加 27 行协议，组合代码全生成。按 `buf format` 和 `gofmt` 后的非空行计，排除生成物、测试及工具配置，合计 **171 → 132，少 39 行**。
  - 若 A 已有依赖声明，扣除 9 行后仍少 30 行。这个差值只衡量两条履约查询的维护规模，不能外推到项目整体或换算为工时。
- **性能按每次请求比较。** 在仓库根目录运行 `GOMAXPROCS=2 SF_BENCH_COMPOSITION=1 go test -count=3 -timeout=50m -run '^TestGeneratedComposition$' -v ./internal/cli`。[基准](../internal/cli/testdata/fulfillment/benchmark_test.go)每次汇合三项读取，下表取三轮中位数（Linux amd64，Go 1.26.11，Intel Xeon Platinum 8370C）。手写 `Checked` 组与生成代码执行相同的请求复制和校验。手写基准均省略绑定检查和 panic 恢复。`Direct` 还省去复制和校验，仅作开销下界。

  | 实现 | 轻计算（ns/op） | 轻计算（分配次数/op） | 每项模拟等待 1 ms（ms/op） |
  | --- | ---: | ---: | ---: |
  | 手写 `Direct` | 563.4 | 4 | 3.596 |
  | 手写 `CheckedDirect` | 5,002 | 7 | 3.986 |
  | 生成内联 | 5,025 | 7 | 3.732 |
  | 手写 `CheckedErrgroup2` | 23,920 | 17 | 2.686 |
  | 生成并行度 2 | 26,573 | 20 | 2.702 |

  三项轻计算时，生成内联与手写 `CheckedDirect` 耗时接近，分配次数相同。两路并发更慢且增加分配。每项模拟等待 1 ms 时，生成代码用两路并发可将耗时从 3.732 ms 降到 2.702 ms。模拟等待不能代表生产负载，上线前还要用实际负载复测尾延迟、错误率、队列占用和恢复时间。
