# 用契约组合软件和文档

RPC 由 Proto 定义，存储查询由 SQL 定义，领域判断由应用函数给出。怎样选择直调、组合读、单写者和事务，见[架构决策表与可运行的履约样例](architecture-composition.md)。技术选型见[生态清单](ecosystem.md)。以下区分仓库已有实现和可选的外部工具。

## Blood 能借鉴什么

[Effect 实现与示例](effects.md)借鉴了显式依赖和可替换处理器。两个同名项目的语义有区别。

- [Anomaly 的 Blood](https://github.com/anomalyco/blood#readme) 用 `@derive` 派生 JSON、命令行和 HTTP 代码。[Effects 指南](https://github.com/anomalyco/blood/blob/dev/docs/guide/effects.md)用 `needs`、`fails` 描述依赖和错误，在装配时提供服务并允许替换。它仍处于早期预览阶段，1.0 前不保证向后兼容。可借鉴的是从类型派生重复代码、在装配时替换服务。仓库已有类似入口，例如 [Todo 的 Build](../examples/todo/src/internal/biz/todo.go) 接收生成的依赖。测试时可注入替身。
- [jkindrix 的 Blood](https://github.com/jkindrix/blood#readme) 自述为研究编译器，探索代数效应、线性类型等，并明确提示不适合生产。两者都无需成为本框架的构建或运行依赖。

## 跨语言复用的边界

[官方插件协议](https://github.com/protocolbuffers/protobuf/blob/main/src/google/protobuf/compiler/plugin.proto)规定了进程间交换格式。插件从标准输入读取二进制 `CodeGeneratorRequest`，用 `proto_file` 解析包含导入项的类型图，按 `file_to_generate` 选择生成范围，再向标准输出写 `CodeGeneratorResponse`。因此 Go 写的插件也能生成 TypeScript。多个插件读取同一批描述符，若后一个工具需要前一个产生的新 Proto，要单独安排下一轮生成。

[本仓库的协议入口](../internal/plugin/protocol.go)与[应用装配](../internal/plugin/sfapp/app.go)已分开。[内置目标](../internal/plugin/sfapp/config.go)是 Go、Go 全栈和 TypeScript。接入已有 Python gRPC 服务时，可用[导入契约和显式通道](effects.md#跨语言-grpc-调用)把官方客户端绑定成一个 Effect。新增 Python 消费者可直接用 [gRPC Python](https://grpc.io/docs/languages/python/quickstart/) 生成客户端，前提是服务暴露兼容的 gRPC 端点。新客户端仍需配置身份、超时和错误处理。要让 Python 充当完整后端，还要实现服务注册、策略执行和数据访问等适配，并通过相同的行为测试。

| 已知事实 | 可直接复用 | 仍需决定 |
| --- | --- | --- |
| 字段和消息约束 | [Protovalidate](https://github.com/bufbuild/protovalidate#supported-languages) 提供 Go、Java、Python、C++、JS/TS 实现 | 各入口实际调用校验器。按 [AIP-203](https://google.aip.dev/203)，字段行为注解本身不执行校验。跨租户权限另查当前身份和资源 |
| RPC 和请求类型 | [Protobuf-ES](https://github.com/bufbuild/protobuf-es) 与 [Connect-Query](https://github.com/connectrpc/connect-query-es) 提供类型和查询集成 | 跨资源刷新、编辑冲突与草稿保留由应用决定，复杂字段见[资源页面限制](buf.md#资源页面) |
| 表结构与已有查询 | [sqlc](https://github.com/sqlc-dev/sqlc) 从 SQL 生成类型化查询接口，可先只纳入一个读查询 | 管理事务和连接，核对空值、排序、分页及数据库方言 |
| 契约注释与架构声明 | 普通 Proto 可选 [protoc-gen-doc](https://github.com/pseudomuto/protoc-gen-doc) 输出 Markdown。已有架构选项时直接用[拓扑插件](../internal/plugin/sftopology/gen.go) 的 `reference=true` 生成参考数据和架构图 | 发布前区分内外部读者。使用[文档命令](../internal/cli/docs.go)的公开视图并检查输出。运维处置和设计理由需作者说明 |

## Actor、FSM 和 Pipeline 能减少哪些工作

**Go 单写者采用本地 Proto.Actor，编译流水线继续用 go-streams。** [Wiki 审计](../examples/wiki/proto/api/audit/v1/audit.proto)要求串行写入，[编译](../examples/wiki/proto/api/compiler/v1/compiler.proto)允许 8 路并行。两个端口各声明 64 个等待位。[应用装配](../examples/wiki/src/internal/biz/architecture.go)绑定审计和编译函数。生成的写入适配器借用当前事务上下文，调用 Proto.Actor 的 `RequestFuture`，发布方等待处理结果后才能决定是否提交。两者在同一进程中运行，无需额外传输、消息序列化或远程节点。跨进程部署需重新设计事务边界和失败恢复。

[Go 模板](../templates/codegen/go/arch_runtime.go.tmpl)选用 [Proto.Actor Go `v0.0.0-20261230144113-1abe3223ebd3`](https://github.com/asynkron/protoactor-go/tree/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor)（[Apache-2.0](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/LICENSE)，[Go 1.26](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/go.mod)）。固定提交便于复现。邮箱调度、单个 Actor 的监督和停止交给同一框架。同一个 Kratos 生命周期内的多个监督组共用一个 ActorSystem。

| 机制 | 库提供的能力与应用边界 |
| --- | --- |
| 背压 | [`actor.Bounded`](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor/bounded.go) 满时阻塞，底层入队不接受调用方上下文。`BoundedDropping` 会丢旧消息。发送前用 [`x/sync/semaphore`](https://github.com/golang/sync/blob/v0.25.0/semaphore/semaphore.go) 控制等待位，`Acquire(ctx, 1)` 支持取消，`TryAcquire(1)` 失败时拒绝本次新消息，实现 `DROP_NEWEST` |
| 原生 PID | [MailboxMessageObserver](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor/mailbox.go) 在入队前区分系统消息与普通消息。原生 Props 通过此扩展点限制等待数，底层仍用 Proto.Actor 的队列。可避免底层环形队列的容量取整问题，也能在监督停止时放行被阻塞的发送者。[上下文终结器](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/ctxext/extensions.go)在 PID 终止时释放等待名额。[回归测试](../internal/cli/testdata/coordinator_test.go)覆盖容量 1、3、满队列时耗尽重启次数，以及重启时 `Close` 出错导致的终止 |
| 监督 | `WithGuardian` 配置 [`NewOneForOneStrategy`](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor/strategy_one_for_one.go)，仅重启故障 Actor。[时间窗口内超过重试上限](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor/child_restart_stats.go)时停止。重启不保证失败消息重放，业务错误仍由处理函数回传 |
| 停机 | 先排空编译，再停止审计准入并发送 [`Poison`](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor/root_context.go)，让先前入队的消息有机会处理完。发送成功只代表入队，事务成功仍以写入回执及提交结果为准 |
| 数据流 | [go-streams v0.13.0](https://github.com/reugn/go-streams/blob/v0.13.0/flow/flat_map.go)（MIT）的 FlatMap 提供工作协程，多路执行可能乱序。模板保留请求与响应关联、取消后释放和排空逻辑。替换算子时按[流水线基准](pipeline.md)比较单线程、同并发直接调用和流水线 |
| Node | [Node 模板](../templates/codegen/node/node_cell_runtime.ts.tmpl)沿用 [p-queue 10.0.0](https://github.com/sindresorhus/p-queue/tree/v10.0.0#signal)（MIT）。运行中取消可能先释放并发槽位，模板在任务开始后分离排队取消信号，避免同分片并发写入。[XState](https://github.com/statelyai/xstate)（MIT）可用于界面状态转换和异步任务编排 |

[状态机模板](../templates/codegen/go/arch_behavior.go.tmpl)复用 [stateless v1.8.0](https://github.com/qmuntal/stateless/tree/v1.8.0)（BSD-2-Clause）。[声明](https://github.com/qmuntal/stateless/blob/v1.8.0/config.go)允许自环和互斥守卫。[同步触发](https://github.com/qmuntal/stateless/blob/v1.8.0/modes.go)和[外部状态](https://github.com/qmuntal/stateless/blob/v1.8.0/statemachine.go)使多个运行实例可以共用只读图，每次调用只写临时状态。独立测试同时覆盖 64 个实例。对照 [looplab/fsm v1.0.4](https://github.com/looplab/fsm/blob/v1.0.4/fsm.go)，同一来源和事件映射到单个目标，重复定义会覆盖上一项。现有 Protobuf 契约允许一个事件有多个业务结果，需要显式选择。

### 从声明到运行中的任务

[`sf add pipeline --coordinator`](pipeline.md#用-protoactor-协调异步计算)把上面的三个范式组合起来。选择计算组件用有类型的 Go 函数签名，选择组合方式用 Protobuf 的端口和拓扑，选择执行方式用所有权、并发、容量和 `pipeline_dispatch`。相同的检查和计算函数也可以直接调用。独立函数便于单独测试并测量算法性能。

[模板](../templates/codegen/go/arch_runtime.go.tmpl)通过 [`LifetimeContext`](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor/lifetime_context.go) 限制工作寿命，使用 [`ReenterAfter`](https://github.com/asynkron/protoactor-go/blob/1abe3223ebd3065024939e54ef5f6f89ca2b0265/actor/actor_context.go#L344) 在同一 Actor 实例里检查任务序号。工作函数不会持有 `actor.Context`。新任务成功入队才取代旧任务，旧结果失效时内核仍可能执行。跨进程投递、业务版本冲突、数据库原子提交与崩溃恢复需要额外协议。对已提交的后台更新，Wiki 用提交后的检索版本和刷新运行记录恢复进度。

## 从已有代码提取可复用的部分

[Wiki 应用](../examples/wiki/README.md)按三个问题选择改造方式。

| 先核对的事实 | 适合的做法 | 应用仍需判断 |
| --- | --- | --- |
| 多处实现的是同一个标准容器或算法吗 | 用 [samber/lo](https://github.com/samber/lo) 组织集合转换，用 [go-radix](https://github.com/armon/go-radix) 做最长前缀匹配，[DOM](https://github.com/JohannesKaufmann/dom) 读取解析后的属性 | 同名实体的歧义、中文词界、撤回条件和文档资源上限 |
| 输入里已有类型、约束或稳定标识吗 | [取值表](buf.md#界面和文档共用字段取值)校验 `buf.validate`，用同一份数据生成 Go 检查、TypeScript 选项和操作说明。[sqlc 命名参数](https://docs.sqlc.dev/en/stable/howto/named_parameters.html)消除同一查询内的重复值 | 开放字段的历史值、当前可见范围、事务提交条件 |
| 多个操作共享交互惯例吗 | [React 操作预设](buf.md#从公开-rpc-生成-react-操作)连接 Protobuf-ES 方法和 [Radix 菜单](https://www.radix-ui.com/primitives/docs/components/dropdown-menu)，草稿和表格编辑复用已有 React、CodeMirror 与 Yjs 接口 | 用户意图、撤权后未保存内容的去向、焦点恢复和版本冲突 |

为每一种抽象保留能证伪它的测试。例如，删除一个协议允许的案例动作后，[三种模板都应拒绝生成](../internal/plugin/sfapp/source_test.go)。删除草稿对应的旧选项时，表单应继续显示原值，等用户主动选择。先比较净维护量，再决定是否为一个新场景增加声明语法。

## 如何验证收益

[参考数据中的 Field](../internal/plugin/sftopology/reference.go) 已从[字段选项](../internal/plugin/sftopology/constraints.go)读取必填标记、字符串长度等结构化约束。建议先用一个字段变更验证整条链。修改一次 `buf.validate` 的长度上限，检查浏览器提示、服务端边界样例、公开文档和旧客户端兼容性。直接读取标准选项，无法准确转述的自定义规则保留人工说明。另一个边界可看 [Todo 的 notifyCreated](../examples/todo/src/internal/biz/todo.go)，写入已提交后审计投递超时仅记录告警，事件类型本身推不出这条决定。

**80%–90% 是待验证目标。** [Wiki 复核](../examples/wiki/docs/generation-study.md)使用同一份脚本统计应用端的手写实现、声明、模板和生成清单，也单独报告新增的共享代码。继续固定功能与验收用例，按软件行为与文档条目分别检查能否从契约重建。不要把多语言输出行数解释为节省的开发工时。
