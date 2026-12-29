# SF-Core 形式化模型

## 复现

安装 Elan 后，从仓库根目录运行以下命令。`lean-toolchain` 固定 Lean 4.37.1，项目只依赖 Lean 随附的库。

```sh
cd formal/lean
lake build
```

默认目标 `SfCore.lean` 引入所有证明和反例，最后执行 `#audit_sfcore`。它检查已加载的 `SfCore` 模块及当前模块中每条声明的传递公理依赖，包括私有声明。只接受 `propext`、`Classical.choice` 和 `Quot.sound`。占位证明、项目自定义公理以及超出名单的计算公理都会使构建失败。日志中的计数包含 Lean 自动生成的辅助声明。

从仓库根目录运行 `task test:formal` 可完成独立重放。[脚本](../replay.sh) 先用 `sf prove` 验证[流水线](../../proto/testdata/pipeline/v1/pipeline.proto)和[行为契约](../../proto/testdata/behavior/v1/behavior.proto)，再由 [LeanExport](../Export.lean) 导出所有项目定理和传递依赖。回读时比对声明的归属、类型和证明体，要求模型、端口、路由、字段、方法和每条指定的应用定理均在导出中。`task test:semantics` 还要求导出真实的 Go、Node 观测值以及 `Observed` 中对应的行为定理。`task test:polyglot` 在 `--paired` 模式下重放临时测试项目的两份完整证书与全部联合定理。最后使用固定工具链内的 `leanchecker`、`leanchecker-paranoid`、`lean4lean`、`nanoda_bin`、`con-leche` 与 `con-ron` 检查同一份导出。脚本在本机直接运行这些程序，不需要在生成的应用中安装 Lean。

## 表达能力与应用证明

[Software.lean](SfCore/Software.lean) 对任意 `LTS S E` 构造一个可观察的 SF-Core 单元。动作可以记录输入、输出、内部动作、异常和调度选择。一步先把动作写入容量为 1 的阻塞队列，随后由外部观察。队列满时不能连续提交两次。对任意部署参数，`idle_step` 和 `pending_step` 分别穷尽两种阶段能发生的步骤。

- `bisimilar` 证明把这两个步骤合为一个动作后，观察系统与源系统强双模拟。
- `invert` 将每条有限执行分解为完整运行，或完整运行后多一次尚未观察的提交。`exact_run` 给出队列排空时可见轨迹与最终状态的双向对应。
- `infinite_run` 给出无限运行的逐步对应。`realize_infinite` 展开源运行，`invert_infinite` 从任意连续的底层执行恢复源状态和事件，不预设步序分组，也不要求程序终止。
- [Behavior.lean](SfCore/Behavior.lean) 将有限声明解释为 LTS。`Refinement` 要求应用给出状态和事件映射，证明初值对应且每个具体步骤都映射到声明的边。由此推出有限与无限运行的映射、可达状态不变量，以及已映射到终态的具体状态没有出边。[重试测试](tests/Behavior.lean) 允许无限次重试。

[作业证明](tests/Job.lean) 直接导入 `sf prove` 生成的 `Application`，从 `behaviorsChecked` 提取[作业契约](../../proto/testdata/behavior/v1/behavior.proto)的合法性。具体程序的状态另存失败次数，成功与重试都投影为 `attempt`。Lean 对开始、取消、重试、成功四类步骤分别检查映射，据此证明所有有限执行均符合原始声明。运行 `task test:formal` 可一并检查该示例。

这里的通用性以给定状态和转移关系为前提。输入由动作记录，证明没有建立外部调用者可以任意时刻注入请求的性质。Lean 可以表达无限状态，Protobuf 的 `behavior` 只列出有限控制状态。框架不会从任意程序自动推导正确的抽象映射或判定其终止。

## 验证应用

[生产决策验证](../../docs/behavior-decisions.md)使用 `--decisions DIR` 和 `--refinement FILE`。在规则模块独立编译后，检查器要求所提取函数与规格在所有输入上相等。[Decision.Model.sound](SfCore/Decision.lean) 将该结论传递到程序步骤和任意有限连续执行。

在仓库根目录运行以下命令。第一步把 [Todo 的 Lean 程序](../../examples/todo/proofs/Todo.lean)和两张行为图一起验证。第二步从源输入重新构建证书，与已保存的证书和证据包逐字节比对。

```sh
proof_dir=$(mktemp -d)
sf prove --dir examples/todo --require-behavior --refinement examples/todo/proofs/Todo.lean \
  --out "$proof_dir/Application.lean" --evidence-out "$proof_dir/model"
sf prove --dir examples/todo --require-behavior --refinement examples/todo/proofs/Todo.lean \
  --check "$proof_dir/Application.lean" --check-evidence "$proof_dir/model"
```

`--refinement FILE` **会编译并执行指定的 Lean 源码**。请只使用可信文件。相对路径从调用目录解析。工具只接收一个实现文件，不会自动加载项目中的其他证明。`--check` 和 `--check-evidence` 只读取保存的内容。证书记录实现文件和检查模块的 SHA-256，单独编译 `Application.lean` 只验证模型部分。要独立重放精化证明，请保留完整证据包。

也可以在同一次验收中生成、测试和构建 Todo，检查 Go 注册和浏览器 SDK。第二条命令重新构建并采样，比对第一次导出的证据包。最后一行只在新目录中重放可信导出，无需重新运行应用。

