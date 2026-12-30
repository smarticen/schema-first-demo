# Schema-First Framework CLI (`sf`) — Constitution (`AGENTS.md`)

> 本仓库以 **`go-kratos/kratos-layout` v3 + SQL + sqlc + Atlas + Google Wire** 作为默认最佳实践模板，核心能力是 **Protobuf 扩展选项（`sf.arch.v2`，兼容 `sf.v1`）**、**可组合 `protoc` 插件（`errors` / `policy` / `topology` / `typescript` / `template`）**、**Kratos 风格自定义 Layout（`sf new -r -b`）** 与 **可覆盖的代码生成模板（`sf template export` / `init`）**。

## 核心原则

1. **生态优先，不重复造轮子**：每项能力先核对 Protobuf / Buf / Kratos / Go 生态是否已有成熟方案并直接复用（`buf.validate` / Protovalidate、`google.api.field_behavior`、`protoc-gen-go` / `-go-grpc` / `-go-http` / `-openapi`、`protoc-gen-go-errors/v3`、Kratos `middleware/validate`、AIP、sqlc、Atlas、Wire、golangci-lint `depguard` 等）。只有生态确实缺失时才自研插件，且必须遵循标准 `protoc` 插件协议（`protogen` 读取 `CodeGeneratorRequest`、写出 `CodeGeneratorResponse`，经 `buf.gen.yaml` 的 `local:` 插件接入）。能力与选型的对应关系见 [docs/ecosystem.md](docs/ecosystem.md)。
2. **零自研运行时锁定**：生成的项目只依赖成熟开源库（`github.com/go-kratos/kratos/v3`、`contrib/otel/v3`、`buf.build/go/protovalidate`、`github.com/google/wire`、`go.einride.tech/aip`、`hashicorp/golang-lru/v2`、`x/sync/singleflight`、`x/time/rate`、`modernc.org/sqlite` / `pgx` / `go-sql-driver/mysql`、`sqlc`、`Atlas`、`Buf`）。`proto/third_party/sf/v1/options.proto` 编译为项目自有的 `api/sf/v1/options.pb.go`（仅依赖 `google.golang.org/protobuf`），**严禁**导入本仓库或任何自研运行时包。
3. **默认最佳实践 + 完全可自定义**：默认内置 `templates/kratos-layout/` 与 `templates/codegen/*.tmpl` 让用户开箱即用；同时允许通过 `sf new -r <repo> -b <branch>` 自定义项目 Layout，通过 `sf template export` 覆盖任意代码生成模板，通过 `sf template init` 或 `sf _plugin template` 编写自定义模板生成器。
4. **Protobuf 单一事实来源 & `protoc` 插件**：提供 `(sf.v1.service)`（含 `depends_on`、`deployment_unit`、`internal`、`consumes_events`）、`(sf.v1.method)`（含 `emits_events`）、`(sf.v1.field)`、`(sf.v1.error)` 四个编译期选项，统一驱动 `sf _plugin errors`、`sf _plugin policy`、`sf _plugin topology`、`sf _plugin template`、Wire 依赖注入与 `internal/codegen/`，避免多份配置发生偏移。错误码使用 Kratos 官方 `(errors.code)` / `(errors.default_code)`，由 `protoc-gen-go-errors/v3` 生成 `*_errors.pb.go` 的 `Error*` / `Is*`；`sf _plugin errors` 只补充官方注解无法表达的 `DefaultError*` / `i18n_key` / `retryable` 元数据（`*_error_helpers.pb.go`）。字段校验写在 schema 的 `buf.validate` 注解里，由生成的 `NewProtoValidator()` 预编译并在 HTTP/gRPC 入口统一校验，不在业务层手写字段格式检查。
5. **严格拓扑与分层约束**：`sf lint` 同时校验 `buf lint`、拓扑约束（未知服务/表/事件、循环依赖、`internal` 模块禁绑 HTTP 或依赖公开服务）、`modernc.org/sqlite` DDL 以及 Clean Architecture 导入边界（`service` 禁导 `data`；`biz` 禁导 `service`/`data`；`data` 禁导 `service`/`api/` DTO）。分层检查优先调用 golangci-lint `depguard`（规则由 `internal/lint.LayerBoundaries` 单一来源渲染），未安装或无法完成时回退内置 Go AST 检查。
6. **模型与生成目录**　应用的契约在 `proto/api/`，配置在 `proto/conf/`，导入在 `proto/third_party/`，SQL 和绑定在 `schema/`。Todo、Wiki 使用 `target: fullstack` 和 `codegen.business_dir: src`。入口在 `src/cmd/server/main.go`，业务和测试在 `src/`，前端在 `src/web/`，开发库在 `data/<应用名>.db`。插件将 Go 模块和 TypeScript SDK 写入 `out/<应用名>/`，禁止手改或提交生成目录。`src/go.mod` 通过相对 `replace` 引用生成模块，手写页面使用严格 TSX，通过 `@gen/*` 引用生成的 Protobuf-ES 类型和 Connect-Query 方法。npm 清单和锁文件在各应用根目录。用 `task generate` 重建并构建前端，`task verify` 验收，`task dev` 启动。

