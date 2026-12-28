# SF-Core 形式化模型

## 复现

安装 Elan 后，从仓库根目录运行以下命令。`lean-toolchain` 固定 Lean 4.37.1，项目只依赖 Lean 随附的库。

```sh
cd formal/lean
lake build
```

默认目标 `SfCore.lean` 引入所有证明和反例，最后执行 `#audit_sfcore`。它检查已加载的 `SfCore` 模块及当前模块中每条声明的传递公理依赖，包括私有声明。只接受 `propext`、`Classical.choice` 和 `Quot.sound`。占位证明、项目自定义公理以及超出名单的计算公理都会使构建失败。日志中的计数包含 Lean 自动生成的辅助声明。

从仓库根目录运行 `task test:formal` 可完成独立重放。[脚本](../replay.sh) 先用 `sf prove` 验证[流水线测试契约](../../proto/testdata/pipeline/v1/pipeline.proto)，再由 [LeanExport](../Export.lean) 导出所有项目定理和传递依赖。回读时比对声明的归属、类型和证明体，要求模型、端口、路由、字段、方法和每条指定的应用定理均在导出中。`task test:semantics` 还要求导出真实的 Go、Node 观测值以及 `Observed` 中对应的行为定理。`task test:polyglot` 在 `--paired` 模式下重放临时测试项目的两份完整证书与全部联合定理。最后使用固定工具链内的 `leanchecker`、`leanchecker-paranoid`、`lean4lean`、`nanoda_bin`、`con-leche` 与 `con-ron` 检查同一份导出。脚本在本机直接运行这些程序，不需要在生成的应用中安装 Lean。

## 验证应用

从仓库根目录用当前版本的 `sf` 导出应用证书。以下命令以 Todo 为输入，第二步用本目录中的源码独立复验。

```sh
proof_dir=$(mktemp -d)
sf prove --dir examples/todo --out "$proof_dir/Application.lean"
(cd formal/lean && lake build && lake env lean "$proof_dir/Application.lean")
```

要检查可信的生成项目，可以执行以下命令。`verify` 负责生成和构建，后一个命令直接检查已有应用。仅比较保存证书时也会重新计算证书并交给内核检查，用户给出的证明文件不会被执行。

```sh
sf verify --dir examples/todo --out "$proof_dir/app" --proof-out "$proof_dir/ObservedApp.lean"
sf prove --dir examples/todo --generated "$proof_dir/app" --check "$proof_dir/ObservedApp.lean"
```

也可以传入带传递依赖的 `--descriptor-set`，并按需指定 `--file-to-generate` 和 `--target`。需要可执行的本地线性链时，加 `--require-pipeline`。

[原始选项](../../internal/semantics/)、[中间模型](../../internal/archir/)和[已生成应用的探针](../../internal/conformance/)分别提供数据。每份证书保留服务全名、端口、消息定义、RPC 策略和绑定。`decide +kernel` 负责有限检查，[第二个模块](../../internal/modelproof/obligations.lean.tmpl)独立导入生成的 `Application`，逐项核对具体数据和定理类型。只检查基础库、应用定理缺失或换成更弱命题都会失败。证书头包含描述符、内置源码和模板摘要，记录入口、后端和观测范围。

`sf prove --generated <主应用> --peer <另一应用>` 从同一个描述符快照生成[联合证书](../../internal/modelproof/paired.lean.tmpl)。`Comparison.occupied` 要求实际接线非空。`Comparison.admission` 从两端各自的准入定理推导实测记录一致。[联合检查模块](../../internal/modelproof/paired_obligations.lean.tmpl)还会独立检查两份应用的原始数据和具名定理类型。

