# Ares Wiki · 全栈示例

先读[最新功能规格](docs/product-spec.md)、[知识治理与蓝图演进](docs/meta-schema.md)、[验收对照](docs/v3/product-audit.md)、[脚手架能力与部署边界](docs/capabilities.md)及[运行配置](docs/implementation.md)。

需要 Go 1.26.11+、Node.js 22.13+（22 系列）或 24+、npm、Git 和 [Task](https://taskfile.dev/)（CI 使用 v3.55.0）。将 Go 二进制目录加入 `PATH`，在本目录执行 `sf tools install` 安装生成工具。仓库内也可以直接用 `go run ../../cmd/sf tools install`。

在框架仓库内，开发和验收命令默认通过 `go run ../../cmd/sf` 使用当前源码。单独复制本示例时保留 Git 跟踪的文件即可。独立目录默认使用 `PATH` 中的 `sf`。两种布局都可用 `SF_BIN="/opt/my tools/sf" task lint` 指定可执行文件。

## 开发与验收

- **启动应用**。在本目录运行 `task dev`，打开[应用](http://localhost:8000/)。Go 同端口提供页面和 API，开发前端时可另开终端运行 `npm run dev` 使用热更新。
- **本机图文检索**。先执行 `task generate`，再运行 `task model:serve`，在另一个终端执行 `task dev:gemma`。首次按需下载约 388 MB 的 EmbeddingGemma 2 图文模型。[部署说明](docs/retrieval.md)说明了 LiteRT-LM 的配置、隐私边界与验收方法。
- **修改服务契约**。运行 `task generate`，按 [Buf 生成计划](buf.gen.yaml)重建 Go 模块和 TypeScript SDK。手写业务与测试保留在 `src/`。
- **本地检查**。运行 `task verify` 检查契约、类型、前端构建和单元测试，上限十分钟。`task verify:ci` 执行全量生成、严格质量工具和集成测试。手动运行 `task test:browser` 可在临时数据库检查浏览器交互。

`task dev` 为含文件解析的请求预留 90 秒。独立部署可设置 `KRATOS_HTTP_TIMEOUT` 和 `KRATOS_GRPC_TIMEOUT`，未配置时默认 5 秒。

## 选择数据库

每个 Wiki 服务只连接一个业务库。默认运行 `task dev` 使用 SQLite，首次启动请使用空的数据目录。`sf dev` 默认通过[迁移片段](schema/sql/migrations/001_wiki/)创建 `data/wiki.db`。同一版本停服后再次运行 `task dev` 会复用原库，保留账号、空间、原件修订和审计记录。自定义数据库路径时，请将 `KRATOS_DATABASE_SOURCE` 设为生成目录之外的绝对路径。示例不支持旧版数据库升级。

使用 PostgreSQL 时，先准备一个空的开发库及有建表、建函数权限的账户，设置连接地址后启动。以下示例在本机运行，假设已通过 PostgreSQL 客户端配置提供凭据。

```sh
export KRATOS_DATABASE_DRIVER=postgres
export KRATOS_DATABASE_SOURCE='postgres://localhost:5432/wiki_dev?sslmode=disable'
task dev
```

驱动也可写成 `pgx`。`sf dev` 使用上述 URL 应用对应的 Atlas 迁移。若迁移使用独立账号，可另设 `ATLAS_DATABASE_URL`，主机、端口、数据库和搜索路径必须一致。使用键值格式的 pgx DSN 时必须另设 Atlas URL。要回到默认 SQLite，请先停服并清除这三个变量。变更连接不会复制原库中的账号、内容或权限。

[公共迁移片段](schema/sql/migrations/)和 [SQLite](schema/sql/sqlite/migrations/) 或 [PostgreSQL](schema/sql/postgres/migrations/) 的同版本片段按文件名排序后拼接。每种方言独立维护 `atlas.sum`。`task generate` 生成 `out/wiki/internal/data/sql/{sqlite,postgres}/migrations/` 下的完整脚本和校验和。审阅新版本后分别运行 `sf migrate hash --db sqlite` 与 `sf migrate hash --db postgres`。请勿改写已经应用的历史。

运行集成测试前先执行 `task generate`。默认使用临时 SQLite 数据库。要用 PostgreSQL 验证相同的业务用例，请提供独立测试库，账号需有创建 schema 的权限。各用例在独立 schema 中加载完整迁移，结束后清理。

```sh
WIKI_TEST_DATABASE_URL='postgres://localhost:5432/wiki_test?sslmode=disable' \
  go -C src test -count=1 -p 1 ./integration ./cmd/server
```

## 业务与代码

注册后自动登录，并会得到可编辑的自然观察手册，包含天空、植物、鸟类、湿地和野外笔记五类共 15 篇文章。每篇配有本地插图、模拟观察表、引用和延伸阅读。点击引用中的「观察原稿」可打开文档库中的协同编辑文档。每个账号都有独立的副本。在「我的空间」创建空白空间或选择模板。进入空间后用左上角的空间菜单切换。

业务协议在 [proto/api/](proto/api/)，[应用绑定](schema/bindings/app.yaml)声明入口、权限、查询作用域、任务和实时通道。在 [src/internal/biz/](src/internal/biz/) 维护业务和单元测试，在 [src/integration/](src/integration/) 维护集成测试。

[共享查询](schema/sql/queries/)按领域保存。全文检索等差异语句分别放在 [SQLite](schema/sql/sqlite/queries/) 和 [PostgreSQL](schema/sql/postgres/queries/) 目录。sqlc 生成的 Go 方法在同一事务内访问业务数据、全文索引和图文向量。按[检索说明](docs/retrieval.md)接入中文图文编码器后可进行跨模态检索。

[应用入口](src/cmd/server/main.go)在 `bootstrap.Run` 的应用工厂中取得数据库写入进程锁后，再接入[业务](src/internal/biz/workspace.go)和[静态页面](src/web/assets.go)。[src/go.mod](src/go.mod) 通过 `replace example.com/wiki => ../out/wiki` 引用生成模块。禁止手改 `out/wiki/`。

[页面入口](src/web/src/main.tsx)从 `@gen/pages/App` 启动应用。[工作区](src/web/src/app/KnowledgeBase.tsx)注入当前用户、空间和业务视图。插件生成 `@gen/pages/Space`、`Source` 和 `WikiPage`。[新建空间](src/web/src/features/NewSpace.tsx)和[空间设置](src/web/src/features/Manage.tsx)复用空间表单，应用负责模板初始化、上传和原稿版本选择。[阅读与搜索](src/web/src/features/Reader.tsx)组合生成的列表和专用查询。

[空间契约](proto/api/space/v1/space.proto)在 `file_arch.roles` 中定义账号角色、空间角色及继承。各 RPC 只声明所需权限和额外角色限制。插件从同一份模型生成 Go 的 Casbin 策略和浏览器的 CASL 规则。登录响应返回账号角色，成员列表返回当前空间的角色。切换空间时重新读取成员关系。[路由测试](src/web/test/routes.test.ts)覆盖直达编辑页、跨空间访问和业务扩展。

`src/web/src/` 下的 `app/` 维护工作区状态与外壳，`features/` 维护各业务界面，`styles/` 放主题与布局。`data/` 负责[跨服务操作](src/web/src/data/api.ts)与[协作编辑](src/web/src/data/collaboration.ts)。

### 修改 Wiki 的生成规则

[sf.yaml](sf.yaml) 在 `codegen.custom` 中逐项指定[应用模板](schema/custom_templates/)、输入、JSON Schema 和输出目录。修改后在本目录运行 `task generate`，再运行 `task verify`。模板在构建时读取契约，部署后的程序直接使用生成的 Go 和 TypeScript 模块。工具适配器使用 `mcp` 预设，`skill` 模板生成到 `out/wiki/gen/agent/`。

| 维护入口 | 模板与输出 | 何时修改 |
| --- | --- | --- |
| [rules.yaml](schema/wiki/rules.yaml) 和 [约束](schema/wiki/rules.schema.json) | [rules_go](schema/custom_templates/rules_go/) → `gen/wikirules`， [rules_web](schema/custom_templates/rules_web/) → `web/wiki` | 属性类型、角色文案、凭证范围、来源分类和目录版本字段。RPC 权限和错误键从 Protobuf 读取。 |
| [actions.yaml](schema/bindings/actions.yaml) | [react-actions](../../docs/buf.md#从公开-rpc-生成-react-操作) → `web/pages/actions.tsx` | 按钮样式、Radix 菜单和受权限约束的操作。选择具体回调时仍需核对当前对象和版本。 |
| [views.yaml](schema/wiki/views.yaml) 和 [约束](schema/wiki/views.schema.json) | [views](schema/custom_templates/views/) → `web/pages/views` | 账号表单、扩展页入口、工作区依赖的视图与输入初值、来源和蓝图的更新掩码字段。RPC 声明投影和写后失效关系，前端按当前页面选择读取范围。 |
| [SQL 查询](schema/sql/queries/) 与[作用域及字段绑定](schema/bindings/queries.yaml) | [sqlc-adapters](../../templates/codegen/go/sqlc_adapters.go.tmpl) → `gen/operations` | 查询参数、返回列或 API 列表字段变化。 |
| [starters.yaml](schema/wiki/starters.yaml) 和 [约束](schema/wiki/starters.schema.json) | [starters](schema/custom_templates/starters/) → `web/wiki/starters.ts` 与 `gen/agent/starters.md` | 修改五种新空间预设的标题、页面、属性和板块。每个页面按已有的 `MetaSchema` 消息校验。 |

**维护取值表。** [字段指南](schema/custom_templates/skill/field-guide.md.tmpl)与界面共用 `rules.yaml` 中的 `catalogs`、`findings` 和 `case_actions`。执行 `task generate` 后可在 `out/wiki/gen/agent/field-guide.md` 查到原始标识和显示文字。模板用 [StringChoices](../../docs/buf.md#界面和文档共用字段取值) 核对 Protobuf 字段和取值，案例操作、图谱标记和退役策略漏项时生成会失败。治理项按清单顺序展示，未知值归到“其他事项”。

**扩展属性类型。** 在 `rules.yaml` 的 `property_types` 中增加一项，例如 `{ id: service_window, label: 服务窗口, control: range }`，即可让新标识复用区间编辑和校验。保留已发布标识的解释，避免重新定义旧范围。Go 和浏览器按控件选择行为，版本比较仍使用原始类型标识。新增控件本身需要补齐两端实现及测试。空间成员通过蓝图编辑器创建属性或调整清单属于运行期操作，无需重新生成应用。

**绑定查询作用域。** `sqlc: true` 让[内置预设](../../docs/buf.md#查询与响应)读取 sqlc 生成的签名。`projections` 将 11 个列表查询的指定列映射到 7 个 RPC 的响应，显式缩窄整数时检查范围。`scopes` 为已授权的调用方设置查询键。对包含两个字段的参数结构，`ScopedQueries` 按主键列表的顺序选取第一个类型为 `string` 的字段。对三个字段的参数结构，再从次键列表中选取另一个字符串字段。剩余字段保留原类型，由调用方传入。缺少匹配键时可直接使用 sqlc 方法。例如 [GetMemberRole](schema/sql/queries/shared_membership.sql) 的参数是 `ID` 和 `Email`，[账号存储](src/internal/biz/state_accounts.go) 通过 `ops.Email(email).GetMemberRole(ctx, data.Q(ctx), space)` 查询成员角色。另有 63 个四至七字段查询通过 `scopes.named` 启用具名参数，参见[蓝图历史记录](src/internal/biz/schema_history.go)。

[目录](schema/sql/queries/shared_directory.sql)和[图谱](schema/sql/sqlite/queries/links.sql)复用同一个 `space_id` 参数，正反向链接共享已授权的空间。请求的筛选值只传一次。刷新和发布用 sqlc 的 `:execrows` 直接取得写入行数，应用在事务中核对受影响的记录。

多步写入的顺序、事务边界和错误处理由 [Go 业务代码](src/internal/biz/) 维护。例如[发布流程](src/internal/biz/publication.go)使用同一事务的查询句柄，依次清除页面的证据、链接和检索记录，任一步失败立即返回错误。

**接入页面。** [账号页面](src/web/src/features/Accounts.tsx)复用七个生成表单和 Connect-Query，负责登录、注册、密码重置和会话切换。新密码的 8 到 72 字节限制由 [Proto 字段约束](proto/api/space/v1/space.proto)供浏览器、服务端和接口文档共同使用。[工作区读取](src/web/src/data/api.ts)先确认成员关系，再把当前空间的主体交给生成的查询函数。扩展页和查询调用复用生成的 RPC 权限判断，服务端仍独立鉴权。[蓝图编辑器](src/web/src/features/BlueprintFields.tsx)用同一个 React 列表组件处理属性与板块的增删、排序和焦点，分别设置默认值和类型切换规则。[事实表单](src/web/src/features/FactForm.tsx)继续核对完整区间和每段证据的原文。

单独调试时用 `npm run check` 检查所有 TSX、数据访问和[类型反例](src/web/test/api.contract.ts)，用 `npm test` 执行前端测试。`npm run build` 检查类型并将页面构建到 `src/web/dist/`。

## 编译、审计与鉴权

Wire 注入应用实例，生成模块调用应用的 [RegisterArchitecture](src/internal/biz/architecture.go) 注册后台任务，Kratos 负责启停。手动刷新、失败重试与定时任务共用 `NewCompilerPipeline`，每个任务独立关联返回值。编译器最多运行 8 个任务，同一空间只允许一个活动刷新。SQLite 示例使用单连接，写入按事务串行执行。

生成器会提示 `compiler.v1.CompilerService needs application routing`。[编译入口](proto/api/compiler/v1/compiler.proto)接收同步来源、保存蓝图和触发刷新三类事件。[通道](proto/api/refresh/v1/refresh.proto)还声明了发布审计与至少一次投递的要求。这里复用生成的有界计算阶段，由 [Wiki](src/internal/biz/pipeline.go) 合并同一空间的请求并保留各自的回执。进程恢复依赖数据库中的运行记录，内存队列不能保证事件持久投递。

`RegisterAuditWriter` 把审计函数绑定到 Proto.Actor Go 的单写者邮箱。编译器在提交前等待发布审计确认，审计写入沿用编译事务。若审计失败，页面、发布指针、索引与已发布蓝图一并回滚。已成功同步的原稿有独立的事务和游标，原文检索仍能找到新材料。停机时先排空编译任务，再关闭审计邮箱。

[刷新状态表](proto/api/refresh/v1/refresh.proto)生成基于 stateless 的 `RefreshStep`。业务函数选择完成、部分完成或失败事件，写回时校验运行 ID、空间和旧状态。go-streams 负责并发计算。[检索任务](src/internal/biz/search_worker.go)将加载、编码、确认和报错函数交给 `NewEmbeddingIndexPoller`，每秒检查待索引的版本，最多并行处理两个空间。发布涉及事务及恢复，必须逐个确认结果。只保留最新结果的预览类任务可另用[异步协调器](../../docs/pipeline.md#用-protoactor-协调异步计算)。

[只读工具](src/internal/agent/tools.go)通过 `mcp-read-client` 预设复用六个查询的参数约束与 Connect 客户端。应用维护只读许可清单，绑定凭证、空间和端点。调用者传入空间字段会被拒绝。

`schema/bindings/app.yaml` 的 `Authenticate` 为每次请求解析登录会话或 Agent 凭证，`LookupRPC` 使用传输层的完整 RPC 路径核对请求类型和公开标记，`Principal` 将当前用户的角色和已授权空间交给生成的策略中间件。Agent 凭证只携带显式授权，不继承成员角色。更新已有资源时按数据库记录确定所属空间，跨空间请求会被拒绝。HTTP 路径使用 `space_id` 等 Protobuf 字段名，JSON 保留默认的 `spaceId`。Go 客户端使用生成项目 `go.mod` 中固定的 Kratos 版本展开路径变量。

`task build` 将 Wiki 服务编译到 `bin/`。排查多空间并发刷新、角色变更或协作同步时，可在生成后运行 `go -C src test -race ./integration/... ./internal/biz/...`。

## 知识治理与应用测试

[治理规则](docs/meta-schema.md)区分未知与不限、共同证据与可替代证据、演进中的缺项，以及撤权前后的交付条件。答复依赖稳定的主题身份、完整的声明集合、可靠的修订标识和当前授权。接入外部来源时需核实这些前提。

修改治理规则时，补充相应业务场景的回归测试。[事实判定测试](src/integration/facts_test.go)核对检索范围之外的反证、条件和完整证据组。[蓝图测试](src/integration/blueprint_test.go)覆盖清单重排、跨类型迁移及问题含义的保持。更多用例见[验收对照](docs/v3/product-audit.md)。

[工作区测试](src/integration/workspace_test.go)在临时 SQLite 库检查提交和回滚。[刷新测试](src/integration/refresh_progress_test.go)核对中断恢复、重试和已提交批次。各项业务规则可按下表核实。

| 服务 | 业务场景 | 观测依据 |
| --- | --- | --- |
| [SpaceService](proto/api/space/v1/space.proto)、[MetaSchemaService](proto/api/metaschema/v1/metaschema.proto)、[WikiService](proto/api/wiki/v1/wiki.proto) | 一个空间、蓝图或页面的创建、更新、软删除 | 独立数据库连接读取提交后的字段、乐观锁版本与删除标记 |
| [SourceService](proto/api/source/v1/source.proto) | 一个来源的创建、首次同步、增量跳过和强制同步 | 返回的同步数量、游标和持久化快照。强制同步同一内容时游标可以不变 |
| [RefreshService](proto/api/refresh/v1/refresh.proto) | 一个任务从运行到成功、部分完成或失败 | 检查刷新回执、已提交的批次和仍需重试的事项 |
| [CompilerService](proto/api/compiler/v1/compiler.proto) | 一次编译事务的提交或回滚 | 页面、发布指针和审计记录。增量刷新可以正常提交且修改页数为零 |
| [AuditService](proto/api/audit/v1/audit.proto) | 一个空间首次和后续提交的发布审计 | 已提交的发布记录数量及其对应的任务 ID。回滚不增加记录 |
| [RetrievalService](proto/api/retrieval/v1/retrieval.proto) | 单次成功查询命中或未命中 | 对同一关键词在回滚后、提交后分别搜索，核对结果数和摘录 |

### 关键业务决策

下表列出八个影响写入、发布和检索的判断。这些判断假设输入字符串采用有效的 UTF-8 编码，游标、蓝图修订和提交状态来自对应的业务操作。解析、权限、事务与并发行为由应用测试核对。

| 业务 | Go 函数 | 决策规则 |
| --- | --- | --- |
| Space | [requiresCron](src/internal/biz/space.go) | 空日程和 `manual` 跳过 Cron 解析，其余日程必须解析 |
| MetaSchema | [validInstancePolicy](src/internal/biz/meta_schema.go) | 默认值与空白处理后，`free` 允许空清单，`suggested` 和 `strict` 需要非空清单，其余策略拒绝 |
| Wiki | [createPageVersion](src/internal/biz/publication.go) | 同一身份首次发布才创建页面。原稿修订沿用已有实体或事件页面 |
| Source | [skipSync](src/internal/biz/pipeline.go) | 仅当增量同步且游标相同时跳过写入 |
| Compiler | [reusePublication](src/internal/biz/projection.go) | 仅当增量刷新且游标、蓝图版本都未变化时复用发布结果 |
| Audit | [mayRecordPublication](src/internal/biz/pipeline.go) | 没有失败项才能尝试写入发布审计，事务回滚时没有可见记录 |
| Refresh | [refreshStatus](src/internal/biz/pipeline.go) | 中断且未提交时记为失败。有已提交批次后中断，或仍有待办时记为部分完成 |
| Retrieval | [searchLimit](src/internal/biz/actions_retrieval.go) | 请求 0 时取默认值 10，1 至 100 保持原值，其他值用 0 标记拒绝 |

## 邮件配置

本地执行 `task dev`，未设置 SMTP_HOST 时，邮件进入登录页与账号菜单的本地收件箱。开发收件箱仅供单机调试，所有本机用户可查看，服务重启会清空。重置链接有效期 30 分钟，邀请有效期 24 小时。

部署时在环境变量中配置 SMTP_HOST、SMTP_PORT、SMTP_FROM、WIKI_PUBLIC_URL（HTTPS 站点根地址）。需要认证时同时设置 SMTP_USER 和 SMTP_PASSWORD。465 端口使用隐式 TLS，其他端口使用 STARTTLS，默认 587。配置 SMTP 后关闭开发收件箱，不会自动回退。

## 账号与权限

使用 localhost 或 HTTPS 打开应用，注册后创建空间。空间所有者可以转让所有权、管理管理员和删除空间。管理员维护配置、蓝图、数据源及普通成员，编辑者可维护页面与文档，读者只能浏览。邀请需由匹配邮箱的账号使用。登录会话最长七天，改密后所有会话失效。

## 页面交互

[全站交互约定](docs/interaction.md)覆盖建空间、浏览、检索、原稿、蓝图和治理。可编辑内容就地修改。需要确认的操作在提交前展示影响。原稿、已保存目标和已发布知识有各自的生效时机。

## 直接查看蓝图效果

进入「空间设置 → 页面蓝图」。直接编辑页面上的标题、属性名称和板块。改变板块形式，正文原处会随之显示步骤、段落或列表。点击「整页预览」可检查各板块及其顺序。在预览中点击某个标题、属性或板块，就能回到对应的编辑位置。窄屏也可这样跳转。

预览取自当前本地草稿。保存更改会更新下次刷新使用的目标。全局刷新成功后，知识库和检索才开始使用新结构。仅浏览或取消编辑都不会影响线上结果。

## 协同编辑

邀请另一账号成为编辑者。在文档库新建文档，将「复制协作链接」得到的地址发给已加入的成员。两人可同时编辑区块、看见对方的光标并评论。链接只定位文档，打开时仍需登录且有该空间权限。

「草稿已保存」表示服务器已经保留协作进度。点击「保存完整修订」或按 Ctrl / ⌘ + S 后，等到「已完整保存」，正文才成为可检索、下载和用于下次编译的原稿。评论单独保存在草稿里。仅修改评论不会产生新原稿。

在「文档库」打开一份在线原稿，选中文字可直接加样式，输入 `/表格` 可插入表格。图片说明、单元格和带格式的文字都在原位置编辑。参见[所见即所得编辑](docs/collaboration.md#所见即所得编辑)。

浏览器使用 `y-websocket` 的 `WebsocketProvider`，Wiki 进程内运行 `ygo` 的 WebSocket 服务。见[协作协议、案例回写与本地验证](docs/collaboration.md)。

## 本地体验

1. 在「我的空间」创建空间，选择空白或产品支持、研发运维模板。页面类型、属性、内容板块都可继续编辑。先预览影响再保存，页面显示下次刷新才生效的净变化。
2. 在文档库创建文档或上传文件。也可以在设置里添加来源。在原稿上选取段落和目标类型，填写主题、属性和适用条件。按对象逐行指定成对的条件。段落被移动或改写后须核对其原文后再确认。
3. 执行全局刷新。打开知识页，点击引用对照当时的原稿。核验结果绑定条目、条件和证据。来源变化或冲突会让相关回答失去确定性。删除来源时，程序会检查独立支持、必填关系和链接。
4. 用检索词或截图查询。知识页与原稿分别排序并共享去重的引用。查询没有足够依据时保留候选供查证。只有 `authoritative=true` 的命中才适合作为所问条件下的确定结论。

## 脚手架和应用分工

[能力对照](docs/capabilities.md)说明生成边界与部署条件。[应用接线](src/internal/biz/architecture.go)把多路来源交给编译器，并确保审计沿用发布事务。

[Protobuf](proto/api/) 声明服务、角色、业务行为和六个只读工具。模板生成的 Go 和 TypeScript 端共享权限及类型。[应用绑定](schema/bindings/app.yaml) 声明 sqlc 数据源、任务、媒体鉴权及标准 HTTP 处理器挂载点。框架只提供通用扩展接口。[Wiki 业务](src/internal/biz/)管理蓝图、证据与发布，文档协作由标准库和 Yjs 生态组件承载。

[Agent 接入](src/cmd/mcp/main.go)使用官方 Go MCP SDK，根据同一接口目录经 Connect 访问已授权空间。见[部署和验证说明](docs/implementation.md)。

## 构建文档

构建文档站需要 pnpm 10。

编辑[产品规格](docs/product-spec.md)末尾的验收场景时，同时核对[回归入口](docs/v3/product-audit.md)。运行 `sh docs/acceptance.sh --write` 生成站点的验收表，再用 `task docs:check` 校验。已有验收编号保留。

用 `task docs:export` 导出单文件 Markdown 规格。

在本目录运行 `task docs:build`，然后用 `task docs:serve` 预览[开发文档](http://127.0.0.1:4321/)。公开版使用 `task docs:public` 和 `task docs:serve -- --public`。可用 `sf docs serve --out <构建目录> --port 4322` 指定目录和端口。
