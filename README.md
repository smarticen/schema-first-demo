# Schema-First CLI · sf

**这是一个探索性项目，研究如何在 Vibe Coding 时代编写出高质量的应用。**

当 AI 能在几分钟内写出一个接口，接下来的问题是，谁能发现它漏掉了空间权限？下次改动会不会覆盖已有业务？换一台电脑，能不能只靠仓库里的源码重新构建？

`sf` 是一个面向 Go 和 Kratos 的命令行工具，用两个可以运行的应用探索这些问题。开发者用 Protobuf 描述接口、权限和服务依赖，用 SQL 迁移定义数据库结构。工具生成重复的接入代码，开发者和 AI 在业务层实现规则，再用测试验证行为。

项目仍处于实验阶段。生成接口和模板可能变化，示例面向本地开发。欢迎提交能复现问题的最小用例，尤其是**代码成功生成、业务行为却出错**的情况。

[快速体验](#快速体验) · [使用指南](docs/guide.md) · [架构与生成边界](docs/architecture.md) · [贡献指南](CONTRIBUTING.md) · [常见问题](SUPPORT.md) · [安全报告](SECURITY.md)

## 快速体验

准备 Git、Go 1.26.11 或更高版本、[Task](https://taskfile.dev/)、Node.js 22.12+ 和 npm。将 Go 的二进制目录加入 `PATH`，默认是 `$(go env GOPATH)/bin`。完整文档构建还需 pnpm 10。工具版本见 [mise.toml](mise.toml)。

```sh
git clone https://github.com/smarticen/schema-first-demo.git
cd schema-first-demo
task install
sf tools install
sf doctor
cd examples/wiki
task dev
```

打开 [本地 Wiki](http://localhost:8000/)，注册后进入「自然观察手册」。点击正文旁的「原文」，再打开文档库原稿。复制协作链接，在同一账号的另一个窗口打开，试着同时编辑同一段文字。默认使用 SQLite，本地体验不需要 SMTP 或 AI 服务密钥。

第一次运行需要联网下载工具和依赖。已有工具会被复用。若旧版 HTTP 插件无法生成流式接口，请核对 [安装清单](internal/cli/tools.go) 中的版本。

| 示例 | 适合验证什么 | 启动目录 |
| --- | --- | --- |
| [Todo](examples/todo/README.md) | 从一个资源开始，观察 CRUD、参数校验与增量生成 | `examples/todo` |
| [Space Wiki](examples/wiki/README.md) | 账号和空间权限、文档溯源、蓝图、实时协同编辑 | `examples/wiki` |

两个示例都用 `task dev` 启动，默认占用相同端口。切换前按 Ctrl+C 停止当前服务。

## 怎样检验一次 AI 辅助改动

以 Wiki 的“只读成员不能写入”为例。一个容易漏掉的场景是，编辑者已经打开文档，管理员随后收回了编辑权限。

1. 从 [接口契约](examples/wiki/schema/api/wiki/v1/wiki.proto) 确认写入入口，包括已经建立的双向流。
2. 阅读 [协作业务逻辑](examples/wiki/out/wiki/internal/biz/stream.go)，明确什么时候重新检查成员角色。
3. 用 [双账号集成测试](examples/wiki/out/wiki/integration/live_test.go) 复现降权，再检查数据库没有收到越权写入。
4. 在 Wiki 目录运行 `task verify`，重新生成、编译并执行测试。检查 Git 差异，确认已有业务实现仍然保留。

## 技术选择

- **契约**由 [Protobuf 扩展](proto/sf/v1/options.proto) 描述。Buf 和 `protoc` 插件生成接口、错误、策略和拓扑。
- **校验**使用 [Protovalidate](https://protovalidate.com)（`buf.validate` 字段注解与 `buf.build/go/protovalidate`），规则写在 message 字段上，由生成的 `NewProtoValidator()` 在 HTTP/gRPC 入口统一执行；必填字段沿用 AIP `field_behavior`。
- **生成应用的运行时**使用 Kratos v3，支持 gRPC、HTTP、SSE 和 WebSocket。`sf` CLI 自身不依赖 Kratos 运行时，Kratos 插件由 `sf tools install` 本地安装并在生成时调用；生成的应用不依赖本仓库的运行时包。
- **持久化**使用 SQL、Atlas 和 sqlc。数据库变更通过版本化迁移审查。
- **生态优先**：已有成熟插件或库的能力直接复用，只有生态缺失的能力才自研，并按标准 `protoc` 插件协议实现；对照表见 [docs/ecosystem.md](docs/ecosystem.md)。
- **可复现性**通过重新生成、分层检查、编译和自动化测试验证。仍需人工审查权限、数据迁移和业务约束。

## 参与项目

从 [贡献指南](CONTRIBUTING.md) 开始。参与讨论请遵守 [行为准则](CODE_OF_CONDUCT.md)。功能建议和普通缺陷可提交到 [Issues](https://github.com/smarticen/schema-first-demo/issues)，安全问题请走 [私下报告流程](SECURITY.md)。

本项目使用 [MIT 许可证](LICENSE)。第三方依赖保留各自的许可证。
