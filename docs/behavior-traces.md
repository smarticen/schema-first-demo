# 业务轨迹与 Lean 模型

应用决定哪些业务事实可观测，例如事务已经提交、外部调用已经返回、队列消息已处理。框架只读取服务全名、实例标识和按顺序记录的状态变化。任何语言都可以产生相同的 JSON。应用无需依赖 `sf` 运行时。

## 从测试采集

在项目目录执行下列命令。第一步要求所有输入 Cell 声明行为，并用本次应用测试的输出验证这些行为。第二步从头构建并采样，与保存的证据包逐字节比对。导出路径必须是新目录。

```sh
work=$(mktemp -d)
sf verify --require-behavior --require-traces --evidence-out "$work/observed"
sf verify --require-behavior --require-traces --check-evidence "$work/observed"
```

`--require-traces` 启用 Lean 检查。每次验收都生成独立的临时文件路径，通过环境变量 `SF_BEHAVIOR_TRACES` 传给应用测试。Go 和 fullstack 目标在业务模块运行 `go test -count=1 -v ./...`，避免命中测试缓存。业务与生成代码同模块时就在该模块采集。TypeScript 后端通过项目的 `npm test` 采集。一次验收由应用指定一个写入者，多个测试的记录应先汇总再写入。缺文件、空文件、符号链接或无有效执行都会使验收失败。

应用可在集成测试或现有观测工具中完成投影。根据请求辨认动作，从调用结果、数据库提交记录或其他独立输出确定目标状态。不要从契约枚举期望路径充当观测。测试应先核实操作与业务数据，再生成记录。失败、重试、取消等结果是否可观察由应用声明。

## 轨迹文件

文件使用 UTF-8，顶层是数组。下例展示一个作业失败后重试成功的过程。完整的[测试输入](../formal/lean/tests/job-traces.json)还含另一条取消轨迹，覆盖[作业声明](../proto/testdata/behavior/v1/behavior.proto)的所有分支。

```json
[
  {
    "service": "behavior.v1.JobService",
    "id": "retry-success",
    "steps": [
      {"source": "queued", "event": "start", "target": "running"},
      {"source": "running", "event": "attempt", "target": "queued"},
      {"source": "queued", "event": "start", "target": "running"},
      {"source": "running", "event": "attempt", "target": "done"}
    ]
  }
]
```

- `service` 是 Protobuf 服务全名。每个 `(service, id)` 对应一个从初始状态出发的实例。标识不得为空或带首尾空白。相同标识可用于不同服务，检查器不会据此推断跨服务因果。
- `steps` 至少含一步。第一步的源状态必须是初态，后续源状态必须等于上一步的目标。每一步的三个字段共同匹配声明。允许循环、同一事件的不同结果，以及停在非终态的有限前缀。
- 对象字段区分大小写，必须齐全、唯一且无额外字段。所有已声明的图都要有样本，全部声明转移都要被观察到。只有初始终态且无边的模型可以单独验证模型和精化，无法提供非空执行样本。
- 记录会进入证书和证据包。使用稳定的测试标识，避免真实主键、身份凭证、正文、时间戳和其他敏感数据。重新比对证据时，顺序和编码也要一致。

## 外部采样和程序证明

如已有外部采样器，直接提供文件即可。输入作为数据读取。框架不自动执行项目里发现的脚本或证明。

```sh
sf prove --require-behavior --traces run.json
sf prove --require-behavior --traces run.json --refinement proofs/Program.lean
```

`sf verify` 也可将 `--require-traces` 与 `--refinement proofs/Program.lean` 联用。**只对可信 Lean 文件使用 `--refinement`**。路径相对调用目录解析。复核时需要同样的选项和实现文件。

| 输入 | Lean 给出的结论 |
| --- | --- |
| 轨迹 | 对每个声明的服务，整条记录都是对应抽象状态机从初态开始的执行，观测转移集合等于声明集合 |
| 程序精化 | 给定程序的每一步都投影到合法转移，每条声明转移都有从程序初态可达的见证 |
| 两者同时提供 | 还需证明每条抽象选择在每个对应的具体状态上都能实现。由此推出每条样本存在一条连续的具体程序执行，逐步投影得到相同的源状态、事件和目标状态 |

联合验证时，项目为每张图提供 `Refinements.«服务全名»` 和 `Replays.«服务全名»`。后者类型为 `SfCore.BehaviorTrace.Lifts Refinements.«服务全名»`。可用 `BehaviorTrace.ofLifts` 从逐步映射、契约有效性及反向证明构造实现。若隐藏状态会禁止某些抽象选择，则不能假定这个条件成立。可分别检查精化与轨迹，或调整状态划分。[反例](../formal/lean/tests/BehaviorTrace.lean)展示了只允许一次动作的程序为何不能重放同一动作两次。

`--evidence-out` 保存原始 `behavior-traces.json`。Lean 独立解析该文件并比对证书中的有序记录，`--check-evidence` 还会比对原始字节。在可信的证据包里运行 `sh replay.sh` 即可从源码重放。证明覆盖观测序列与给定程序模型的关系。采样器是否忠实、未记录的执行、隐藏字段是否相同，以及编译产物与 Lean 程序是否完全等价，仍需独立验证。

[Lean 理论](../formal/lean/SfCore/BehaviorTrace.lean) · [接入步骤](../formal/lean/README.md#验证应用) · [Todo 示例](../examples/todo/README.md#行为契约) · [Wiki 示例](../examples/wiki/README.md#业务轨迹与-lean-证明)

需要检查采样之外的输入时可[验证生产决策函数](behavior-decisions.md)，独立运行或与轨迹一起验证。
