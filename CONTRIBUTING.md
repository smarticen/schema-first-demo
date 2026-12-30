# 贡献指南

欢迎提交缺陷、文档改进、最小复现和设计实验。讨论请遵守[行为准则](CODE_OF_CONDUCT.md)，漏洞请按[安全政策](SECURITY.md)私下报告。

## 搭建环境

按 [README](README.md#快速体验) 安装依赖。维护脚手架时，框架测试还会调用 pnpm、`protoc` 和 [Elan](https://github.com/leanprover/elan)。[形式化工程](formal/lean/README.md)固定 Lean 4.37.1。运行流式测试需要 `protoc-gen-go`、`protoc-gen-go-grpc` 和 `protoc-gen-go-http`。缺少相关程序时，流式测试会跳过，请查看详细输出。

从最新的 `main` 创建主题分支。先写出可复现问题的最小契约或失败测试，再提交修复。涉及生成行为的改动请阅读[架构和生成边界](docs/architecture.md)。

## 修改模型

框架的协议源和测试契约都在 [proto](proto/)，框架生成的 Go 绑定位于 [gen/go](gen/go/)。示例是独立应用，使用各自的 `proto/`。修改框架协议后运行 `task proto:generate`，再用 `task proto:check` 检查 Buf 和生成结果。禁止手改 `*.pb.go`。

改动图结构、输入选择、并发或投影时，加入一个会被拒绝的反例和一个可执行的正例。`task test:formal` 重放框架证明，`task test:models` 单独运行框架的模型、语义与证明生成测试。这些用例使用框架自己的测试契约。明确写出 Lean 的前提与独立工程测试覆盖的部分。

## 本地检查

推送或创建 PR 前，在待发布提交的干净工作区根目录运行 `task verify:all`。本地检查共用十分钟预算。命令会在 590 秒时要求检查进程退出，5 秒后强制结束仍在运行的进程。超时、工具缺失和执行失败均返回非零状态。修改内容后重新运行，核对提交 SHA、耗时和检查范围。

```sh
task verify:all
git diff --exit-code HEAD
```

本地需要 GNU `timeout`、Go、Node.js、npm、Task、Buf、protoc 和生成工具链。首次从空目录运行需要安装依赖和生成代码，也计入时间预算。可在开发前运行 `task doctor` 检查工具。安装依赖和预热缓存所需的时间取决于机器和网络。

- `task check:framework` 检查 Go 模块、协议、Go vet、架构、代码生成、模型投影、迁移规划、质量工具和 CLI 边界。
- `task verify` 依次检查 Todo 和 Wiki，也可以在单个示例目录直接执行。契约或依赖变更时重新生成。执行严格授权检查、前端类型检查和构建、已有的前端单元测试、生成模块测试和业务包测试。Wiki 另检查文档以及注册、访问隔离、检索、蓝图和协同隔离五项集成场景。
- `task verify:all` 并行运行前两项，运行 golangci-lint 并检查 Git 差异格式。它是本地验收口径，不能据此声称所有专项回归均已通过。

## CI 与专项回归

[应用 CI](.github/workflows/applications.yml) 调用 `task verify:ci`，对每个示例运行一次 `sf verify --strict-tools --strict-auth`，包含完整生成、严格质量检查、应用集成测试和服务端编译。框架中的示例对照测试只生成隔离副本并检查生成结果与失败路径。

[框架工作流](.github/workflows/ci.yml) 和应用工作流还提供手动入口。按变更范围选择专项检查，无需在每次本地提交前重复运行。

| 变更范围 | 专项检查 |
| --- | --- |
| 数据库生成与迁移 | 准备 Docker、Atlas 和 sqlc，运行 `SF_TEST_SERVER_SCHEMA=1 task test:framework`，在临时 PostgreSQL 和 MySQL 实例回放 |
| 框架模型与跨语言一致性 | 框架维护者运行 `task test:models`、`task test:formal`、`task test:polyglot`、`task test:wire`、`task test:semantics` |
| 流水线与容量 | `task test:capacity` 和 `task test:pipeline`，可用 `PIPELINE_PASSES=0 task test:pipeline` 检查调度成本 |
| Wiki 协同与交互 | 在 `examples/wiki` 中运行 `task test:browser`，或在生成后运行 `go -C src test -race ./integration -run TestLiveDocument` |

## 提交前

- 新功能应有最小示例、回归测试和文档。生成器改动需验证空目录生成、重复生成以及修改过的业务实现。
- 不复用已发布的 Protobuf 字段号。删除字段应保留名称和编号。数据库变更追加迁移，提交对应的 Atlas 校验文件。
- [Todo](examples/todo/src/) 和 [Wiki](examples/wiki/src/) 的 Go 业务与测试在 `src/`，页面在 `src/web/`。提交前运行 `gofmt`。不要手改 `out/<应用名>/` 或提交生成目录、本地数据库、密钥和依赖目录。
- 使用 AI 时，请亲自检查生成的代码和依赖，尤其是授权、并发与数据删除路径。不要把私密数据写入提示、测试样本或日志。

## Pull Request

一个 PR 聚焦一个问题。写明预期行为、实际变化、已验证的提交、执行的命令和结果，以及兼容性和迁移影响。界面改动请附脱敏截图或复现步骤。提交前确认你有权按本仓库的 [MIT 许可证](LICENSE) 提供这些内容。
