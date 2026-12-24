# 贡献指南

欢迎提交缺陷、文档改进、最小复现和设计实验。讨论请遵守[行为准则](CODE_OF_CONDUCT.md)，漏洞请按[安全政策](SECURITY.md)私下报告。

## 搭建环境

按 [README](README.md#快速体验) 安装依赖。仓库测试还会调用 pnpm 和 `protoc`。运行流式测试需要 `protoc-gen-go`、`protoc-gen-go-grpc` 和 `protoc-gen-go-http`。缺少相关程序时，流式测试会跳过，请查看详细输出。

从最新的 `main` 创建主题分支。先写出可复现问题的最小契约或失败测试，再提交修复。涉及生成行为的改动请阅读[架构和生成边界](docs/architecture.md)。

## 本地检查

在仓库根目录执行与改动相关的命令。首次执行前确保 Go 二进制目录在 PATH 中。

```sh
go test -v ./internal/codegen -run TestStreamContracts -count=1
task verify:all
(cd examples/wiki && task verify)
git diff --check
git diff --cached --check
```

协同编辑改动可在生成 Wiki 后运行 `go -C examples/wiki/out/wiki test -race ./integration -run TestLiveDocument`。竞态检测需要受支持的平台和 C 编译器。

## 提交前

- 新功能应有最小示例、回归测试和文档。生成器改动需验证空目录生成、重复生成以及修改过的业务实现。
- 不复用已发布的 Protobuf 字段号。删除字段应保留名称和编号。数据库变更追加迁移，提交对应的 Atlas 校验文件。
- 手写 Go 代码使用 `gofmt`。避免提交本地数据库、密钥、依赖目录和可重建的输出。示例新增业务文件应在该示例的 `.gitignore` 内逐项放行。
- 使用 AI 时，请亲自检查生成的代码和依赖，尤其是授权、并发与数据删除路径。不要把私密数据写入提示、测试样本或日志。

## Pull Request

一个 PR 聚焦一个问题。写明预期行为、实际变化、测试结果，以及兼容性和迁移影响。界面改动请附脱敏截图或复现步骤。未执行的验证请明确标注。提交前确认你有权按本仓库的 [MIT 许可证](LICENSE) 提供这些内容。