```sh
sf verify --dir examples/todo --require-behavior --require-traces --refinement examples/todo/proofs/Todo.lean \
  --evidence-out "$proof_dir/verified"
sf verify --dir examples/todo --require-behavior --require-traces --refinement examples/todo/proofs/Todo.lean \
  --check-evidence "$proof_dir/verified"
sh "$proof_dir/verified/replay.sh"
```

`sf prove --generated` 可检查已构建且带有项目配置的完整应用。Todo 的业务与生成模块分离，请使用上面的 `sf verify` 保留验证所需的配置和业务绑定。审计实例由应用自行接线，`--require-bindings` 会报告它缺少生成的绑定。

### 接入项目的程序证明

1. 在实现文件中写 `import Application`。用 `Behavior.named Application.behaviors "behavior.v1.JobService" (by decide +kernel)` 按服务全名选取契约，参见[作业的完整实现](tests/Job.lean)。
2. 定义状态、动作和 `LTS`。给出 `Behavior.Refinement`，证明初始状态对应，再证明每个程序步骤都对应声明中的一条边。
3. 为每条声明的边提供从程序初值出发的具体路径和最后一步。可以列出 `Behavior.Witness`，用 `Witness.covers` 证明覆盖。具体状态和动作无需支持可判定相等。
4. 为每张图定义 `Refinements.«服务全名»`，类型为 `Behavior.Implementation` 应用于选中的契约。例如作业的注册如下。

```lean
def Refinements.«behavior.v1.JobService» : SfCore.Behavior.Implementation Job.contract where
  State := Job.State
  Action := Job.Action
  program := Job.program
  projection := Job.implementation
  covers := SfCore.Behavior.Witness.covers Job.implementation Job.witnesses (by decide +kernel)
```

[检查模块](../../internal/modelproof/refinement.lean.tmpl)从同一次描述符投影确定服务名单，逐项检查类型和 `Implementation.Conforms`。所有可达状态和转移的投影集合与契约相等，具体有限执行均投影为合法执行，终态没有下一步。不同边的见证可能来自不同历史，不能据此推断每条抽象路径都能完整执行。Go 的 SQLite 与审计[集成测试](../../examples/todo/src/internal/behavior/behavior_test.go)独立检查选定的运行样本。证明没有建立 Lean 程序与编译后二进制的全轨迹等价性。

`--refinement` 要求至少一张图，已声明的图必须全部验证。加上 `--require-behavior` 才会要求每个输入 Cell 都有图，包括分配给其他语言的 Cell。缺少行为的 Cell 计入总数。`--require-bindings` 和 `--require-pipeline` 独立检查接线与流水线。

### 从业务测试到程序执行

`sf verify --require-traces` 为应用测试分配新的 `SF_BEHAVIOR_TRACES` 文件路径。也可通过 `sf prove --traces FILE` 读取任意语言产生的文件。详见[业务轨迹协议](../../docs/behavior-traces.md)。

[BehaviorTrace.lean](SfCore/BehaviorTrace.lean) 将每个服务的多个实例分别与同一份描述符关联。`BusinessTraces.safe` 保证按序连通、从初态出发、每步合法且覆盖全部声明边。与 `--refinement` 同时使用时，应用还需提供 `Replays.«服务全名»`，证明 `BehaviorTrace.Lifts`。对于同一抽象状态的任一具体表示，每条允许的边都有具体后继。检查器据此生成 `RefinementCheck.replayed0` 等定理，证明每条样本都能沿同一串具体状态执行。参考[作业证明](tests/Job.lean)、[完整输入](tests/job-traces.json)和[反例](tests/BehaviorTrace.lean)。

### 其他输入与检查

也可以传入带传递依赖的 `--descriptor-set`，并按需指定 `--file-to-generate` 和 `--target`。需要可执行的本地线性链时，加 `--require-pipeline`。

[原始选项](../../internal/semantics/)、[中间模型](../../internal/archir/)和[已生成应用的探针](../../internal/conformance/)分别提供数据。每份证书保留服务全名、端口、消息定义、RPC 策略和绑定。`decide +kernel` 负责有限检查，[第二个模块](../../internal/modelproof/obligations.lean.tmpl)独立导入生成的 `Application`，逐项核对具体数据和定理类型。只检查基础库、应用定理缺失或换成更弱命题都会失败。证书头包含描述符、内置源码和模板摘要，记录入口、后端和观测范围。

`sf prove --generated <主应用> --peer <另一应用>` 从同一个描述符快照生成[联合证书](../../internal/modelproof/paired.lean.tmpl)。`Comparison.occupied` 要求实际接线非空。`Comparison.admission` 从两端各自的准入定理推导实测记录一致。[联合检查模块](../../internal/modelproof/paired_obligations.lean.tmpl)还会独立检查两份应用的原始数据和具名定理类型。

[Roles.lean](SfCore/Roles.lean) 使用直接声明和父角色边核对授权闭包。[Deployment.lean](SfCore/Deployment.lean) 按部署单元检查节点、方法和通道归属。跨单元调用的出边和入边必须引用同一条边，且传输与声明的端口契约兼容。该模型证明独立于同服务双后端的 `--peer` 观测比较。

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
