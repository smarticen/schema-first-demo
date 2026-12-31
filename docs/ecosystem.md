# 生态选型和扩展边界

优先使用官方插件、社区维护的框架和标准接口。选择版本时同时检查上游维护状态、目标平台、锁文件和生成项目的实测结果。每个应用拥有业务代码和生成代码，运行时无需安装 `sf` 或导入本仓库。

## Protobuf 与 Go

| 能力 | 采用的方案 | 脚手架负责的部分 |
| --- | --- | --- |
| 契约、兼容性 | [Buf](https://buf.build/docs/configuration/v2/buf-gen-yaml/)、标准 `protoc` 插件、`proto.GetExtension` | 解析 `sf.arch.v2`，建立统一拓扑，选择本地服务 |
| 资源关联 | [Google 资源类型和引用](https://google.aip.dev/123)、`aipreflect`、[protoprint](https://pkg.go.dev/github.com/jhump/protoreflect/v2/protoprint) | 从消息扩展和描述符生成 CRUD 契约，按完整类型绑定本地 UUID 引用，保留原始字段号与校验 |
| API | `protoc-gen-go`、`protoc-gen-go-grpc`、Kratos `protoc-gen-go-http`、`protoc-gen-openapi` | 传递 Buf 配置，补全 Go 包映射，组合服务和钩子 |
| 角色继承 | [Casbin](https://casbin.apache.org/docs/rbac/) | [策略插件](../internal/plugin/sfpolicy/rbac.go)从 `file_arch.roles` 生成 [Casbin 策略](../templates/codegen/go/rbac.go.tmpl)。身份系统提供当前用户的角色和作用域 |
| 浏览器访问 Go | [Connect-Go](https://github.com/connectrpc/connect-go) | 将 `/rpc` 对接 Kratos 的 operation、校验、授权和错误，复用业务方法 |
| 校验与更新 | [Protovalidate](https://protovalidate.com/)、`go.einride.tech/aip`、`google.api.field_behavior`、Protobuf FieldMask | 按输入消息预编译校验，识别 [AIP-203](https://google.aip.dev/203) 的必填、不可变、仅输出字段，按[字段掩码](https://google.aip.dev/161)限制可写列 |
| 错误 | `protoc-gen-go-errors/v3`、`(errors.code)` 和 `(errors.default_code)` | 复用官方 `Error*` 与 `Is*`，补充默认消息、国际化键和可重试标记 |
| 持久化 | [Atlas](https://atlasgo.io/)、[sqlc](https://sqlc.dev/)、modernc SQLite、pgx、go-sql-driver/mysql | 从目标结构生成[增量迁移](https://atlasgo.io/versioned/diff)、回放历史、提取快照、生成查询和仓储。动态命名 SQL 仅用于应用绑定。AIP 过滤与排序转成参数化查询 |
| 依赖和生命周期 | Kratos v3、Google Wire、`transport.Server` | 按需生成提供者和 `RegisterArchitecture` 接入点，统一管理启停 |
| 策略和观测 | Kratos middleware、OpenTelemetry、`golang-lru/v2`、`x/sync/singleflight`、`x/time/rate` | 从方法注解生成授权、作用域、缓存、幂等、限流与审计。进程间状态共享由部署方提供 |
| 行为图 | [stateless](https://github.com/qmuntal/stateless/tree/v1.8.0) | 根据同一份 `behavior` 生成 Go 状态转换、测试、状态图和转移表。分支选择和副作用由应用决定 |
| [静态查询组合](architecture-composition.md) | Protobuf、[errgroup](https://pkg.go.dev/golang.org/x/sync/errgroup) | 检查一元读方法的类型并生成串行调用或按请求限制并发的汇合 |
| [Effect](effects.md) | Protobuf RPC、Protovalidate、数据库事务、[LiteRT-LM](https://github.com/google-ai-edge/LiteRT-LM) | 按需生成可替换的处理器、回执边界、图文模型适配和契约测试 |
| [异步计算](pipeline.md#用-protoactor-协调异步计算) | Proto.Actor Go、stateless、go-streams | `pipeline_dispatch` 绑定输入、结果事件和超时。生成原生 Props、Future 回调、过期结果检查与时序图。选型依据见[调研](schema-ecosystem-research.md) |
| 监督与并发 | [Proto.Actor Go](https://github.com/asynkron/protoactor-go)、`go-disruptor`、`go-streams` | 按模型生成单写者、分片、环形缓冲与流水线，处理请求关联、取消和排空。CRDT 的合并函数由应用实现 |
| 分层和质量 | golangci-lint、depguard、gitleaks、jscpd、ast-grep | 统一分层规则和工具配置，区分手写与生成文件 |

[Google Wire](https://github.com/google/wire) 上游已于 2025 年 8 月归档。仓库按已有 Kratos 模板约定固定 v0.7.0，将依赖集中在构建期。升级 Go 前需验证 `wire ./cmd/server` 和生成应用构建，定制 Layout 可以替换装配方式。

## TypeScript 与网页

| 能力 | 采用的方案 | 集成方式 |
| --- | --- | --- |
| 消息与传输 | [Protobuf-ES](https://github.com/bufbuild/protobuf-es) 2、[Connect-Web](https://connectrpc.com/docs/web/choosing-a-protocol/)、Connect Node 2 | 两个后端共用浏览器 SDK。协议编解码、流和错误交给官方库 |
| 请求状态 | [Connect Query](https://github.com/connectrpc/connect-query-es)、[TanStack Query](https://tanstack.com/query/latest) 5 | 资源页面复用生成的查询和变更，写入成功后刷新列表和详情。跨服务查询由应用组合 |
| 页面授权 | [CASL](https://github.com/stalniy/casl) | TypeScript SDK 从同一角色模型和操作契约构建规则，浏览器控制导航和操作，Node 独立检查经过认证的请求 |
| 页面 | React 19、[React Router](https://reactrouter.com/start/declarative/routing)、Vite 8、[Tailwind CSS 4](https://tailwindcss.com/docs/installation/using-vite) | [资源页面](buf.md#资源页面)从 Proto 推导列表、表单、详情和关联选择，使用 Protovalidate 校验请求。开发时 Vite 代理同源请求，构建后由服务直接提供静态文件 |
| 交互与样式 | [Radix UI](https://www.radix-ui.com/)、Lucide、class-variance-authority、clsx、tailwind-merge | 复用对话框、复选框和切换组。提供 [shadcn/ui 配置](https://ui.shadcn.com/docs/installation/vite)和按钮组件，按需引入更多组件 |
| Node 接口 | `@bufbuild/protovalidate`、Connect handler 和 interceptor、`lru-cache`、`limiter` | 生成策略与注册表。保留应用自己的鉴权入口，按消息检查流输入，审计只记录元数据 |
| 并发与数据 | `p-queue`、`@sindresorhus/fnv1a`、Piscina、`node:sqlite`、[pg](https://node-postgres.com/features/pooling)、[mysql2](https://sidorares.github.io/node-mysql2/docs/examples/connections/create-pool) | PostgreSQL 和 MySQL 按需安装驱动，全部资源共用连接池。进程内队列和 UTF-8 分片。Todo 和 CRUD 资源以有界队列把 SQLite 操作移出事件循环。并行计算可使用 Piscina 共享预分配的帧缓冲区 |
| 工具链 | npm workspaces、TypeScript strict、Biome、Node Test Runner、Playwright、axe-core、Autocannon | 应用依赖在各自根目录通过 `package-lock.json` 锁定（版本参考 [package.json](../templates/typescript/package.json)）。浏览器与负载工具隔离在框架测试中 |

## 插件与模板

[独立应用插件](buf.md)用 [Buf protocompile](https://pkg.go.dev/github.com/bufbuild/protocompile) 将 CRUD 展开后的服务与应用原有契约一起编译。新引入的校验选项使用与项目模板相同版本的 Protovalidate 描述符。所有专用插件均有单独的 `protoc-gen-sf-*` 命令。本地项目更新使用 [gofrs/flock](https://pkg.go.dev/github.com/gofrs/flock@v0.13.2) 获取进程锁，生成的应用无需依赖它。

[Go 计划](../templates/kratos-layout/buf.gen.yaml)与 [TypeScript 计划](../templates/typescript/buf.gen.typescript.yaml)通过 `local` 运行插件。Go 的 [配置](../templates/kratos-layout/buf.gen.config.yaml)和[扩展绑定](../templates/kratos-layout/buf.gen.options.yaml)分别只调用 `protoc-gen-go`，防止把导入的外部服务当作应用入口，或用空文档覆盖 OpenAPI。每个 `sf _plugin` 从标准输入读取 `CodeGeneratorRequest`，向标准输出写入 `CodeGeneratorResponse`。同一 `sf` 二进制可接入已有 Buf 工作流。

| 插件 | 项目特有的输出 |
| --- | --- |
| `go` | Go 应用层、依赖提供者、sqlc 查询、测试和本地流水线。`components=true` 只输出独立 Go 架构包。独立调用返回标准插件响应，`sf generate` 复用同一实现并处理增量文件 |
| `errors` | `*_error_helpers.pb.go` 的默认消息与附加元数据 |
| `policy` | 按方法生成 Kratos 中间件及服务级状态 |
| `topology` | 拓扑 JSON、Mermaid 和 LikeC4 模型，按需输出文档所用的 `reference.json` |
| `template` | 自定义模板、服务名展开与描述符上下文。内置预设见 `sf plan --presets`，标为 `project_only` 的项只支持项目生成 |
| `typescript` | 公开服务索引、策略、Node 注册和应用处理器初稿。消息和查询方法由官方插件生成 |

`sf new` 初始化空模型。[Go 布局](../templates/kratos-layout/)、[TypeScript 布局](../templates/typescript/)和 [CRUD 模板](../templates/resource/)在生成时按目标和协议选用。应用可以在[自有的 Buf 计划](guide.md#应用自己的-protoc-插件)中调用插件。

[模板目录](../templates/codegen/)还包含 `proto/resource.proto.tmpl`、`proto/resource_error.proto.tmpl`、`sql/resource_migration.sql.tmpl`、`proto/cell.proto.tmpl` 和 `proto/pipeline.proto.tmpl`。它们由 `sf add` 创建可修改的输入。`sf generate` 根据输入生成目标代码。扩展项目布局用 `sf template export --layout`，修改生成规则用 `sf template export`。

## 验收与回退

- `sf lint` 使用 `buf lint` 和拓扑检查。Go 分层约束优先通过 depguard 执行，在工具缺失或包无法加载时回退 Go AST。两者读取同一份 [LayerBoundaries](../internal/lint/) 规则。
- `sf quality check` 调用外部 `golangci-lint`、`gitleaks`、`ast-grep`、`deadcode` 和 `jscpd`，显示工具缺失或失败（不提供内置复杂度或密钥扫描回退）。`sf verify --strict-tools` 将本次检查所需的缺失工具视为失败。Node 独立项目跳过 Go 专用检查。
- 运行时的本地缓存、幂等、邮箱和限流受单进程限制。多个实例需要按业务语义选择共享存储、网关或消息系统。`sf docs build` 通过 Astro Starlight、Mermaid 和 LikeC4 生成独立文档。

### 严格质量验收

在 Todo 或 Wiki 目录运行 `task verify` 即可验收当前应用。仓库根目录的 `task verify` 依次运行两者。每个应用都调用 `sf verify --strict-tools --strict-auth`，在生成模块与业务模块分别运行 golangci-lint、gitleaks、ast-grep、deadcode 和 jscpd。启用的检查缺少工具时会失败。

[应用 CI](../.github/workflows/applications.yml) 在仓库根目录运行 `task verify`，其中列出所用工具版本和 Linux 安装步骤。其他平台请将相同版本的本机可执行文件放到 `PATH`。[框架 CI](../.github/workflows/ci.yml) 单独验证框架和跨语言一致性，只修改 `examples/**` 的提交跳过该工作流。

独立业务模块没有 `sgconfig.yml` 时，ast-grep 使用框架内置的 Go 规则。没有 `main` 的生成库以测试为 deadcode 入口，库的外部调用者在这个范围之外。可在可执行模块用 `deadcode -filter '包路径正则' ./...` 复核启动函数。jscpd 按项目配置识别生成文件，Go 使用标准生成标记，TypeScript 使用生成器头。手写文件照常检查。

## Kratos 路径参数

Go 模板固定到 [Kratos 的 BuildPath 修订](https://github.com/go-kratos/kratos/blob/56cfd65deee9/transport/http/path.go)。HTTP 客户端将路径模板中的 Proto 字段名与请求字段匹配，允许 `space_id` 对应默认 JSON 名 `spaceId`。

## 版本基线

下表列出模板与安装命令所选版本。可选 Go 并发库在首次生成实际导入时补齐依赖版本，保留应用已有的版本和替换设置。`sf tools install` 保留已经安装的工具，实际环境以 `sf doctor` 为准。TypeScript 版本见[网页清单](../templates/typescript/package.json)和[服务端清单](../templates/typescript/server/package.json)。

| 组件 | 版本 |
| :--- | :--- |
| `buf.build/go/protovalidate` | v1.4.1 |
| `buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go` | v1.36.12-20261204210525-474a40234d2e.2 |
| `github.com/go-kratos/kratos/v3` | v3.0.1-0.20261123032133-56cfd65deee9 |
| `github.com/go-kratos/kratos/cmd/protoc-gen-go-errors/v3` | v3.0.0-20261123032133-56cfd65deee9 |
| `github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3` | v3.0.0-20261123032133-56cfd65deee9 |
| `google.golang.org/protobuf` | v1.36.12 |
| `google.golang.org/grpc` | v1.86.0 |
| `github.com/google/gnostic/cmd/protoc-gen-openapi` | v0.7.1 |
| `github.com/bufbuild/buf` | v1.76.0 |
| `github.com/sqlc-dev/sqlc` | v1.32.0 |
| `connectrpc.com/connect` | v1.21.1 |
| `github.com/google/wire` | v0.7.0 |
| Atlas | v1.4.0 |
| `go.einride.tech/aip` | v0.87.0 |
| `github.com/hashicorp/golang-lru/v2` | v2.0.7 |
| `golang.org/x/sync` | v0.25.0 |
| `golang.org/x/time` | v0.16.0 |
| Go | 1.26.11 |
| Task | v3.55.0 |
| `modernc.org/sqlite` | v1.64.0 |
| `github.com/asynkron/protoactor-go` | v0.0.0-20261230144113-1abe3223ebd3 |
| `github.com/qmuntal/stateless` | v1.8.0 |
| `github.com/smarty/go-disruptor` | v0.5.0 |
| `github.com/reugn/go-streams` | v0.13.0 |
| `github.com/jackc/pgx/v5` | v5.14.0 |
| `github.com/go-sql-driver/mysql` | v1.11.0 |
| golangci-lint | v2.16.0 |

`github.com/envoyproxy/protoc-gen-validate` 使用另一套 `validate.rules` 注解，与 Protovalidate 不兼容，不引入。
