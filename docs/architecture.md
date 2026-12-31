# 架构与生成边界

一份 Protobuf 契约同时描述消息、RPC、策略和架构。`sf` 在构建阶段生成项目代码。生成的应用可以脱离脚手架仓库独立编译、运行和部署。

```mermaid
flowchart LR
  R["应用资源 proto/model"] --> X["CRUD 插件"] --> A
  A["应用契约 proto/api"] --> B["Buf 描述符"]
  B --> G["官方插件和 sf 插件"]
  B --> P["应用自己的 protoc 插件"]
  G --> O["Go / TypeScript 应用"]
  P --> O
```

[框架协议](../proto/sf/arch/v2/arch.proto)声明可复用的资源、策略、并发和拓扑选项。领域扩展和处理它们的插件随应用维护。应用通过 [Buf 计划](guide.md#应用自己的-protoc-插件)参与生成。

## 直接生成完整项目

[应用插件](../internal/plugin/sfapp/)从 Buf 的 `CodeGeneratorRequest` 读取入口与依赖。只有 `model` 指定的根文件会交给 CRUD 插件。它用 Buf 的 protocompile 把新契约和已有 API 连接成一份描述符集合，保留应用选项并排除已被替换的模型消息。官方插件、Go 和 TypeScript 生成器及拓扑插件都消费这份 API。

项目布局、迁移、sqlc、Wire、网页和 SDK 在临时目录组装。导出模式使用标准插件响应，由 Buf 写文件。配置 `project` 后，[本地发布逻辑](../internal/plugin/sfapp/project.go)用上次生成摘要核对手写改动、删除过时产物并保留历史文件。[迁移规划](../internal/plugin/sfapp/history.go)通过 Atlas 在隔离环境生成增量 SQL，部署单独执行。详见[使用方式和生成边界](buf.md)。

## 角色与操作授权

[角色投影](../internal/archir/roles.go)校验 `file_arch.roles` 的继承关系，保留直接授权与继承边，并计算每个角色的有效授权。Go 使用 [Casbin](../templates/codegen/go/rbac.go.tmpl) 解析直接声明。TypeScript [SDK](../templates/codegen/web/sdk.ts.tmpl) 使用有效授权和 CASL 判定操作。角色绑定和作用域来自当前请求，具体操作的要求仍来自 `port.policy.auth`。详见[角色授权](buf.md#角色授权)。

[跨端回归测试](../internal/cli/crud_models_test.go)比较相同绑定在生成的 Go 和 TypeScript 代码中的有效授权。[Casbin 测试](../internal/plugin/sfpolicy/rbac_test.go)覆盖深层与多重继承。

## 资源页面的边界

[TypeScript 插件](../internal/plugin/sftypescript/pages.go)从公开服务的状态消息识别资源，核对方法签名、字段掩码、分页和作用域，再解析跨包引用。[生成的应用入口](../templates/codegen/web/pages/app.tsx.tmpl)从同一投影创建 React Router 路由、导航和资源组件。扩展页绑定已有 RPC，登录和空间选择留给应用。映射和用法见[资源页面](buf.md#资源页面)。

协议定义字段含义，应用组件决定组合方式。写入时，前端生成的掩码限制变更范围，Go 服务独立执行校验和授权。数据层还可以保存业务代码计算出的仅输出字段，例如 Wiki 摘要。

## 后端计划与能力

CLI 和独立应用插件从[同一目标表](../internal/backend/plan.go)选择部署的默认语言、服务端运行时、Web 产物、生成顺序及探针顺序。用 [`sf plan`](architecture-composition.md#运行履约样例) 查看当前目标下的公开处理器、事务包装与能力。

| 目标 | 省略部署语言时 | 运行时 | Web |
| --- | --- | --- | --- |
| `go` | Go | Kratos | 无 |
| `fullstack` | Go | Kratos | TypeScript SDK 与 Web |
| `typescript` | TypeScript | Node | TypeScript SDK 与 Web |

两条入口各自注册产物适配器。CLI 在生成 Web 后、生成 Go 前执行一次应用自定义 Buf 计划，单独生成一种产物时也只执行一次。标准 protoc 插件可独立运行。第三方插件可通过 Buf 接入，添加新的内置目标仍需在框架内注册。

针对模型中使用的能力，`sf lint` 会列出[当前后端的支持情况](../internal/backend/capabilities.go)。`generated` 指有生成实现，例如本地流水线调度。`application-required` 表示需要实现处理器、持久化或其他接线。`model-only` 表示保留声明，例如完全自定义 Cell 的行为图。`unsupported` 表示当前运行时没有对应实现。能力提示不改变原有 lint 退出状态。

模型分别描述所有权、状态转换和计算阶段。需要让单写者协调异步计算时可以添加 [`pipeline_dispatch`](pipeline.md#用-protoactor-协调异步计算)。Go 模板据此生成 Proto.Actor 的 Props、stateless 的状态转换和 go-streams 的处理链。[Kratos 自动注册公开服务](effects.md#kratos-自动注册公开服务)，应用实现普通 RPC 的业务逻辑。只需组件时，使用[独立 Go 预设或组件插件](architecture-composition.md#独立生成-go-组件)。跨语言复用的边界见[调研](schema-ecosystem-research.md)。

## CLI 构建过程

1. `sf new` 默认创建空模型。[生成命令](../internal/cli/generate.go)识别 `proto/model/`、Proto 导入根或 `proto/api/`，读取可选的 `sf.yaml`。裸契约的模块和存储从 [Buf 描述符](../internal/cli/proto_source.go) 推导。纯模型在独立输出目录生成，未指定 `--out` 时 `sf verify` 使用临时目录。参见[项目布局](guide.md#项目布局)。
2. [archir](../internal/archir/) 从 Protobuf 描述符解析 `sf.arch.v2`。[Go 和 TypeScript 插件](../internal/plugin/architecture.go)从同一模型选择资源与存储。同一模型驱动语言选择、策略、分层、文档和拓扑。`sf lint` 检查端点、类型、依赖、分区、局部性和并发约束。同步依赖环会被拒绝，异步环仍需设计限流和背压。
3. [Buf](https://buf.build/docs/configuration/v2/buf-gen-yaml/) 调用官方插件和 [sf 的插件](../internal/plugin/)。Go 针对本地输入补足 `M` 映射。TypeScript 插件通过 [protogen 适配](../internal/plugin/protocol.go) 读取同一契约，无需填写 Go 包名。浏览器描述符和 SDK 排除内部服务。内部消息类型仍可用于进程内通信，不能把生成客户端当作访问控制。
4. [Go 插件](../internal/plugin/sfgo/) 和 CLI 复用 [生成器](../internal/codegen/)。独立调用时返回 `CodeGeneratorResponse`，在已有工程中生成时检查增量方法和文件归属。两种入口都根据服务与绑定生成适配代码、业务接口、Wire 依赖和测试。有 SQL 时，Atlas 在隔离库中回放版本，sqlc 从快照和查询生成静态方法。`db: none` 跳过整个数据层。
5. [TypeScript 生成器](../internal/plugin/sftypescript/) 将服务描述符组合为 SDK 和策略表。Node 目标还生成注册表、校验入口和本地队列。[服务选择](../internal/plugin/sftypescript/services.go)决定浏览器 SDK 的可见服务和本地 RPC。公开的一元及服务端流接口可以使用 [React 工作台](../templates/typescript/console/)。应用自定义模板在首次 TypeScript 构建前执行。Go 全栈把 Vite 静态文件嵌入二进制，Node 用 `sirv` 提供静态资源。

[本地流水线投影](../internal/archir/pipeline.go)由两个后端共同使用。按有向端口关系连接各段，保留各自的并行度和排队容量。`topology.json` 的 `pipelines`、生成代码与文档使用同一份计划。数据局部性独立于算子组合。见 [Pipeline 与内存中的数据](pipeline.md)。

[资源插件](../internal/plugin/sfcrud/)通过独立 Buf 模块一次读取所有输入消息，生成普通 `proto/api/` 服务，避免把模型再次编译成 DTO。资源可导入 `proto/api/` 定义的应用选项，后续插件能读取展开后保留的标注。每个 CRUD 服务由 `cell.meta` 中的 `sf.starter = crud` 标识。资源类型按完整名称绑定。数据库引用独立于同步 RPC 依赖，只有全为必填的引用环会阻止单条记录创建。

[资源绑定](../internal/plugin/sftypescript/resource.go)从消息和方法描述符提取类型、标题、更新权限与字段，不需要配置第二套 UI schema。列表按目标资源合并 ID 查询，详情单独授权。独立 Node 和 Go 共享 SQLite 的列、索引、触发器和类型登记。PostgreSQL 与 MySQL 共享[目标表结构](../internal/codegen/resource_server.go)，以生成列和复合外键保证引用有效性。Atlas 在隔离库回放历史并生成增量，见[迁移流程](guide.md#postgresql-和-mysql-的增量迁移)。布局与业务文件由应用维护。

## 接口与运行时

| 路径 | 执行与约束 |
| --- | --- |
| Go 的 HTTP、gRPC 和全栈 `/rpc` | 复用 Kratos 的中间件、同一 Registrar 下的策略实例和身份钩子。受保护的 RPC 先认证、校验权限和角色并限流，再执行 AIP 必填检查与已预编译的 Protovalidate。作用域检查、缓存和幂等重放在输入校验之后。Connect-Go 处理浏览器一元和服务端流。 |
| Node 的 `/rpc` | Connect Node 在解码前执行身份和限流检查，消息经过 AIP 必填检查与 Protovalidate。请求级超时涵盖鉴权、处理器和流迭代。限时结束后应用仍须响应 `ctx.signal`。 |
| Go 进程内单元 | 用例或绑定应用在 `RegisterArchitecture(*biz.ArchRuntime)` 注册工作单元。Wire 构造运行实例，Kratos 管理启动和停止，停止时反序排空。 |
| Node 进程内单元 | `openServices` 将类型化单元传入 `open(options)`。`options.cells[服务全名].send(...)` 提交工作。停止时先关闭应用处理器，再排空单元。 |
| 浏览器 | `createBrowserClients` 暴露一元和服务端流。React 组件使用 Connect Query 与 TanStack Query 管理请求状态及缓存失效。CASL 根据 RPC 的角色和权限要求控制可见性。切换身份和权限时隔离查询缓存。 |

Wiki 的[协作入口](../examples/wiki/src/internal/biz/stream.go)校验会话、角色和文档归属，浏览器用 Yjs 合并更新，数据库保存正文，在线状态在进程内维护。跨实例广播、持久化消息投递和工作流恢复需要额外基础设施。详见[建模与可执行范围](architecture-v2-design.md)。

## 所有权与再生成

| 需要修改 | 维护位置 | 检查重点 |
| --- | --- | --- |
| 协议、字段号、权限、并发约束 | `proto/model/` 或 `proto/api/` | Buf 兼容性、拓扑和生成后的实际策略 |
| 数据结构 | `internal/data/sql/migrations/`、`schema/sql/migrations/` 或 `schema/sql/<方言>/migrations/` | 保留已执行历史。自动追加的版本已经计算校验和。手写 SQL 经审阅后用 `sf migrate hash` |
| 业务查询 | 共享与所选方言各自的 `queries/` | 启用 `sqlc: true` 后，sqlc 生成 `internal/queries`，业务代码通过 `Statements.Q(ctx)` 在当前事务中执行查询。可用 `sqlc_alternative: postgres` 为同一接口绑定 PostgreSQL 语句 |
| Go 业务 | `internal/biz/` 与应用绑定 | 初始 CRUD 层用 `.sf/crud-layers.json` 跟踪。保留独立扩展文件，手改与模型变更冲突时先合并 |
| Node 业务 | `web/server/handlers/` 与 `web/server/cells/` | 首次生成后由应用维护。新增 RPC 需补充实现 |
| 页面与组件 | `web/src/` | 避开 `src/gen/`。覆盖移动端、键盘操作、失败与重试 |
| 领域插件 | 应用自己的 `proto/api/`、`tools/`、`buf.gen.custom.yaml` | 插件读取业务标注，测试生成结果和错误输入 |
| 生成规则 | `codegen.template_dir`（默认 `.sf/templates`）下按目标路径覆盖，如 `go/biz.go.tmpl`，自定义目录与可选声明数据由 `codegen.custom`（`template_dir`/`data`/`data_schema`）指定 | 首次生成、二次生成、数据 Schema 校验及用户代码保留 |

Go 增量同步用 AST 和摘要识别已修改的方法。带 `DO NOT EDIT` 的文件由生成器维护。Node 删除契约后会清理对应的 SDK 和注册表引用，原处理器保留供迁移。复用 `--out` 时，`.sf/schema-inputs.json` 记录已复制的契约摘要，遇到本地编辑会提示合并。切换目标或数据库时使用新目录。

[Todo](../examples/todo/src/cmd/server/main.go) 和 [Wiki](../examples/wiki/src/cmd/server/main.go) 使用 `fullstack` 目标，手写代码统一放在 `src/`。插件在 `out/<应用名>/` 生成 Go 模块和 `web/` 下的 TypeScript 客户端。`src/go.mod` 通过相对 `replace` 引用生成模块，`src/web/` 的 React TSX 页面通过 `@gen/*` 引用生成的消息类型和 Connect-Query 方法。入口调用 `bootstrap.Run(biz.Build, web.Files())` 注入业务和 Vite 构建的静态文件。修改契约后执行 `task generate` [重建模块和页面](buf.md#从源码重建-todo-和-wiki)，禁止手改生成目录。

## 验收

在应用目录运行 `task verify`，完成生成、测试、严格质量检查与编译。仓库根目录的 `task verify` 依次验证 Todo 和 Wiki。仓库根目录的 `task verify:all` 还会检查框架和协议绑定。

修改框架代码或契约时，使用 `task check:framework` 或 `task test:framework` 验证解析、插件、生成和迁移规划。详见[维护说明](HANDOFF.md#框架检查)。
