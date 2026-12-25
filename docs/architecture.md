# 架构与生成边界

`sf` 在构建时读取项目配置、Protobuf 描述符和 SQL 迁移。生成的 Go 应用可以独立编译。运行时服务不需要调用 `sf`。

```mermaid
flowchart LR
  P[Proto 与 sf.v1 选项] --> B[Buf 与 protoc 插件]
  B --> A[API 与策略]
  B --> G[sf 生成器]
  C[应用绑定与模板] --> G
  M[SQL 迁移] --> D[Atlas 回放]
  D --> Q[sqlc]
  G --> L[服务适配与依赖注入]
  A --> W[独立应用]
  L --> W
  Q --> W
  H[手写业务与前端] --> W
```

## 修改应该放在哪里

| 变更 | 源文件 | 验证重点 |
| --- | --- | --- |
| 对外请求、响应、路由 | `schema/api/` | 字段号、兼容性、错误返回 |
| 表结构、索引 | `schema/sql/migrations/` | 新库回放、旧数据升级 |
| 通用生成规则 | [生成器](../internal/codegen/) 和 [模板](../templates/codegen/) | 其他应用能否复用、二次生成是否稳定 |
| 示例的业务规则 | 各示例已追踪的 `out/<应用>/internal/biz/` | 行为测试、权限边界 |
| Wiki 业务绑定 | [app.yaml](../examples/wiki/schema/bindings/app.yaml) | 应用入口、命名 SQL、作用域、定时任务 |
| 页面和交互 | 示例的 `web/` | 真实操作、失败与重连 |

## 校验与生态边界

请求进入 Kratos HTTP/gRPC 服务器后，`middleware/validate` 依次执行 `fieldbehavior.ValidateRequiredFields` 与 `NewProtoValidator()`（`buf.build/go/protovalidate`）。`internal/server/validator_gen.go` 由 `sf generate` 根据公开 RPC 的输入消息生成，启动时预编译 `buf.validate` 规则；字段约束与跨字段 CEL 都写在 schema 中，业务层只保留领域规则。

其他能力的选型遵循同一原则：生态已有的直接复用，缺失的才自研且必须是标准 `protoc` 插件。逐项对照见 [生态对照](ecosystem.md)。

## 增量生成

默认模式会创建缺失的分层文件，用 Go AST 识别已有方法。生成器记录增量桩的摘要。桩被手动修改后，后续同步会保留其实现。修改 RPC 签名后仍需人工检查业务方法与新契约是否匹配。

Wiki 使用应用绑定模式。生成器负责传输适配、数据访问入口、服务注册与 Wire 装配。业务代码使用独立的 Go 契约类型。带 `DO NOT EDIT` 的文件由生成器维护，修改应落到契约、模板或手写扩展中。

两个示例的 `out/` 都含有 Git 跟踪的源码。清理前先用 `git ls-files examples/wiki/out` 检查。Wiki 的 `out/go.mod` 仅用于隔离根模块，应用自己的 `out/wiki/go.mod` 在生成时创建。

## 一个请求如何执行

浏览器打开 Wiki 文档时，Kratos 将 `/live` 的 WebSocket 消息交给 `LiveDocument`。业务层校验会话、成员角色和文档归属，再处理 Yjs 增量。正文更新保存在 SQLite，在线成员和光标保存在进程内存。多实例部署需要另行设计跨进程通知和在线状态同步。

## 验收范围

`sf lint` 检查契约和分层，`sf verify` 重新生成并验证项目。根目录的 `task verify:all` 覆盖框架测试和 Todo 验收。Wiki 的前端测试还需要在示例目录运行 `task verify`。命令见 [贡献指南](../CONTRIBUTING.md)。
