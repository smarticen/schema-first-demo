# 贡献指南

欢迎提交缺陷、文档改进、最小复现和设计实验。讨论请遵守[行为准则](CODE_OF_CONDUCT.md)，漏洞请按[安全政策](SECURITY.md)私下报告。

## 搭建环境

按 [README](README.md#快速体验) 安装依赖。维护脚手架时，框架测试还会调用 pnpm、`protoc` 和 [Elan](https://github.com/leanprover/elan)。[形式化工程](formal/lean/README.md)固定 Lean 4.37.1。运行流式测试需要 `protoc-gen-go`、`protoc-gen-go-grpc` 和 `protoc-gen-go-http`。缺少相关程序时，流式测试会跳过，请查看详细输出。

从最新的 `main` 创建主题分支。先写出可复现问题的最小契约或失败测试，再提交修复。涉及生成行为的改动请阅读[架构和生成边界](docs/architecture.md)。

## 修改模型

框架的协议源和测试契约都在 [proto](proto/)，框架生成的 Go 绑定位于 [gen/go](gen/go/)。示例是独立应用，使用各自的 `proto/`。修改框架协议后运行 `task proto:generate`，再用 `task proto:check` 检查 Buf 和生成结果。禁止手改 `*.pb.go`。

改动图结构、输入选择、并发或投影时，加入一个会被拒绝的反例和一个可执行的正例。`task test:formal` 重放框架证明，`task test:models` 单独运行框架的模型、语义与证明生成测试。这些用例使用框架自己的测试契约。明确写出 Lean 的前提与独立工程测试覆盖的部分。

## 本地检查

本节针对脚手架仓库的发布。使用脚手架开发应用时，在应用目录运行 `sf verify --strict-tools`，或使用示例的 `task verify`，即可完成应用的生成、构建、测试和质量检查。框架级的交叉验证、独立重放和模型审计由仓库根任务负责。

每次推送（包括更新已有 PR）或创建 PR 前，必须确认同一版本已在本地通过全部质量检查和测试。开发时可以先跑定向测试，例如 `go test -v ./internal/codegen -run TestStreamContracts -count=1`。最终验收时，在待推送提交的干净工作区根目录按顺序执行以下命令，并核对日志中的失败、超时和跳过项。缺少工具或服务时先补齐，修复问题或改动内容后重新全量验证。未全部通过时停止推送和创建 PR，记录阻塞原因。

把 Go 二进制目录加入 `PATH`。按[应用 CI 配置](.github/workflows/applications.yml)安装 golangci-lint、gitleaks、ast-grep、deadcode 和 jscpd，参见[严格质量验收](docs/ecosystem.md#严格质量验收)。启动 Docker，准备好 Atlas 和 sqlc。`SF_TEST_SERVER_SCHEMA=1` 会启用使用临时 PostgreSQL 和 MySQL 实例的测试。

```sh
(
  set -e
  task doctor
  go vet ./...
  golangci-lint run ./...
  SF_TEST_SERVER_SCHEMA=1 task verify:all
  task test:formal
  task test:polyglot
  task test:wire
  task test:semantics
  task test:capacity
  task test:pipeline
  git diff --check
  git diff --cached --check
  git diff --exit-code HEAD
)
```

`task doctor` 只探测工具。核对每项启用的质量检查均实际执行且通过，包括项目另行配置的检查。`task verify:all` 先运行 `task check:framework`（包括模型测试），再运行 `task verify`。两个示例各执行一次应用验收，包含显式访问策略检查和严格质量检查。[应用 CI](.github/workflows/applications.yml) 独立运行 `task verify`，无需安装 Lean。只改 `examples/` 时不会触发框架工作流。框架的独立重放、跨语言互通和流水线检查使用单独的测试契约。对照 [CI 工作流](.github/workflows/ci.yml)和 [Taskfile](Taskfile.yml) 补齐新增检查。最后确认生成和测试没有改写已跟踪文件。

在较慢的共享主机上可设置 `SF_FRAMEWORK_TEST_TIMEOUT=4h`，单独延长 `test:framework` 中每个 Go 包的超时。默认值为 60 分钟。这个设置不影响测试选择、应用检查或各子进程的独立时限。

检查协同编辑时先运行 `task --dir examples/wiki generate`，再运行 `go -C examples/wiki/src test -race ./integration -run TestLiveDocument`。竞态检测需要受支持的平台和 C 编译器。

改动流水线时，另用 `PIPELINE_PASSES=0 task test:pipeline` 观察轻量任务的调度成本。比较时应保持计算并行度和工作量一致。见[负载说明](tests/pipeline/README.md)。

改动网页后，按[快速体验](README.md#快速体验)启动应用。Todo 检查任务的增删改和刷新，Wiki 检查注册、创建空间和空间切换。

## 提交前

- 新功能应有最小示例、回归测试和文档。生成器改动需验证空目录生成、重复生成以及修改过的业务实现。
- 不复用已发布的 Protobuf 字段号。删除字段应保留名称和编号。数据库变更追加迁移，提交对应的 Atlas 校验文件。
- [Todo](examples/todo/src/) 和 [Wiki](examples/wiki/src/) 的 Go 业务与测试在 `src/`，页面在 `src/web/`。提交前运行 `gofmt`。不要手改 `out/<应用名>/` 或提交生成目录、本地数据库、密钥和依赖目录。
- 使用 AI 时，请亲自检查生成的代码和依赖，尤其是授权、并发与数据删除路径。不要把私密数据写入提示、测试样本或日志。

## Pull Request

一个 PR 聚焦一个问题。写明预期行为、实际变化、已验证的提交、执行的命令和结果，以及兼容性和迁移影响。界面改动请附脱敏截图或复现步骤。提交前确认你有权按本仓库的 [MIT 许可证](LICENSE) 提供这些内容。
