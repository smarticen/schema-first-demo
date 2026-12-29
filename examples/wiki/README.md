# Space Wiki — 全栈示例

需要 Go 1.26.11+、Node.js 22.13+（22 系列）或 24+、npm、Git 和 [Task](https://taskfile.dev/)（CI 使用 v3.55.0）。将 Go 二进制目录加入 `PATH`，在本目录执行 `sf tools install` 安装生成工具。仓库内也可以直接用 `go run ../../cmd/sf tools install`。

在框架仓库内，开发和验收命令默认通过 `go run ../../cmd/sf` 使用当前源码。单独复制本示例时保留 Git 跟踪的文件即可。独立目录默认使用 `PATH` 中的 `sf`。两种布局都可用 `SF_BIN="/opt/my tools/sf" task lint` 指定可执行文件。

在本目录运行 `task dev`，打开[应用](http://localhost:8000/)。Go 同端口提供页面与 API。`task generate` 会安装 npm 依赖，默认按 [Buf 生成计划](buf.gen.yaml)重建 Go 模块和 TypeScript SDK，再检查类型并用 Vite 构建 React 页面。开发前端时可另开终端运行 `npm run dev` 使用热更新。

注册后自动登录，并会得到可编辑的自然观察手册，包含天空、植物、鸟类、湿地和野外笔记五类共 15 篇文章。每篇配有本地插图、模拟观察表、引用和延伸阅读。点击引用中的「观察原稿」可打开文档库中的协同编辑文档。每个账号都有独立的副本。使用左上角的加号创建可写空间，或切换至已有空间。业务数据保存在本地 SQLite 数据库中。

业务协议在 [proto/api/](proto/api/)，[应用绑定](schema/bindings/app.yaml)声明入口、权限、查询、任务和实时通道。在 [src/internal/biz/](src/internal/biz/) 维护业务和单元测试，在 [src/integration/](src/integration/) 维护集成测试。

[应用入口](src/cmd/server/main.go)调用 `bootstrap.Run(biz.Build, web.Files())`，接入[业务](src/internal/biz/workspace.go)和[静态页面](src/web/assets.go)。[src/go.mod](src/go.mod) 通过 `replace example.com/wiki => ../out/wiki` 引用生成模块。禁止手改 `out/wiki/`。

[页面入口](src/web/src/main.tsx)从 `@gen/pages/App` 启动应用。[工作区](src/web/src/app/KnowledgeBase.tsx)注入当前用户、空间和业务视图。插件生成 `@gen/pages/Space`、`Source` 和 `WikiPage`。[新建空间](src/web/src/features/NewSpace.tsx)和[空间设置](src/web/src/features/Manage.tsx)复用空间表单，应用负责模板初始化、上传和原稿版本选择。[阅读与搜索](src/web/src/features/Reader.tsx)组合生成的列表和专用查询。

[空间契约](proto/api/space/v1/space.proto)在 `file_arch.roles` 中定义账号角色、空间角色及继承。各 RPC 只声明所需权限和额外角色限制。插件从同一份模型生成 Go 的 Casbin 策略和浏览器的 CASL 规则。登录响应返回账号角色，成员列表返回当前空间的角色。切换空间时重新读取成员关系。[路由测试](src/web/test/routes.test.ts)覆盖直达编辑页、跨空间访问和业务扩展。

`src/web/src/` 下的 `app/` 维护工作区状态与外壳，`features/` 维护各业务界面，`components/` 放共享组件，`styles/` 放主题与布局。`data/` 负责[跨服务操作](src/web/src/data/api.ts)与[协作编辑](src/web/src/data/collaboration.ts)。

修改 Proto 后运行 `task generate`。用 `npm run check` 检查所有 TSX、数据访问和[类型反例](src/web/test/api.contract.ts)，用 `npm test` 执行前端测试。`npm run build` 检查类型并将页面构建到 `src/web/dist/`。

`sf dev` 默认使用 `data/wiki.db`。若生成目录中仍有旧库，请先停服备份，再将备份恢复到新路径，或用 `KRATOS_DATABASE_SOURCE` 指定数据库的绝对路径。

## 编译、审计与鉴权

Wire 注入应用实例，生成模块调用应用的 [RegisterArchitecture](src/internal/biz/architecture.go) 注册后台任务，Kratos 负责启停。手动刷新、失败重试与定时任务共用 `NewCompilerPipeline`，每个任务独立关联返回值。编译器最多运行 8 个任务，同一空间只允许一个活动刷新。SQLite 示例使用单连接，写入按事务串行执行。

`NewAuditSupervisor` 管理单写者邮箱。编译器在提交前等待发布审计确认，审计写入沿用编译事务。若审计失败，快照、游标和页面一并回滚。停机时先排空编译任务，再关闭审计邮箱。

`schema/bindings/app.yaml` 的 `Authenticate` 为每次请求解析登录会话或 Agent 凭证，`Principal` 将当前用户的角色和已授权空间交给生成的策略中间件。Agent 凭证只携带显式授权，不继承成员角色。更新已有资源时按数据库记录确定所属空间，跨空间请求会被拒绝。HTTP 路径使用 `space_id` 等 Protobuf 字段名，JSON 保留默认的 `spaceId`。Go 客户端使用生成项目 `go.mod` 中固定的 Kratos 版本展开路径变量。

`task build` 将 Wiki 服务编译到 `bin/`。`task verify` 会构建前端、运行前后端测试并编译应用。在本目录运行以下命令，覆盖多空间并发刷新、审计失败回滚、HTTP 作用域、双账号降权与文档重放。

```sh
task verify
go -C src test -race ./integration/... ./internal/biz/...
```

## 业务轨迹与 Lean 证明

[集成测试](src/integration/behavior_test.go)通过生成的服务调用真实的 Wiki 业务，在临时 SQLite 库中观察写入结果。测试先让审计插入失败，再恢复审计并发布，最后对未修改的来源发起增量刷新。相同的场景名把刷新、编译和检索样本关联起来。导出只保留服务全名、稳定的场景名和控制状态变化，不包含正文、账号、数据库 ID 或时间戳。

| Cell | 每条轨迹跟踪的对象 | 观测依据 |
| --- | --- | --- |
| [SpaceService](proto/api/space/v1/space.proto)、[MetaSchemaService](proto/api/metaschema/v1/metaschema.proto)、[WikiService](proto/api/wiki/v1/wiki.proto) | 一个空间、蓝图或页面的创建、更新、软删除 | 独立数据库连接读取提交后的字段、乐观锁版本与删除标记 |
| [SourceService](proto/api/source/v1/source.proto) | 一个来源的创建、首次同步、增量跳过和强制同步 | 返回的同步数量、游标和持久化快照。强制同步同一内容时游标可以不变 |
| [RefreshService](proto/api/refresh/v1/refresh.proto) | 一个任务从运行到成功或失败 | 测试库的触发器保留被最终记录覆盖的运行状态，并与回复核对 |
| [CompilerService](proto/api/compiler/v1/compiler.proto) | 一次编译事务的提交或回滚 | 页面、发布指针和审计记录。增量刷新可以正常提交且修改页数为零 |
| [AuditService](proto/api/audit/v1/audit.proto) | 一个空间首次和后续提交的发布审计 | 已提交的发布记录数量及其对应的任务 ID。回滚不增加记录 |
| [RetrievalService](proto/api/retrieval/v1/retrieval.proto) | 单次成功查询命中或未命中 | 对同一关键词在回滚后、提交后分别搜索，核对结果数和摘录 |

使用当前版本的 `sf` 和 Elan，在本目录运行以下命令。第一步会在生成和测试时自动采集 13 条轨迹，共 26 步，覆盖 8 个 Cell 的 22 条不同转移。同时，Lean 会核对下文列出的 8 个 Go 业务函数。第二步从源码重新构建并比对证据。仅对可信项目及证明源码运行这些命令。

```sh
work=$(mktemp -d)
sf verify --require-behavior --require-traces --refinement proofs/Wiki.lean --decisions proofs --evidence-out "$work/verified"
sf verify --require-behavior --require-traces --refinement proofs/Wiki.lean --decisions proofs --check-evidence "$work/verified"
```

如需单独检查测试产生的轨迹，在 `task generate` 后执行以下命令。使用可信的 [Wiki 证明源码](proofs/Wiki.lean)，`--refinement` 会执行该 Lean 文件。

```sh
work=$(mktemp -d)
SF_BEHAVIOR_TRACES="$work/traces.json" go -C src test -count=1 -run '^TestWikiBehavior$' ./integration
sf prove --require-behavior --traces "$work/traces.json" --refinement proofs/Wiki.lean
```

行为图只描述表中列出的观测范围。Lean 检查这些执行样本和应用提供的程序模型。它没有证明所有 Go 代码路径、并发调度或跨 Cell 的每一种交错都正确。

### 从 Go 决策到 Lean 转移

[绑定清单](proofs/decisions.json)为每个 Cell 指定一个纯函数、调用者和使用结果的表达式。工具读取当前构建选中的 Go 源码，检查调用位置，将受支持的函数体转成 Lean 定义。[业务规则](proofs/Rules.lean)独立描述每个结果的预期值和对应的程序转移。[一致性证明](proofs/Decisions.lean)逐个检查提取出的函数对所有受支持输入都满足规则，包括业务拒绝的请求。复核时应同时审查规则及其输入如何关联到真实业务。

| Cell | Go 函数 | 所检查的决策 |
| --- | --- | --- |
| Space | [requiresCron](src/internal/biz/space.go) | 空日程和 `manual` 跳过 Cron 解析，其余日程必须解析 |
| MetaSchema | [validInstancePolicy](src/internal/biz/meta_schema.go) | 默认值与空白处理后，`free` 允许空清单，`suggested` 和 `strict` 需要非空清单，其余策略拒绝 |
| Wiki | [createPageVersion](src/internal/biz/pipeline.go) | 进入发布分支后，首次发布和记录类型创建新页面，其他页面按版本更新 |
| Source | [skipSync](src/internal/biz/pipeline.go) | 仅当增量同步且游标相同时跳过写入 |
| Compiler | [reusePublication](src/internal/biz/pipeline.go) | 仅当增量刷新且游标、蓝图版本都未变化时复用发布结果 |
| Audit | [mayRecordPublication](src/internal/biz/pipeline.go) | 没有失败项才能尝试写入发布审计，事务回滚时没有可见记录 |
| Refresh | [refreshStatus](src/internal/biz/pipeline.go) | 编译返回错误时记录失败状态，成功时记录成功状态 |
| Retrieval | [searchLimit](src/internal/biz/actions_retrieval.go) | 请求 0 时取默认值 10，1 至 100 保持原值，其他值用 0 标记拒绝 |

已执行 `task generate` 时，可单独运行 `sf prove --require-behavior --refinement proofs/Wiki.lean --decisions proofs`。修改函数名、参数或调用方式时，同步更新清单和证明。上述源码检查依赖 Go 解析及翻译器，字符串按有效 UTF-8 建模。外部解析器、数据库提交结果、检索排序等由上下文提供。Lean 的结论覆盖表中的纯函数和已建模的转移，运行测试另行核对真实调用。

## 邮件配置

本地执行 `task dev`，未设置 SMTP_HOST 时，邮件进入登录页与账号菜单的本地收件箱。开发收件箱仅供单机调试，所有本机用户可查看，服务重启会清空。重置链接有效期 30 分钟，邀请有效期 24 小时。

部署时在环境变量中配置 SMTP_HOST、SMTP_PORT、SMTP_FROM、WIKI_PUBLIC_URL（HTTPS 站点根地址）。需要认证时同时设置 SMTP_USER 和 SMTP_PASSWORD。465 端口使用隐式 TLS，其他端口使用 STARTTLS，默认 587。配置 SMTP 后关闭开发收件箱，不会自动回退。

## 账号与权限

使用 localhost 或 HTTPS 打开应用，注册后创建空间。空间所有者可以转让所有权、管理管理员和删除空间。管理员维护配置、蓝图、数据源及普通成员，编辑者可维护页面与文档，读者只能浏览。邀请需由匹配邮箱的账号使用。登录会话最长七天，改密后所有会话失效。

升级前已有的无主空间不会自动分配。先在可信环境中注册并确认归属账号，再设置环境变量 `WIKI_LEGACY_OWNER` 为其邮箱，重启后重新登录一次。确认空间归属后移除变量并重启。旧邀请码失效，需重新邀请。

## 协同编辑

在可写空间中进入文档库，可新建目录、导入文本或新建文档。复制协作链接，在另一浏览器打开即可同时编辑。`LiveDocument` 使用 Kratos 原生双向流，浏览器通过 `/live` 连接并在首帧发送空间与文档 ID。服务端校验会话和成员权限，实时广播在线状态和光标，Yjs 合并正文、区块和评论，服务端将增量存入 SQLite。等到显示「已保存」再关闭浏览器。在线状态按浏览器会话统计。协作链接不含鉴权信息，仅适用于本机可信环境。

[浏览器](src/web/src/data/collaboration.ts)从生成的 SDK 读取 Kratos WebSocket 路径，按 `LiveDocument` 的输入输出描述用 Protobuf-ES 编解码消息帧。Yjs 合并协同文档副本。[Go 服务](src/internal/biz/stream.go)保留增量的二进制格式，按文档和操作 ID 去重，重连后按游标重放。已发布的 `WikiPage` 使用带版本号的 SQL 快照。Go 端无需用 `CRDTReplica` 再次合并 Yjs 数据。

在「空间设置 → 页面蓝图」维护属性和内容区块，编辑已有蓝图时先检查变更。Wiki 总览展示空间图谱，页面顶部可查看局部关系。冲突筛选包含同名页面和失效站内链接。

## 本地体验

创建空间，在「数据源」导入 Markdown、TXT 或 CSV 正文，按需添加版本和配图。在「刷新记录」执行增量刷新，随后在 Wiki 页面查看发布结果。用 `[[页面键]]` 引用其他页面。可选蓝图要求正文含对应标题，必填属性写入来源属性 JSON。刷新失败会回滚本次发布，修复来源后可重试。定时刷新使用本机时区的五段式 Cron，`manual` 表示手动刷新。

示例面向本地可信环境。需要登录并加入空间，邀请发往受邀邮箱。外部客户端使用 Bearer 凭证访问只读 HTTP 接口。来源地址用于溯源，正文和图片由用户导入，未接入外部共享文档、知识库或云端模型。

## 覆盖的通用能力

- **多域拓扑与内部模块**：`SpaceService`、`SourceService`、`MetaSchemaService`、`WikiService`、`RetrievalService`、`RefreshService` + 内部模块 `AuditService`、`CompilerService`。
- **空间隔离与乐观锁**：`scope_field: "space_id"`（列表过滤 + `sfpolicy` 范围校验）、`version_field: "version"`（SQL `version = version + 1` 乐观锁冲突返回 `409 Conflict`）。
- **JSON 与可选字段**：`repeated string`、`map<string, string>`、嵌套 `repeated Message` JSON 列与 `proto3 optional`。
- **事务与领域事件**：`transaction`、`emits_events`、`consumes_events` 驱动 `biz.Transaction` 与 `biz.EventBus` 注入。
- **应用自定义模板（方案 B）**：通过 `.proto` 通用 `meta: { key: "mcp_tool", value: "..." }` 与 `codegen.custom` 自定义模板生成应用自己的 `internal/server/mcp_tools_gen.go`（6 个只读工具目录与 HTTP handler）及 `gen/agent/SKILL.md`，并通过 `ServerOptions.ExtraHTTPRoutes` 挂载。
- **产品 + 工程 + 对外文档一键生成**：`docs/site.yaml` 与 `.proto` / SQL 交叉校验，输出 Mermaid ER 图、权限透视、业务时序图、验收矩阵与离线 Markdown PRD。
- **质量左移**：默认启用 `standard` 预设（复杂度、密钥、规则与重复代码检查）。

## 常用命令

以下命令在本目录使用已安装的 `sf`。构建文档站还需要 pnpm 10。

```bash
sf lint
sf verify
sf generate
sf docs export
sf docs build
sf docs build --public
```

在本目录运行 `task docs:build`，然后用 `task docs:serve` 预览[开发文档](http://127.0.0.1:4321/)。公开版使用 `task docs:public` 和 `task docs:serve -- --public`。可用 `sf docs serve --out <构建目录> --port 4322` 指定目录和端口。

### 原稿和页面蓝图

发布时按空行分段，每段必须匹配所选原稿中的完整段落。点击「原文」查看发布时的版本和段落。修改内容请先更新原稿，再发布到 Wiki。

在「空间设置 → 页面蓝图」配置属性、关联目标和多选规则。实体随来源更新，记录按来源版本独立保存。