[Access.lean](SfCore/Access.lean) 将每个受检 RPC 的身份、所需权限和可选角色变为有序的挑战列表。`admission` 证明一般的准入条件，`Application.accessMatches` 检查整份实测记录，`Application.validationReached` 排除把所有身份一律拒绝的实现。`testedSubstitution` 和 `testedForeignRole` 要求记录包含等量替换的错误权限和陌生角色的拒绝结果。[Interfaces.lean](SfCore/Interfaces.lean) 还从同服务的缓存声明和主 HTTP 动词推导每个方法的缓存失效标志。

[ProtoSource](SfCore/ProtoSource.lean) 读取完整的二进制描述符。`completeInput` 要求所有文件记录完整、文件名与入口无重复，每个入口都存在。`fromProtobuf` 从同一字节序列重新计算模型、依赖、方法策略、错误和传递类型。Go 只能为大型模型提供加速用的服务分块，必须证明它们与原文顺序一致。

[ProtoCodec](SfCore/ProtoCodec.lean) 证明线类型 0、1、2、5 上的有序字段往返、拼接与非法边界拒绝。[Partition](SfCore/Partition.lean) 证明即使切分位置任意给定，接受的分段也与完整消息一致。可执行复核另读文件、选项定义、Go 注册记录、构造器和 Node 报告，检查它们与证书相符。编译器、工具链、探针运行环境和手写业务仍有独立的验证边界。见[检查范围与复验流程](../../docs/semantic-consistency.md)。

以下独立示例可直接传给 `lake env lean --stdin`。前两个节点构成同步调用，后两个节点组成流水线。

```lean
import SfCore
open SfCore

def model : Certificate := {
  ranks := [1, 0, 0, 0]
  edges := [⟨0,1,true,none⟩, ⟨2,3,false,some 32⟩]
}
theorem valid : model.Safe := Certificate.sound model (by decide)

def chain : FlatPipeline := { stages := [⟨1,2,2,64⟩, ⟨2,3,4,32⟩] }
theorem connected : chain.SafeIn model [2,3] :=
  FlatPipeline.soundIn chain model [2,3] (FlatPipeline.sound _ (by decide))
    valid (by decide)

open FlatPipeline
theorem limit {x : Load} {a b : Nat} (run : Run chain x a b) :
    occupancy chain.stages x ≤ 102 ∧ b ≤ a ∧ a ≤ b + 102 :=
  run.bound
theorem drainable {x : Load} {a b : Nat} (run : Run chain x a b) :
    ∃ y, Advances chain x y (effort chain.stages x) ∧ Idle chain y ∧ Run chain y a a :=
  run.drain connected.pipeline

#audit_sfcore
```

## 证明的适用范围

