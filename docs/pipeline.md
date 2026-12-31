# Pipeline 与内存中的数据

Pipeline 定义一批工作经过哪些计算阶段、各段允许多少并发，以及下游忙时上游如何减速。数据可以是图像帧、音频块、交易批次或遥测读数。ETL、ELT 都是应用场景。

| 关注点 | Protobuf 声明 | 在本例中的含义 |
| --- | --- | --- |
| 执行 | `DATAFLOW_PIPELINE` 和 `parallelism` | 每个阶段都有自己的并发上限 |
| 组合 | `COMPOSITION_COMBINATOR_PIPELINE` | 将上游输出端口接到下游输入端口 |
| 背压 | `BOUNDED_BLOCK` 和 `capacity` | 等待队列满后，生产者等待空位或取消 |
| 放置 | `MOVE_COMPUTE_TO_DATA`、`deployment.unit` 和 `locality_zone` | 计算与数据所有者同处一个进程。声明可检查配置冲突，实际放置由部署负责 |
| 表示 | `BatchRef` 和应用持有的缓冲区 | 数据留在内存里，队列只传槽号、代次和范围 |

## 从空模型开始

```sh
sf new ../compute --schema-only --target go --module example.com/compute
cd ../compute
sf add pipeline frames --stages decode:2,gray:4,collect:1 --capacity 32
sf verify --out ../compute-go
sf docs export --out ../compute.md
```

模型目录包含 `sf.yaml` 和 `proto/api/frames/v1/frames.proto`。运行 `sf generate --out ../compute-go` 可保留实现并更新生成代码。复制模型目录，把 `sf.yaml` 中的 `target` 改为 `typescript`，再运行 `sf verify --out ../compute-node`。同一份契约可以继续使用。没有公开服务时只产生内部工作入口。

`sf add pipeline` 用阶段名称和可选并行度声明一条链。未填并行度时默认为 1。修改各阶段的 `parallelism` 和输入容量后重新生成即可。第一段容量写在输入端口，其余各段由入边定义，输出直接返回调用者。只需要一个独立算子时用 `sf add cell scoring --paradigm pipeline --workers 4`。Go 调用 `biz.NewScoringCellStage(handle)` 后用 `Call(ctx, command)` 提交。Node 调用 `cells["scoring.v1.ScoringService"].send(command)`。独立算子只声明输入，返回类型由内核决定。两端都校验和复制命令，按端口配置限制排队和并发。`sf add cell` 创建的普通单元显式声明 `DROP_NEWEST` 和 256 个等待位，已满时拒绝新请求。手写模型省略背压时默认等待空位。

## 用 Proto.Actor 协调异步计算

适用于同一文档的多次预览、重新计算缩略图等只关心最新结果的任务。下面在另一个空目录创建 Go 模型。

```sh
sf new preview --schema-only --target go --module example.com/compute
cd preview
sf add pipeline frames --stages inspect:2,compute:3 --capacity 8 --coordinator
sf generate --out ../preview-go
sf docs export --out ../preview.md
go -C ../preview-go test -race ./internal/biz
```

带 `--coordinator` 且省略 `--stages` 时，默认只生成 inspect 和 compute。涉及发布或写库的 [Effect](effects.md) 应在结果通过版本检查后执行。

[`--coordinator` 模板](../templates/codegen/proto/pipeline.proto.tmpl)在原有阶段之外加入一个持有控制状态的 Cell。它的 `behavior` 声明 `ready → running → ready/failed`，并允许 `running` 再次收到 `submit`。同一个 Cell 中的五个字段决定由哪个事件提交任务、如何标记完成。

```proto
pipeline_dispatch: {
  pipeline: "frames.v1.FramesInspectService"
  event: "submit"
  on_success: "completed"
  on_failure: "failed"
  timeout_ms: 30000
}
```

应用注入两个已有的 `func(context.Context, *frames.FramesBatchRef) (*frames.FramesBatchRef, error)`。可将返回的原生 Props 交给现有的 `github.com/asynkron/protoactor-go/actor` 系统。这里的 `biz` 指生成的业务包，`frames` 指生成的消息包。

