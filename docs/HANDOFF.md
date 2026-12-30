# sf 维护说明

`sf` 负责软件建模和代码生成。模型通过 Protobuf 描述，生成器遵循 `protoc` 插件协议。CLI 编排项目、工具和本地运行。生成的应用可以独立构建和部署。

## 代码入口

| 修改内容 | 维护位置 |
| --- | --- |
| 通用建模选项 | [sf.arch.v2](../proto/sf/arch/v2/arch.proto)，由 Buf 生成 [Go 绑定](../gen/go/) |
| 描述符解析与约束 | [archir](../internal/archir/)、[lint](../internal/lint/) |
| 生成计划与代码 | [标准插件入口](../cmd/)、[插件实现](../internal/plugin/)、[共享生成器](../internal/codegen/)、[模板](../templates/) |
| 资源页面 | [资源投影](../internal/plugin/sftypescript/pages.go)读取公开服务的状态和 CRUD 契约，[React 模板](../templates/codegen/web/pages/)生成应用入口、导航、列表、详情、编辑器和查询 |
| 角色和授权 | [角色模型](../internal/archir/roles.go)读取 `file_arch.roles`。[策略插件](../internal/plugin/sfpolicy/rbac.go)生成 Go Casbin 授权包，[SDK](../templates/codegen/web/sdk.ts.tmpl)为 Node 和浏览器提供 CASL 规则。示例仅绑定身份和作用域 |
| 项目操作 | [CLI](../internal/cli/)、[独立应用插件](../internal/plugin/sfapp/) |
| 领域契约、数据与业务 | [Todo](../examples/todo/)、[Wiki](../examples/wiki/) 各自的 `proto/`、`schema/` 和 `src/`，页面在 `src/web/` |

应用特有的选项、插件和模板随应用维护。通用测试输入在 [proto/testdata](../proto/testdata/)，不作为框架协议发布。新增构建步骤前先检查 [Buf 插件](buf.md) 和[生态工具](ecosystem.md)是否已提供该能力。

[内置生成模板](../templates/codegen/)按 `proto/`、`go/`、`sql/`、`node/` 和 `web/` 分组。这个分组只用于框架内部。应用继续按原文件名覆盖模板，例如 `biz.go.tmpl`，页面模板使用 `pages/app.tsx.tmpl`、`pages/resource.tsx.tmpl` 和 `pages/controls.tsx.tmpl`。同一覆盖路径必须唯一。

## 验收

在应用目录执行一次 `task verify`，完成生成、前后端检查、测试、[严格质量验收](ecosystem.md#严格质量验收)和编译。在仓库根目录执行同名任务会依次验证 Todo 和 Wiki。两种入口都不运行 Lean，也不要求应用导出轨迹。

开发时按需执行 `task generate`。它从应用根目录安装 npm 依赖，默认调用 [Buf 和插件](buf.md#从源码重建-todo-和-wiki)生成 Go 模块和 TypeScript SDK，再执行类型检查和 Vite 构建。`task dev` 还会迁移开发库并启动服务。运行命令见[快速体验](../README.md#快速体验)。

- Todo 验证任务增删改查和审计事件。[清单页面](../examples/todo/src/web/src/TodoList.tsx)使用生成的消息、校验选项和分页查询，[鉴权入口](../examples/todo/src/internal/biz/principal.go)负责本机开发身份。
- Wiki 验证注册、空间权限、文档与协作。[阅读](../examples/wiki/src/web/src/features/Reader.tsx)、[搜索](../examples/wiki/src/web/src/features/Search.tsx)、[数据访问](../examples/wiki/src/web/src/data/api.ts)和[协作](../examples/wiki/src/web/src/data/collaboration.ts)使用严格 TypeScript。`npm --prefix examples/wiki test` 运行前端测试。

两个应用都使用 React TSX、Tailwind CSS 和 Radix UI。[CLI 集成测试](../internal/cli/cli_test.go)在临时副本中保持字段编号不变，重命名 `Todo.completed` 和 `SearchHit.snippet`。验收要求 TypeScript 在引用旧字段的页面上报错，并保留上次通过验收的生成结果。

插件将 Go 模块、`web/` 下的 Protobuf-ES 类型、Connect-Query 方法及 `pages/*.tsx`、配置和报告写到 `out/<应用名>/`，禁止手改。迁移历史在 `schema/sql/migrations/`。应用从 `src/cmd/server/main.go` 调用 `bootstrap.Run(biz.Build, web.Files())` 嵌入 `src/web/dist/`，在 `src/` 运行 Go 测试。`task build` 将服务编译到 `bin/`，开发库默认在 `data/<应用名>.db`。验收首次启动时用源码的临时副本，排除 `bin/`、`out/`、`data/`、`node_modules/` 和 `src/web/dist/`。

## 框架模型与证明

修改模型语义时，先在仓库根目录用框架自带的契约验证规则和反例。

- `task test:models` 执行 `go test -v ./internal/archir/... ./internal/semantics/... ./internal/modelproof/...`，检查描述符、中间模型和证书。默认超时为 60 分钟，可用 `SF_FRAMEWORK_TEST_TIMEOUT` 调整。安装 Buf 和 Lean 工具链后，可在 `TestLeanCertificates` 中核对[作业程序](../formal/lean/tests/Job.lean)、轨迹与[决策函数](../internal/modelproof/decisions_test.go)的正反例。
- `task test:formal` 使用[流水线](../proto/testdata/pipeline/v1/pipeline.proto)和[作业](../proto/testdata/behavior/v1/behavior.proto)生成证书，审计公理依赖并[独立重放](../formal/lean/README.md#复现)。

协议改动后执行 `task proto:generate` 和 `task proto:check`。框架测试使用 `task test:framework`。更多检查见[验证范围](semantic-consistency.md#复现和定位故障)。