- **图**　`Edge` 依次记录起点、终点、是否同步、可选容量。`Certificate.sound` 从逐边检查推出端点在节点表内、已声明容量为正、同步路径不存在环。沿同步边，起点的秩必须严格大于终点的秩。对任意抽象内核，从空队列出发的有限执行保持已声明的队列上界。
- **通道解释**　`Certificate.project` 给出容量和同步性的简化投影。`Translation.Graph.Agrees.routed` 另从原始通道解释整个图，含外部输入输出。端口编码可逆，区分阻塞、两种丢弃、环形缓冲和无界队列。`Routed.acyclic` 和 `Routed.bounded` 给出同步无环和逻辑队列容量上界。单写环与多写环在此共享逻辑容量，生产者数量和物理传输由实现检查。
- **接口**　`Translation.Matches` 要求服务、SDK、浏览器的可见方法与预期集合逐项相等，保留输入、输出、流方向和策略。`Matches.browser_server` 证明可由 Fetch 发出的服务方法可从浏览器客户端调用。声明有效性检查鉴权与公开性冲突、流式方法限制、重试参数及补偿方法绑定。数据库提交、重试和补偿由应用负责。
- **错误**　`Faults.Matches` 按枚举值顺序和错误注解推导规范原因、状态和元数据。`Faults.Fault.response` 独立计算 Connect 返回码、默认消息和响应头。`Matches.redacted` 排除 Internal 与 Unknown 返回私有消息。对有本地浏览器路由的全栈应用，`Application.connectAgree` 连接两端的真实观测。
- **全局覆盖**　`Translation.Coverage` 按完整服务清单检查本地工作单元及路由，`Translation.Wiring` 将每个已生成的绑定与相应路径逐个对应。待接线数量为零时，`Translation.Realized` 保证每条本地流水线边都被已观察的有效链覆盖。
- **消息**　`Wire.Schema.Valid` 检查字段编号、嵌套引用、合成 map 项和枚举。`Wire.Matches.interoperable` 保证编译产物反射出来的后端与客户端，对任意消息名、字段号的结构查找一致。静态可达的导入消息也必须出现。字节级编解码通过独立的互通用例验证。
- **本地工作单元**　`Translation.Mailboxes` 和 `Translation.Workers` 从原始参数算出实际命令类型、并发、容量、满队列策略和分片。单写者每个分片至多运行一个处理器，独立算子没有声明输出类型。`ActorTrace` 用实际余额和明细对照有限样本，检查失败与取消的回滚、提交和分片隔离。
- **线性链**　`FlatStage` 依次记录输入、输出的消息类型编号、并发数和入口容量。`FlatPipeline.sound` 要求至少两段、并发数和容量均为正、相邻消息类型一致。`soundIn` 还要求阶段与路由等长、节点互异且存在，并以 `List.Perm` 核对与路由相连的全部内部边。每个相邻节点对恰有一条异步边，容量等于下游队列容量。首段容量来自入口，额外分支、回边和重复边均会失败。
- **负载**　`Run` 从空态开始，允许接收、调度、原子交接、末段完成和任意阶段失败。`Run.invariant` 证明在途数加已终止数等于已接收数。`Run.bound` 证明排队数和运行数之和不超过各段容量与并发数之和。示例中为 `64 + 2 + 32 + 4 = 102`。这个上界不包括等待提交的生产者，也不度量字节、任务身份或执行时间。
- **排空**　`Safe.progress` 选出最靠后的繁忙阶段，它可以调度、向有空位的后继交接或完成。停止接收且不发生新失败时，`Advances.remaining` 证明每个逻辑步骤精确消耗一个剩余工作单位，`Safe.first_entry`、`Safe.first_handoff` 给出第一件任务的准入和交接。`Run.drain` 构造一种排空调度。`no_infinite` 排除无限正常步，`Run.drain_all` 证明任意正常调度达到初始剩余步数或无法继续时，链已经排空，且终止数等于已接收数。这里假设执行中的任务能完成计算，且交接与计数变化原子发生。它不保证实际处理器返回、调度公平或应用无死锁。
- **请求轨迹**　`Translation.Path.emitted` 把预算、运行关系和轨迹检查传递到实际观察的内核接线上。`Trace.Valid.agree` 允许不同请求交错，要求同一请求的各段值及终止结果精确匹配。`task test:semantics` 检查真实样本，不量化所有可能的运行时交错。
- **语言后端**　`LangBackend.wrap_sound_and_complete` 由解码、内核执行和重新编码推导，依赖编解码往返律。`polyglot_semantic_preservation` 要求两个编解码器互相读懂对方产生的字节，允许双方写出不同的合法编码。`task test:wire` 对实际 Go、Protobuf-ES 编码、解码和错误输入作有限检验。

## 对照与反例

`SfCore/Examples.lean` 随构建检查正反例。三段流水线在途任务上限为 119，单件从首段队列出发恰可在 6 个正常步骤内排空。同步秩合法的系统仍可能在队列已满且内核不接收时停滞。异步回显可以排空全部队列且产生与串行交互不同的顺序。两个各自无损的编解码器也可能互不兼容。

`SfCore/Universality.lean` 验证双计数器程序有限步模拟、串行交互轨迹嵌入、分布式收发与内部步的有限轨迹对应。程序、转移关系和业务内核由模型参数给出。覆盖这些模型不代表已经证明任意应用都能自动生成。
