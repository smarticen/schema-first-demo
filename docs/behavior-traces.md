# 业务轨迹与 Lean 模型

这份协议供框架维护者检查行为模型使用。运行 `task test:models` 可检查[轨迹解析和拒绝用例](../internal/modelproof/traces_test.go)。`task test:formal` 从框架的[作业契约](../proto/testdata/behavior/v1/behavior.proto)、[程序](../formal/lean/tests/Job.lean)和[固定轨迹](../formal/lean/tests/job-traces.json)独立重放证明。Todo 与 Wiki 的 `task verify` 不采集或导出轨迹。

## 独立重放

按[作业模型的独立重放](../formal/lean/README.md#作业模型的独立重放)从原始描述符生成证书，再用同一份轨迹复核。作业样本覆盖重试后成功与取消两条路径。它们只用于检验框架，不代表任何线上操作已实际发生。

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

## 测试工程与程序证明

复核另一份测试输入时，先从请求确定动作，再用调用结果、提交记录等独立输出确定目标状态。只按契约枚举期望路径无法检验真实执行。轨迹可以由任意语言生成。

下面假设当前目录是可信的框架测试模型，`$project` 指向已构建的对应工程，`run.json` 是预先准备的轨迹。第一条命令检查轨迹和生成产物，第二条再检查程序精化。

```sh
sf prove --generated "$project" --require-behavior --traces run.json
sf prove --generated "$project" --require-behavior --traces run.json --refinement proofs/Program.lean
```

`--generated` 会运行工程的初始化代码。**只对可信 Lean 文件使用 `--refinement`**。路径相对调用目录解析。复核时需要同样的选项和实现文件。

| 输入 | Lean 给出的结论 |
| --- | --- |
| 轨迹 | 对每个声明的服务，整条记录都是对应抽象状态机从初态开始的执行，观测转移集合等于声明集合 |
| 程序精化 | 给定程序的每一步都投影到合法转移，每条声明转移都有从程序初态可达的见证 |
| 两者同时提供 | 还需证明每条抽象选择在每个对应的具体状态上都能实现。由此推出每条样本存在一条连续的具体程序执行，逐步投影得到相同的源状态、事件和目标状态 |

联合验证时，项目为每张图提供 `Refinements.«服务全名»` 和 `Replays.«服务全名»`。后者类型为 `SfCore.BehaviorTrace.Lifts Refinements.«服务全名»`。可用 `BehaviorTrace.ofLifts` 从逐步映射、契约有效性及反向证明构造实现。若隐藏状态会禁止某些抽象选择，则不能假定这个条件成立。可分别检查精化与轨迹，或调整状态划分。[反例](../formal/lean/tests/BehaviorTrace.lean)展示了只允许一次动作的程序为何不能重放同一动作两次。

`--evidence-out` 保存原始 `behavior-traces.json`。Lean 独立解析该文件并比对证书中的有序记录，`--check-evidence` 还会比对原始字节。在可信的证据包里运行 `sh replay.sh` 即可从源码重放。证明覆盖观测序列与给定程序模型的关系。采样器是否忠实、未记录的执行、隐藏字段是否相同，以及编译产物与 Lean 程序是否完全等价，仍需独立验证。

[Lean 理论](../formal/lean/SfCore/BehaviorTrace.lean) · [作业模型的独立重放](../formal/lean/README.md#作业模型的独立重放) · [精化与轨迹反例](../internal/modelproof/refinement_test.go)

需要检查采样之外的输入时可[验证生产决策函数](behavior-decisions.md)，独立运行或与轨迹一起验证。
