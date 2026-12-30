# 验证生产代码中的业务决策

业务测试可以证明某次调用走过一条路径。如果要检查某个函数对所有输入的返回值，框架维护者可用 `sf prove --decisions DIR`。项目把无副作用的决策与 I/O 分开，按服务声明调用点，独立给出业务规格。脚手架负责提取函数、检查绑定，交给 Lean 验证。

## 框架回归

在仓库根目录运行 `task test:models`。[作业决策测试](../internal/modelproof/decisions_test.go)在临时 Go 模块中创建 `worker/run.go`，由源码适配器提取函数和调用点。[证书测试](../internal/modelproof/certificate_test.go)使用[作业契约](../proto/testdata/behavior/v1/behavior.proto)与[程序证明](../formal/lean/tests/Job.lean)，核对独立规格、一致性证明和反例。示例应用的质量验收不依赖这些材料。

## 用独立测试工程复核

在包含 Go 源码、已生成依赖、决策清单、独立规格和[程序精化证明](../formal/lean/README.md#接入项目的程序证明)的框架测试工程中，可以用以下命令检查提取结果。只使用可信的工程和 Lean 源码。第一条验证命令写入新目录，第二条重新提取并核对已保存的材料。

```sh
work=$(mktemp -d)
sf prove --require-behavior --refinement proofs/Program.lean --decisions proofs \
  --evidence-out "$work/checked"
sf prove --require-behavior --refinement proofs/Program.lean --decisions proofs \
  --check-evidence "$work/checked"
```

若要联合检查[固定轨迹](behavior-traces.md)，请在两条命令中都加上 `--traces run.json`。

当前源代码适配器支持单个 Go 业务模块，包括 fullstack 项目中的 Go 服务端。目录取自项目配置，验证时沿用构建的 Go 工作区与依赖替换。纯描述符没有项目源码，`--peer` 涉及两个后端，这两种模式暂不接受该参数。其他后端可继续使用[语言无关的轨迹协议](behavior-traces.md)。

## 绑定生产调用

以下为作业调度的例子。业务模块的 `worker/run.go` 含有以下代码。

```go
package worker

func start(cancel bool) bool { return !cancel }

func dispatch(cancel bool) int {
    if start(cancel) {
        return 1
    }
    return 0
}
```

在 `proofs/decisions.json` 中列出当前包的决策。每个已声明行为的 Cell 至少绑定一个函数。可给同一服务绑定多个函数，函数名必须唯一。`--require-behavior` 还要求所有输入 Cell 都声明行为。

```json
{
  "package": "worker",
  "bindings": [
    {
      "service": "behavior.v1.JobService",
      "function": "start",
      "caller": "dispatch",
      "use": "start(cancel)"
    }
  ]
}
```

- `package` 相对于业务模块根目录。Go 适配器按构建条件加载非测试文件，检查类型和真实符号，拒绝同名遮蔽和仅在测试中出现的绑定。
- `caller` 可以是包内函数或 `类型.方法`。指针接收者省略星号。`use` 是按 gofmt 排版的完整条件、赋值语句或返回语句。条件省略 `if` 与大括号，保留取反符号和实参。
- 指定调用者中必须恰有一个直接调用。适配器检查 Go SSA 的局部控制流和结果使用。传入其他函数的内联闭包也可以检查。调用者实际何时执行、闭包是否被调用、参数来自哪里以及调用后的副作用仍需独立验证。
- `sf prove --check-evidence DIR` 重新提取并比较绑定、所选函数及调用方的完整文件、规则和一致性证明。

## 可提取的函数

只接收包级非泛型函数，至少一个具名参数，一个未命名返回值。函数体由 `return expr` 和带返回值的 `if` 分支组成。末尾必须返回，分支不带初始化语句和 `else`。支持括号、字面量、参数、布尔运算、比较、两个参数的内建 `min` 及下表列出的运算。超出子集会报错，不会自动改成只检查轨迹。

| Go 类型 | Lean 类型 | 范围 |
| --- | --- | --- |
| `bool` | `Bool` | 否定、与、或及相等性 |
| `string` | `String` | 有效 UTF-8，精确比较相等或不等 |
| `int`、`int32`、`int64` | `Int` | 只比较和选取，禁止可能溢出的有符号算术 |
| `uint64` | `UInt64` | 比较、选取和回绕加法 |

多个参数按声明顺序组成右结合的积类型。适配器将实际函数体翻译为 `BusinessCode.函数名`。Go 包加载、类型检查、SSA 和受限表达式翻译属于可信边界。Lean 检查翻译结果，不独立解析 Go。

## 独立规格与证明

1. `Rules.lean` 导入 `Implementation`。每个 `Rules.函数名` 都是绑定到目标服务 `Refinements.«服务全名»` 的 [Decision.Model](../formal/lean/SfCore/Decision.lean)。`expected` 定义预期结果，`Context` 描述外部条件，`input` 提取决策参数，`effect` 给出结果对应的源状态、动作和目标状态。未观测的结果使用 `none`。项目证明每个可观测结果都是程序的一步，并给出至少一个实际可构造的转移，防止所有分支都返回 `none`。
2. 工具先在干净目录编译规格和类型检查模块，再编译提取的 `Code.lean`。规格无法直接引用被比较的函数。
3. `Decisions.lean` 导入 `Rules` 和 `Code`。每个 `Agreement.函数名` 必须证明 `∀ x, BusinessCode.函数名 x = Rules.函数名.expected x`，包括被拒绝和未观测的输入。检查器还会证明该决策在应用所定义的上下文中的每个建模步骤都符合程序，任意有限连续执行都能投影到 Protobuf 行为图。
4. 导出的 `business-source.json` 含适配器名称、翻译结果及以 Base64 保存的原始清单和业务文件。请按源码权限保存。重放脚本会核对快照字节并重新编译证明。复核真实工作树应使用相同参数加 `--check-evidence` 重新提取。

这些结论取决于业务规格及上下文对外部效果的解释。它们覆盖绑定函数的全部建模输入，不推断未绑定的处理器、数据库事务、网络、调度或编译后机器码的正确性。

[绑定测试](../internal/conformance/gosource/extract_test.go)覆盖生产调用点与声明不符的情形。[作业回归](../internal/modelproof/decisions_test.go)会反转生产函数、篡改快照、弱化定理并检查拒绝原因。
