# 常驻内存的图像流水线

[同一份 Protobuf 契约](../../proto/sf/arch/v2/examples/pipeline.proto) 生成 Go 和 TypeScript 两个独立应用。每个应用在进程内处理 64 张 256 × 256 的 RGBA 图像，先转成灰度，再执行五点卷积。输入占 16 MiB，两个各 4 MiB 的灰度工作区交替复用。

## 运行

在仓库根目录执行 `task test:pipeline`。也可以使用已安装的 `sf`，或通过 `SF_BIN` 指定本地编译的 CLI。需要 macOS 或 Linux、Go、Buf、Wire、Node.js 及 npm。Node.js 可用 22.x 系列的 22.13 及以上版本，或 24 及以上版本。

```sh
go build -o ./bin/sf ./cmd/sf
export SF_BIN="$PWD/bin/sf"
sh tests/pipeline/run.sh
PIPELINE_PASSES=0 sh tests/pipeline/run.sh
PIPELINE_PASSES=3 PIPELINE_ROUNDS=12 sh tests/pipeline/run.sh go
sh tests/pipeline/run.sh typescript
GOFLAGS=-race PIPELINE_PASSES=3 PIPELINE_ROUNDS=1 sh tests/pipeline/run.sh go
```

脚本把原始契约复制到临时目录的 `proto/api/pipeline/v1/pipeline.proto`，分别执行 `sf generate`，先运行生成的契约测试，再运行图像负载，退出时清理临时工程。首次运行需要下载依赖。两个目标均使用 `db: none`。

## 验证每个请求的实际结果

`task test:semantics` 读取[同一份输入](semantics/invoice.proto.tmpl)，分别生成 Go 与 Node 项目。`sf prove --generated` 从两个项目回读端口接线、命令和状态、队列、分片键与工作者参数。测试比对两个模块自 `import SfCore` 起的全部证明条款，再执行真实内核。两端的日志独立写入 Lean，期望值由[单独的断言](semantics/obligations.lean.tmpl)给出。

- 流水线用四种消息和非字典顺序的服务。每端 11 个请求，覆盖正常、失败、输入无效、交接无效、取消和关闭。检查每个请求的可见事件，允许不同请求交错。
- 单写者和分片邮箱回读余额与明细，核对状态隔离、提交、回滚、取消、超载和关闭。独立算子检查两个执行位、一个等待位、输入快照与满队列拒绝。
- 同一份错误枚举同时声明 Kratos 显式值 429、枚举默认值 503 和 SF 备用值 400。`Observed.actual_errors` 要求两端均回读到 429、gRPC 8 及对应的消息、国际化键、重试标记和故障类别。
- [重放脚本](../../formal/check-export.sh)同时验证基础库、应用数据、已生成的定理、实际日志与观察定理。

## 对照 Lean 容量证明

运行 `task test:capacity`。这个[独立测试](capacity/run.sh)用 `sf add pipeline` 声明三个入口容量分别为 32、并行度为 2、4、1 的阶段。对 Go 和 TypeScript 分别运行 `sf prove --generated <应用目录> --require-pipeline`，检查预算为 103，并逐字比对除来源标头以外的证明内容。随后在新项目中阻塞最后一个计算内核，观察准入和停机。

- Go 直接向生成的输入队列提交 103 个引用，检查第 104 次提交在等待截止时退出。释放末段后验证 103 份唯一回执。用 `GOFLAGS=-race sh tests/pipeline/capacity/run.sh` 可启用竞态检查，默认从 `PATH` 查找 `sf`，也可以传入 `SF_BIN`。
- Node 通过生成的 `openCells()` 提交 104 个请求，等就绪的阶段完成交接，再关闭入口并释放末段。只有最后一个等待准入的请求被拒绝。其余回执均与各自的槽号和代次一致。

每端重复 10 次。测试检验这一配置下的运行行为。下方图像负载使用另一组队列容量 64、32、16，在途上界为 119。

## 数据和并发

| 阶段 | 并发上限 | 行为 |
| --- | ---: | --- |
| Inspect | 2 | 校验槽号、代次和槽内像素范围 |
| Compute | 4 | 再次校验引用，独占对应的灰度输出区，按整行计算 |
| Publish | 1 | 核对写入代次，拒绝过期或重复完成的结果 |

每个 `BatchRef` 只包含 `slot`、`generation`、`offset`、`length`。偏移和长度按槽内像素计。输入保持只读，计算直接写入预分配的工作区。

流水线中每个槽最多有一个在途任务。收到发布回执并核对该槽的结果后，所有者就可递增代次，立即提交下一张图。其他槽可以继续处理上一代。只有整个模式结束时才等待所有提交者退出。请求取消时，仍需等已接收任务的读写者退出后才能复用槽。

- [Go 实现](go/resident_test.go.tmpl) 使用生成的 `NewInspectLocalPipeline` 和 `Call`，逐个断言返回指针与提交指针一致。
- [Node 实现](node/server/owner.ts) 使用 `openCells()` 与 Piscina。四个工作线程启动时通过 `workerData` 共享 `SharedArrayBuffer`，每次只发送四个引用字段。小消息允许复制。所有阶段关闭后再关闭线程池。

测试覆盖过期代次、无效槽、整数溢出范围、非整行输入和非零偏移。前两段任一失败都不得进入发布阶段。每次调用都核对引用、写入和发布代次、逐帧结果。各模式还会核对每段的调用次数和并发上限。计时结束后再检查只读输入与整块输出的 CRC32。

## 解读结果

默认每张图执行 6 次卷积。设置 `PIPELINE_PASSES=0` 可单测灰度转换。`PIPELINE_ROUNDS` 默认 8，表示每个槽处理 8 帧。三种模式先各预热一轮，再分别清空输出区和计数器进行测量。每次预热和每次测量各有 45 秒的独立时限。计时不包含应用生成、线程启动或预热。

三种模式执行相同的检查、计算、发布、计数和回执校验。

- `direct` 用一个线程逐帧执行。
- `parallel` 用四路并行，每路负责 16 个槽并直接执行三个步骤。
- `pipeline` 通过生成的类型化流水线并发提交，最多 64 个在途任务，计算阶段同样为四路。

比较相同计算并发度时，使用 `parallel` 和 `pipeline`。Node 的这两项共用同一组 Piscina 工作线程。

每行报告像素数、输入字节数、累计灰度值、末轮 CRC32、耗时和输入吞吐量。默认每种模式处理 33,554,432 个像素，即 128 MiB 输入。`MiB_s` 只按输入量计算，卷积的中间读写另有开销。`peak` 表示流水线计时期间各段同时执行的处理函数数量峰值与声明上限。

脚本核对各模式的工作量和结果，不设速度门槛。轻量任务的排队与线程调度开销可能超过并行收益。比较性能时请固定 CPU 配额、运行时版本和负载，重复测量。启用 `-race` 的运行只用于检查数据竞争。
