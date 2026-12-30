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

### 容量估算与边界

输入队列容量都是 32，三个阶段的并行度分别为 2、4、1。该线性链最多允许 `32 + 2 + 32 + 4 + 32 + 1 = 103` 个已接收的在途任务。[测试输入](../proto/testdata/pipeline/v1/pipeline.proto)使用 64、32、16 的队列容量，对应上限为 119。这些数值只计入已接收、排队或正在执行的任务，未计入等待提交的调用者、底层库缓冲或每批次的实际字节数。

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
4. 任何阶段失败都会跳过后续阶段。已运行的计算需配合取消并停止读写，所有者在某个槽的所有读写者退出并确认结果后，才能复用该槽。各槽独立递增代次，无需等最慢的槽完成。关闭超时只表示等待期限已到，后台工作可能仍在执行。

## 范围

自动接线支持同进程的线性链、每段一个输入和一个输出、无状态或共享只读视图、异步消息、至多一次投递和有界阻塞。并行完成的次序可能变化。分支汇合、外部消息传输、断点恢复、窗口、水位线、跨进程共享内存以及严格一次处理需要明确的应用实现。性能验收时建议同时比较单线程直接计算、同并行度直接并行和流水线，并检查输入未改动、每槽输出、完成代次、错误短路和并行上限。