```go
props, pipe := biz.NewFramesCoordinatorDispatch(inspect, compute)
pid := system.Root.Spawn(props)
ref := &frames.FramesBatchRef{Slot: 1, Generation: 7, Length: 64}
future := system.Root.RequestFuture(pid, ref, 35*time.Second)
reply, err := actor.ResultWithContext(ctx, future)
if err == nil {
    switch result := reply.(type) {
    case error:
        err = result
    case *frames.FramesBatchRef:
        // 发布前再核对应用持有的槽位代次。
        useResult(result)
    }
}
```

| 所需行为 | 生成的接线 |
| --- | --- |
| 串行接收和监督 | 一个 PID 对应一个逻辑所有者。Proto.Actor 管理有界邮箱和一对一监督。多个 PID 可共享同一条流水线。 |
| 合法转移 | [stateless 模板](../templates/codegen/go/arch_behavior.go.tmpl)根据行为表生成 `FramesCoordinatorStep` 和逐边测试。去掉 `running → running` 后，忙时再次提交会得到非法转移错误。 |
| 耗时工作 | go-streams 并发执行两个阶段。原生 PID 的邮箱满时发送方可能阻塞。Actor 向流水线提交时使用非阻塞的 `TryDispatch`，入口已满会回复 `ErrArchQueueFull`，原任务继续有效。 |
| 异步结果 | [调度模板](../templates/codegen/go/arch_dispatch.go.tmpl)在 Proto.Actor 的 `ReenterAfter` 内检查本次提交的序号，通过后才更新状态并答复原请求。旧请求收到 `ErrArchSuperseded`。 |

**“最新”按同一 PID 成功提交的次序判断。** 这个序号与业务版本、槽位代次相互独立。已被取代的计算可能仍在读写，调用者超时也不会自动收回已借出的内存。内核应处理不可变输入、遵循取消并自行释放租约。在停机时先对每个 PID 调用 `system.Root.PoisonFuture(pid).Wait()`，再调用 `pipe.Shutdown(ctx)`，检查两步的错误。完整示例见[集成测试](../internal/cli/testdata/coordinator_test.go)。

绑定仅支持 Go 同进程内的有界、至多一次、线性流水线。新建时需要一个内部单写者、单个匹配流水线首段的输入、无歧义的触发与完成事件和正超时。插件[在生成前检查](../internal/archir/dispatch.go)这些约束。内部文档会给出时序图，`sf docs export --public` 隐藏内部执行细节。已有 Actor 也可直接调用 `pipe.TryDispatch`，由应用提供任务 ID 和版本检查函数。