7. **协议和形式化验证**　框架源协议和测试协议放在 `proto/`，生成绑定放在 `gen/go/`，`internal/` 承载实现。修改协议后运行 `task proto:generate` 和 `task proto:check`。变更框架模型、插件和证明时，用框架测试契约运行 `task test:formal`、`task test:models`。生成应用按第 6 条验收。不得用待证明的结论作为假设，严禁占位证明或新公理。记录投影、内核返回和调度等前提。

8. **脚手架与应用边界**　框架面向任意应用。示例的领域状态、事件、业务守卫、回归测试和存储细节保留在各自的应用目录。Lean 仅用于验证框架建模。应用开发与验收不需要证明文件、轨迹导出、独立重放或 Lean 工具链。通用框架只依赖明确的协议、配置或扩展接口，不按示例名称、服务全名、业务表或文件路径做特殊处理。通用改动应有独立于示例的测试。示例可以作为端到端验收输入。

9. **推送和创建 PR 前的本地验收**　每次推送（包括更新已有 PR）或创建 PR 前，必须按[本地检查清单](CONTRIBUTING.md#本地检查)确认待发布版本已在本地通过全部质量检查和测试。工具缺失先补齐，失败、超时、跳过或未运行都不能算通过。修复或修改后重新全量验证，通过前不得推送或创建 PR。定向测试、短测试和远端 CI 结果不能替代本地全量验收。

## Go 和 TypeScript 生态

- 选型优先采用社区广泛使用、持续维护、与当前工具链兼容的稳定版本。先检查官方插件和成熟框架能否满足需求。扩展只处理项目特有的模型、策略和接线，禁止另写序列化器、RPC 协议栈、查询缓存框架或组件库。
- 新模型使用 `sf.arch.v2`，继续读取 `sf.v1`。Go 采用 Kratos v3、官方 Protobuf 插件、Protovalidate、sqlc、Atlas、Wire 和 Connect-Go。不同传输共享身份、校验、授权和幂等策略。
- TypeScript 使用 Protobuf-ES、Connect、Connect-Query、TanStack Query 和严格类型检查。默认前端使用 React、Vite、Tailwind CSS、Radix UI 及 Lucide，优先复用 shadcn/ui 等生态组件和样式。Node 端使用 Connect Node、Protovalidate 和成熟的并发及缓存库。
- 新增依赖需核对官方资料与实际兼容性，更新锁文件，验证生成项目的构建、测试和真实交互。手写业务和 UI 与可重新生成的文件分离。
- Pipeline 描述计算阶段、并行度和背压。数据局部性独立建模，ETL、ELT 和窗口聚合属于应用场景。处理常驻内存的大块数据时优先传递批次引用，明确所有权、取消后释放时机和并发上限。性能验收同时比较单线程、同并行度直接调用和流水线。
