# Schema-First Framework CLI (`sf`) — Constitution (`AGENTS.md`)

> 本仓库以 **`go-kratos/kratos-layout` v3 + SQL + sqlc + Atlas + Google Wire** 作为默认最佳实践模板，核心能力是 **Protobuf 扩展选项（`sf.v1`）**、**可组合 `protoc` 插件（`errors` / `policy` / `template`）**、**Kratos 风格自定义 Layout（`sf new -r -b`）** 与 **可覆盖的代码生成模板（`sf template export` / `init`）**。

## 核心原则

1. **零自研运行时锁定**：生成的项目只依赖成熟开源库（`github.com/go-kratos/kratos/v3`、`contrib/otel/v3`、`github.com/google/wire`、`go.einride.tech/aip`、`hashicorp/golang-lru/v2`、`x/sync/singleflight`、`x/time/rate`、`modernc.org/sqlite` / `pgx` / `go-sql-driver/mysql`、`sqlc`、`Atlas`、`Buf`）。`third_party/sf/v1/options.proto` 编译为项目自有的 `api/sf/v1/options.pb.go`（仅依赖 `google.golang.org/protobuf`），**严禁**导入本仓库或任何自研运行时包。
2. **默认最佳实践 + 完全可自定义**：默认内置 `templates/kratos-layout/` 与 `templates/codegen/*.tmpl` 让用户开箱即用；同时允许通过 `sf new -r <repo> -b <branch>` 自定义项目 Layout，通过 `sf template export` 覆盖任意代码生成模板，通过 `sf template init` 或 `sf _plugin template` 编写自定义模板生成器。
3. **Protobuf 单一事实来源 & `protoc` 插件**：提供 `(sf.v1.service)`（含 `depends_on`、`deployment_unit`、`internal`、`consumes_events`）、`(sf.v1.method)`（含 `emits_events`）、`(sf.v1.field)`、`(sf.v1.error)` 四个编译期选项，统一驱动 `sf _plugin errors`、`sf _plugin policy`、`sf _plugin topology`、`sf _plugin template`、Wire 依赖注入与 `internal/codegen/`，避免多份配置发生偏移。
4. **严格拓扑与分层约束**：`sf lint` 同时校验 `buf lint`、拓扑约束（未知服务/表/事件、循环依赖、`internal` 模块禁绑 HTTP 或依赖公开服务）、`modernc.org/sqlite` DDL 以及 Go AST Clean Architecture 导入边界（`service` 禁导 `data`；`biz` 禁导 `service`/`data`；`data` 禁导 `service`/`api/` DTO）。
5. **纯 Schema 验收样本**：`examples/todo` 仅保留纯 schema 定义（`sf.yaml`、`README.md` 与 `schema/` 下的 `.proto` 文件，零项目骨架与生成产物）。执行 `sf verify --dir examples/todo` 会在临时目录生成并验收完全独立的可运行应用（无 `replace => ../..`），执行 `sf generate --dir examples/todo --out ./out/todo` 可输出完整 Kratos v3 应用到独立目录而不污染 `examples/todo`。