持久化发布需要事务、幂等与恢复约定，可以像 [Wiki](../examples/wiki/README.md#编译审计与鉴权) 那样分别使用审计单写者、编译流水线和刷新状态机。数据库决定最终写入条件。用 `sup, box := biz.New…Supervisor(...)` 创建监督策略和邮箱，再交给 `rt.Supervise(sup, box)`。

## 核对实际接线

拓扑插件从同一份模型生成 `topology.json`。`edges` 记录显式服务通道及声明的传输和投递要求，`pipelines` 给出能直接生成的本地阶段与队列容量。遇到多路输入、外部端点或不支持的投递语义时，`pipeline_warnings` 会列出无法按整条线性流水线生成的原因。手写的应用路由仍可使用独立阶段。

内部文档站的架构拓扑页与 `sf docs export` 的服务拓扑章节共用这些结果。查看投递要求时，要另行核对存储、重放和去重机制。`--public` 不包含这些接线信息。

## 容量估算与边界

开头三段示例的输入队列容量都是 32，三个阶段的并行度分别为 2、4、1。该线性链最多允许 `32 + 2 + 32 + 4 + 32 + 1 = 103` 个已接收的在途任务。[测试输入](../proto/testdata/pipeline/v1/pipeline.proto)使用 64、32、16 的队列容量，对应上限为 119。这些数值只计入已接收、排队或正在执行的流水线任务，未计入 Actor 邮箱、等待提交的调用者、底层库缓冲或每批次的实际字节数。

停止接收新任务、业务内核能返回且没有新失败时，已接收任务按顺序排空。Go 和 Node 的真实内存生命周期、取消、错误短路和停机行为需要在应用中通过集成测试和基准测试验证。

### 读懂流水线

[流水线契约测试](../proto/testdata/pipeline/v1/pipeline.proto)采用三段不同的容量。`topology.json` 的 `pipelines[].stages` 按数据流顺序列出消息类型、工作并行度和容量。`topological_order` 记录服务依赖顺序。

```mermaid
flowchart LR
  pool[驻留内存的输入和工作区]
  entry[提交 BatchRef] -->|等候 64| inspect[检查 · 2 路]
  inspect -->|等候 32| compute[计算 · 4 路]
  compute -->|等候 16| publish[发布 · 1 路]
  publish --> ack[返回结果]
  compute -.按槽访问.-> pool
  ack -.确认读写已结束.-> pool
```

并行度限制正在执行的任务，容量限制已接收且仍在排队的任务。容量计量单位是引用数。上游仍需限制发起调用的协程或 Promise 数量，例如按空闲槽位提交，完成后才租出下一批。慢阶段会成为吞吐上限。调大队列可以吸收短时突发，也会增加内存占用和尾延迟。

## 接入计算内核

Go 的 `biz.NewFramesDecodeLocalPipeline(decode, gray, collect)` 接收三个类型化函数。初始契约中每个函数都接收 `context.Context` 和 `*v1.FramesBatchRef`，返回 `(*v1.FramesBatchRef, error)`。调用 `result, err := p.Call(ctx, ref)` 等待自己的结果。在业务用例的 `RegisterArchitecture(rt *biz.ArchRuntime)` 中调用 `rt.Add(p)` 可由 Kratos 统一启停。独立运行时由所有者调用 `p.Shutdown(ctx)`。

Node 的 `web/server/cells/` 保存每个阶段的 `handle`。在业务处理器的 `open(options)` 中通过生成的注册表调用。

```ts
const frames = options.cells["frames.v1.FramesDecodeService"];
const result = await frames.send(
  { slot: 0, generation: 1n, offset: 0, length: 65536 },
  context.signal,
);
```

同型输入和输出可先透传。修改阶段类型时同步更新两端的端口、对应通道与业务实现。TypeScript 使用 Protobuf-ES 和 Protovalidate 处理消息，p-queue 控制异步并发。CPU 密集计算可使用 Piscina 工作线程，在启动时共享 `SharedArrayBuffer`，每个任务只发送槽位、代次、偏移和长度四个字段。

## 内存生命周期

1. 所有者分配常驻输入和工作区，给每个在途任务独占的输出区间。每次复用槽位都递增 `generation`。
2. 在访问时校验代次、槽位、非零长度和边界。使用 `length <= size - offset` 可避免相加溢出。明确计量单位，本例按像素计。
3. 输入保持只读。工作线程将结果写到对应工作区，最后发布完成代次。避免把裸指针暴露给外部调用方。
4. 任何阶段失败都会跳过后续阶段。已运行的计算需配合取消并停止读写，所有者在某个槽的所有读写者退出并确认结果后，才能复用该槽。各槽独立递增代次，无需等最慢的槽完成。`Close()` 停止接单并让已接收的工作排空。`Shutdown(ctx)` 等待排空，期限用尽时向运行中的上下文感知内核发送取消信号，排队中的同类任务会跳过计算。没有 `context.Context` 参数的普通函数无法被中断。收到超时错误后不能立即复用缓冲区，可以用新的等待期限再次调用流水线的 `Shutdown` 确认已经退出。

## 范围

自动接线支持同进程的线性链、每段一个输入和一个输出、无状态或共享只读视图、异步消息、至多一次投递和有界阻塞。并行完成的次序可能变化。分支汇合、外部消息传输、断点恢复、窗口、水位线、跨进程共享内存以及严格一次处理需要明确的应用实现。性能验收时建议同时比较单线程直接计算、同并行度直接并行和流水线，并检查输入未改动、每槽输出、完成代次、错误短路和并行上限。
