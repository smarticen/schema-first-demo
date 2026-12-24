# Ares Wiki V3 — Pure Schema-Only Showcase

本示例是一个**纯 Schema 定义**的多域复杂业务验证样本，用来检验 `sf` 通用框架能力（零 Wiki 专属逻辑内置在脚手架核心中）。

## 覆盖的通用能力

- **多域拓扑与内部模块**：`SpaceService`、`SourceService`、`MetaSchemaService`、`WikiService`、`RetrievalService`、`RefreshService` + 内部模块 `AuditService`、`CompilerService`。
- **空间隔离与乐观锁**：`scope_field: "space_id"`（列表过滤 + `sfpolicy` 范围校验）、`version_field: "version"`（SQL `version = version + 1` 乐观锁冲突返回 `409 Conflict`）。
- **JSON 与可选字段**：`repeated string`、`map<string, string>`、嵌套 `repeated Message` JSON 列与 `proto3 optional`。
- **事务与领域事件**：`transaction`、`emits_events`、`consumes_events` 驱动 `biz.Transaction` 与 `biz.EventBus` 注入。
- **应用自定义模板（方案 B）**：通过 `.proto` 通用 `meta: { key: "mcp_tool", value: "..." }` 与 `codegen.custom` 自定义模板生成应用自己的 `internal/server/mcp_tools_gen.go`（6 个只读工具目录与 HTTP handler）及 `gen/agent/SKILL.md`，并通过 `ServerOptions.ExtraHTTPRoutes` 挂载。
- **产品 + 工程 + 对外文档一键生成**：`docs/site.yaml` 与 `.proto` / SQL 交叉校验，输出 Mermaid ER 图、权限透视、业务时序图、验收矩阵与离线 Markdown PRD。
- **质量左移**：默认启用 `standard` 预设（复杂度、密钥、规则与重复代码检查）。

## 常用命令

```bash
sf lint --dir examples/wiki
sf verify --dir examples/wiki
sf generate --dir examples/wiki --out ./out/wiki
sf docs export --dir examples/wiki --out ./out/wiki-prd.md
sf docs build --dir examples/wiki --out ./out/wiki-docs
sf docs build --dir examples/wiki --public --out ./out/wiki-public
```
