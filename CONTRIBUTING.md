# 贡献指南

欢迎提交缺陷、文档改进、最小复现和设计实验。讨论请遵守[行为准则](CODE_OF_CONDUCT.md)，漏洞请按[安全政策](SECURITY.md)私下报告。

## 搭建环境

按 [README](README.md#快速体验) 安装依赖。仓库测试还会调用 pnpm、`protoc` 和 [Elan](https://github.com/leanprover/elan)。[形式化工程](formal/lean/README.md)固定 Lean 4.37.1。运行流式测试需要 `protoc-gen-go`、`protoc-gen-go-grpc` 和 `protoc-gen-go-http`。缺少相关程序时，流式测试会跳过，请查看详细输出。

从最新的 `main` 创建主题分支。先写出可复现问题的最小契约或失败测试，再提交修复。涉及生成行为的改动请阅读[架构和生成边界](docs/architecture.md)。

## 修改模型

框架的协议源和测试契约都在 [proto](proto/)，框架生成的 Go 绑定位于 [gen/go](gen/go/)。示例是独立应用，使用各自的 `proto/`。修改框架协议后运行 `task proto:generate`，再用 `task proto:check` 检查 Buf 和生成结果。禁止手改 `*.pb.go`。

改动图结构、输入选择、并发或投影时，加入一个会被拒绝的反例和一个可执行的正例。`task test:formal` 重放证明，`task test:models` 检查四个应用的访问策略并验证其模型。明确写出 Lean 的前提与独立工程测试覆盖的部分。

## 本地检查

在仓库根目录执行与改动相关的命令。首次执行前确保 Go 二进制目录在 PATH 中。

```sh
go test -v ./internal/codegen -run TestStreamContracts -count=1
task verify:all
(cd examples/wiki && task verify)
task test:browser
git diff --check
git diff --cached --check
```

协同编辑改动可在生成 Wiki 后运行 `go -C examples/wiki/out/wiki test -race ./integration -run TestLiveDocument`。竞态检测需要受支持的平台和 C 编译器。

改动流水线时，先用 `task test:capacity` 对照 Lean 证明检验两端的准入上界和排空，再用 `task test:pipeline` 对同一份契约运行 Go 和 Node 的背压、取消与图像计算测试。再用 `PIPELINE_PASSES=0 task test:pipeline` 观察轻量任务的调度成本。比较时应保持计算并行度和工作量一致。见[负载说明](tests/pipeline/README.md)。

网页改动请覆盖 Go 与 Node 两套服务。已有 Chrome 时将 `CHROME_PATH` 设置为可执行文件的绝对路径，否则 `task test:browser` 会安装 Playwright Chromium。压测使用 `task bench:web`，记录运行环境和错误率。详见[浏览器验收说明](tests/web/README.md)。

## 提交前

- 新功能应有最小示例、回归测试和文档。生成器改动需验证空目录生成、重复生成以及修改过的业务实现。
- 不复用已发布的 Protobuf 字段号。删除字段应保留名称和编号。数据库变更追加迁移，提交对应的 Atlas 校验文件。
- 手写 Go 代码使用 `gofmt`。避免提交本地数据库、密钥、依赖目录和可重建的输出。示例新增业务文件应在该示例的 `.gitignore` 内逐项放行。
- 使用 AI 时，请亲自检查生成的代码和依赖，尤其是授权、并发与数据删除路径。不要把私密数据写入提示、测试样本或日志。

## Pull Request

一个 PR 聚焦一个问题。写明预期行为、实际变化、测试结果，以及兼容性和迁移影响。界面改动请附脱敏截图或复现步骤。未执行的验证请明确标注。提交前确认你有权按本仓库的 [MIT 许可证](LICENSE) 提供这些内容。
