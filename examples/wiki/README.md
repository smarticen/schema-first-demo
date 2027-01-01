# Ares Wiki

[产品规格](docs/product-spec.md) · [知识治理](docs/meta-schema.md) · [验收对照](docs/v3/product-audit.md) · [运行配置](docs/implementation.md) · [部署边界](docs/capabilities.md)

在本目录运行 `task dev`，打开 [Wiki](http://localhost:8000/)。需要 Go、Node.js 22、npm、Task 和 Atlas。开发环境默认使用本地收件箱。请勿公开开发端口。

## 运行组件

| 组件 | 职责 | 单独启动 |
| --- | --- | --- |
| [API](apps/api/) | 账号、空间、知识处理、检索和协作，管理数据库写入 | `task dev:api` |
| [Web](apps/web/) | 浏览、编辑、检索和管理页面，开发时把请求转发到 API | `task dev:web` |
| [Embedding](apps/embedding/) | 可选的图文向量推理服务，通过 LiteRT-LM 运行 EmbeddingGemma 2 | `task model:serve` |

前后端分开开发时，在两个终端分别运行 `task dev:api` 和 `task dev:web`。需要图文向量检索时，先启动推理服务，再用 `task dev:gemma` 启动带网页的 Wiki。[模型配置](docs/retrieval.md)列出了缓存路径、端口和超时选项。

## 服务与模块

[API 入口](apps/api/cmd/server/main.go)组装 [Kratos 服务](apps/api/internal/server/)和[工作区](apps/api/internal/biz/workspace.go)。[网页](apps/web/src/main.tsx)通过[服务契约](contracts/api/)调用 API。[OpenAPI](contracts/openapi.yaml)列出 HTTP 接口。

| 入口 | 负责的事 | 关键边界 |
| --- | --- | --- |
| [账号与空间](contracts/api/space/v1/space.proto) | 会话、角色和空间成员 | [授权](apps/api/internal/biz/permissions.go)依照当前凭证和资源所属空间检查请求 |
| [来源](contracts/api/source/v1/source.proto)与[连接器](apps/api/internal/connector/) | 读取原稿并追踪版本 | 遍历中断保留上次成功的内容，明确失权时停止交付 |
| [蓝图](contracts/api/metaschema/v1/metaschema.proto)与[刷新](contracts/api/refresh/v1/refresh.proto) | 保存目标结构、冻结输入、调度编译 | [流水线](apps/api/internal/biz/pipeline.go)合并同一空间的刷新请求 |
| [发布](apps/api/internal/biz/publication.go)和[审计](apps/api/internal/biz/architecture.go) | 将候选页面变成可见版本 | 进程内的单写者在提交前确认审计，失败时整批回滚 |
| [页面](contracts/api/wiki/v1/wiki.proto)与[检索](contracts/api/retrieval/v1/retrieval.proto) | 返回可见内容、证据与原稿 | [检索实现](docs/retrieval.md)遵循实时授权和来源状态 |
| [阅读清单](contracts/api/wiki/v1/reading_list.proto) | 在空间内收集页面和记录进度 | [清单用例](apps/api/internal/biz/reading_list.go)从会话确定成员，按当前发布结果返回标题和链接 |
| [协作编辑](docs/collaboration.md) | 共享编辑房间与持久化 | [实时服务](apps/api/internal/realtime/)通过 `/live/` 使用 WebSocket |

[应用业务](apps/api/internal/biz/)决定谁可以做什么、何时写入。[领域模块](apps/api/internal/domain/)提供状态转移、读写接口、后台任务和事务边界。[服务适配](apps/api/internal/service/)与[数据访问](apps/api/internal/data/)分别转换外部请求和存储结果。浏览器的[页面组件](apps/web/client/pages/)和[工作区](apps/web/src/app/KnowledgeBase.tsx)随应用维护。

## 开发与生成

`task build` 直接使用仓库中的绑定。更新绑定时准备 Buf 和 sqlc，执行 `task tools` 安装 Go 插件与 Wire，并将 Go 二进制目录加入 PATH。

| 修改 | 应用目录命令 | 更新范围 |
| --- | --- | --- |
| 协议或配置 | `task check:proto`、`task api` | 先与 HEAD 比较兼容性，可用 `BASE=origin/main` 指定基线。[Buf 计划](buf.gen.yaml)生成 Go 与前端绑定、OpenAPI |
| SQL | `task check:sql`、`task sql` | Atlas 回放 SQLite 迁移并核对 PostgreSQL 校验和。[sqlc](apps/api/sqlc.yaml)编译并生成查询方法，[本地工具](apps/api/tools/queries/)将 PostgreSQL 语句接到相同的查询接口 |
| [Wiki 规则、提示区块和起始内容](apps/api/schema/wiki/)、[解析器注册表](apps/api/internal/ingest/ingest.go) | `task catalog` | [应用模板](apps/api/tools/catalog/templates/)更新 [Go 规则](apps/api/internal/wikirules/)、[网页取值表](apps/web/client/wiki/)和 [Agent 参考](docs/agent/) |
| Go 依赖注入 | `task wire` | [启动接线](apps/api/internal/bootstrap/) |
| 日常业务与页面 | `task check` | 依次运行 `check:go`、`check:web` 和 `test:web`，使用已有绑定 |

`task generate:code` 依次运行前三项。更新时提交输入和对应生成文件。服务端策略、消息、页面、查询到业务对象的转换都由应用维护。全量检查用 `task verify`，浏览器测试用 `task test:browser`。

### 体验阅读清单

运行 `task dev` 后注册账号，打开「自然观察手册」的「天空观察 → 月相记录方法」。点右上角「加入阅读清单」，输入「周末阅读」并创建。再从侧栏进入「阅读清单」，添加「辨认云的形态」，勾选第一篇并刷新浏览器。应当保留「已读 1 / 2」，筛选「未读」只剩第二篇。删除清单不会删除知识页。

每名空间成员都能管理自己的清单。清单跨设备保存在服务端。同一篇文章可以在两份清单中分别标记进度。删除其中一份清单，另一份清单和浏览器中的星标收藏都应保留。成员被移出空间后，所属清单和进度随成员记录删除。详见[交互约定](docs/interaction.md)。

```sh
task check:resources
task test:browser -- reading-lists
```

### 新增 Actor 写入者

Wiki 的 [actor 模板](templates/languages/go/modules/actor/) 用于进程内串行写入且调用方必须等待结果的场景。现有发布审计使用这一约定。[框架](apps/api/internal/workers/writer.go)管理队列、取消、回执和停机。[应用](apps/api/internal/biz/architecture.go)提供写入函数，决定写入失败是否中止事务。

在 Wiki 根目录运行以下命令。`revision_log` 是预览用名称。实际接入时替换成业务名称并去掉 `--dry-run`。

```sh
sf template list --kind module --lang go
sf add module actor apps/api/internal/domain --lang go --name revision_log --add-missing --dry-run
```

| 文件 | 框架约定 | 发布审计实例 |
| --- | --- | --- |
| `*_command.go` | 定义一次写入需要的字段。发送方持有命令，返回前保持内容不变 | [AuditCommand](apps/api/internal/domain/audit_command.go) |
| `*_actor.go` | 注册到调用方传入的 `workers.Runtime`，返回有类型的发送函数 | [RegisterAuditWriter](apps/api/internal/domain/audit_actor.go) |
| `*_actor_test.go` | 调用[共享行为测试](apps/api/internal/domain/actor_contract_test.go)，检查取消、事务上下文、回执、错误和停机 | [TestAuditActor](apps/api/internal/domain/audit_actor_test.go) |

在 `Workspace.RegisterWorkers` 中先注册写入者，再注册依赖它的生产者。运行时逆序停机，先排空生产者。默认每个 Actor 同时处理一条命令，另有 64 个等待位置。队列满时等待或响应取消。处理器返回前释放对事务和命令的引用，失败消息不会自动重放。监督策略沿用审计的 60 秒内最多重启 5 次。

```sh
task check:go -- ./internal/domain ./internal/workers -run 'Actor|Worker' -count=1
task check:go -- ./tests/integration -run TestAuditFailureRollsBackPublication -count=1
```

新增写入者还要用实际调用方测试业务失败的后果。已有的[发布测试](apps/api/tests/integration/workspace_test.go)会使审计写入失败，并检查没有发布半成品。仓库根的 `task check:patterns` 只在临时副本添加 `revision_log`，正式应用没有注册该实例。

### 新增资源用例

先从用户操作确定要保护的行为。[阅读清单](apps/api/internal/biz/reading_list.go)复用已有的成员鉴权与版本检查，自己维护页面顺序、进度和可见性。阅读进度只属于当前清单，重复加入时保留已读状态和原顺序。移出后再加入时从未读开始，排在末尾。

UUID 主键的资源可以使用 [resource 模板](templates/languages/go/modules/resource/)。它提供用例、仓储接口和[参数保护测试](apps/api/internal/domain/resource_contract_test.go)入口。业务提供包含 `ID uuid.UUID` 的模型、`Err…InvalidArgument` 和仓储实现。下面的名字来自[临时测试输入](apps/api/tests/testdata/saved_filter/)。

```sh
sf add module resource apps/api/internal/domain --lang go --name saved_filter --add-missing --dry-run
```

Wiki 的[个人清单仓储](apps/api/internal/data/reading_list_records.go)按成员和空间隔离，并检查版本。已有代码可以独立修改，由[仓储测试](apps/api/internal/data/reading_list_records_test.go)、[接口测试](apps/api/tests/integration/reading_list_test.go)和[浏览器用例](apps/web/e2e/reading-lists.spec.ts)保护功能。改变共享导航、权限或检索时运行完整的 `task test:browser`。

### 从用例接到页面

1. 按[数据库说明](#数据库与运行)追加迁移。在[SQLite](apps/api/schema/sql/sqlite/migrations/002_reading_lists.sql)和[PostgreSQL](apps/api/schema/sql/postgres/migrations/002_reading_lists.sql)核对键和删除语义。清单的[页面关系查询](apps/api/schema/sql/queries/shared_reading_list_pages.sql)与清单列表查询分开。先运行 `task check:sql` 和 `task sql`。
2. 在[请求消息](contracts/api/wiki/v1/reading_list.proto)与[现有服务](contracts/api/wiki/v1/wiki.proto)定义契约，更新错误、[规则](apps/api/schema/wiki/rules.yaml)与[客户端错误映射](apps/web/client/resourceErrors.ts)。运行 `task check:proto`、`task api`、`task catalog`。
3. 在[事务](apps/api/internal/biz/reading_list.go)内复核会话成员权限，用 [MemberScope](apps/api/internal/domain/member_scope.go) 绑定空间、成员和版本。组装[专有仓储](apps/api/internal/data/reading_list.go)和[服务适配](apps/api/internal/service/reading_list.go)，接入依赖后执行 `task wire`。新建清单与首篇文章一起提交，页面不可见时整体回滚。
4. 明确[服务端策略](apps/api/api/wiki/v1/wiki_policy.go)、[结果交付检查](apps/api/internal/domain/application.go)、[Connect 路由](apps/api/internal/server/connect.go)和[浏览器权限](apps/web/client/sdk.ts)。在[工作区](apps/web/src/app/KnowledgeBase.tsx)挂载[阅读清单](apps/web/src/features/ReadingLists.tsx)，沿用目录搜索、账号核对和过期响应保护。
5. 执行 `task check:resources`，再用 `task test:browser -- reading-lists` 验证页面。新资源替换浏览器用例名。[接口测试](apps/api/tests/integration/reading_list_test.go)覆盖并发、撤权和来源撤回。[expectStableAfterReply](apps/web/e2e/workspaceSteps.ts)在服务端提交后暂缓响应，先执行另一标签页的删除或切换空间，再在放行响应前后运行同一个断言。

### 自动发现接入遗漏

`task check:resources` 依次检查迁移、协议兼容性、服务和客户端接入、网页类型及测试。可用 `BASE=origin/main` 指定协议基线。只排查接线时运行 `task check:bindings`，该步骤也在 `task verify` 中执行。

- [后端测试](apps/api/internal/server/bindings_test.go)从公开的服务描述出发，逐个核对 gRPC、Connect、HTTP 注解路由、请求验证、操作映射和策略。
- [跨端检查](apps/web/test/resources.ts)用 Buf 读取当前协议，将每条 RPC 的路径和输入输出类型与 Go 通过的子测试、浏览器 SDK 和策略对照。漏注册整项服务、跳过所选测试或客户端仍缺方法都会报错。
- [网页测试](apps/web/test/rpc-bindings.test.ts)把清单入口、查询方法与本空间读者权限一起核对。业务权限、页面入口和验收场景需要资源作者明确。接入其他资源时，在 `check:bindings` 的 Go 测试筛选和跨端检查的 `required` 中加入必跑测试，并增加相应页面断言。

### 新增来源连接器

在已有的 `connector` 包中添加一种来源，使用[本地 Go 模板](templates/languages/go/modules/connector/)创建指定名称的文件。

```sh
sf add module connector apps/api/internal/connector --lang go --name handbook --add-missing
```

新建连接器实现 `Connector.Walk`，默认返回 `ErrIncomplete`。按生成的模块说明实现分页读取，更新来源规则，并在 `client.connector` 中接入。脚手架仅用于创建模块。

### 新增文件解析器

同一来源可能包含多种文件。已有连接器能拿到字节，只缺格式支持时，在 [ingest](apps/api/internal/ingest/ingest.go) 添加解析器。示例命令都在 Wiki 根目录执行，先预览，确定名称后去掉 `--dry-run`。

```sh
sf add module parser apps/api/internal/ingest --lang go --name records --add-missing --dry-run
```

1. [模板](templates/languages/go/modules/parser/)创建符合 `Parser` 签名的处理函数和取消测试。输入由调用方持有。检查取消，设置 MIME，用 `d.add` 记录可稳定回查的原文位置。未实现或无法完整解析时返回错误。
2. 在 `ingest.formats` 注册扩展名。仅当内容完全由文件本身决定时设置 `selfContained`。运行 `task catalog` 同步网页上传选项。外部来源也按同一注册表识别文件，仍受各自的授权和抓取范围限制。
3. 用真实文件验证上传、检索和历史引用。参考[日志解析器](apps/api/internal/ingest/event_log.go)和[替换测试](apps/api/tests/integration/event_log_test.go)。改变既有格式解析结果时还应评估 `ingest.Revision` 和存量文件重处理。

在文档库上传 UTF-8 的 `.log`、`.jsonl` 或 `.ndjson`。文件上限 12 MiB，最多 10,000 条非空记录。空行不创建记录，原文位置仍按文件行号计算。后两种格式每个非空行须为一个合法的 JSON 值。错误会指出行号并中止替换。

### 新增提示区块

沿用现有文本编辑、撤销和协作行为，只增加提示含义时，用[区块模板](templates/languages/yaml/modules/callout/)。表格、待办等需要独立数据结构或交互的区块仍有各自的实现。

```sh
sf template list --kind module --lang yaml
sf add module callout apps/api/schema/wiki/callouts --lang yaml --name notice --purpose "标明适用范围" --add-missing --dry-run
```

参照[提示](apps/api/schema/wiki/callouts/hint.yaml)和[警告](apps/api/schema/wiki/callouts/warning.yaml)填写名称、搜索别名、菜单说明、样式和快捷键。`kind` 写入 Yjs 文档，发布后须保持兼容。运行 `task catalog` 校验定义并生成编辑器选项和服务端快照格式。原有 `>` 加空格仍生成提示。输入 `/警告`、`/warning` 或 `!!` 加空格创建警告，完整保存后引用中也能看到警告标记。

两类扩展的验证入口如下。

```sh
task catalog
task check
go -C apps/api test ./tools/catalog ./tests/integration -run 'Test(Callout|EventLog)'
task test:browser -- --grep 扩展验证
```

## 数据库与运行

默认使用 `data/wiki.db`。指定 SQLite 文件时，设置 `KRATOS_DATABASE_SOURCE` 为普通文件路径。使用 PostgreSQL 时，先准备开发库和具有建表、建函数权限的账号。

```sh
export KRATOS_DATABASE_DRIVER=postgres
export KRATOS_DATABASE_SOURCE='postgres://localhost:5432/wiki_dev?sslmode=disable'
task dev
```

两种数据库分别维护 [SQLite 迁移](apps/api/schema/sql/sqlite/migrations/)和 [PostgreSQL 迁移](apps/api/schema/sql/postgres/migrations/)。`task migrate` 按驱动选择一个目录。切换连接不会迁移数据。新增迁移时在各方言目录追加文件并执行 `atlas migrate hash --dir file://apps/api/schema/sql/<方言>/migrations`。查询放在[共享目录](apps/api/schema/sql/queries/)与各方言的 queries 目录。

集成测试默认使用临时 SQLite。可设 `WIKI_TEST_DATABASE_URL` 为独立的 PostgreSQL 测试库 URL，账号需有创建 schema 的权限。并发排查可运行 `go -C apps/api test -race ./tests/integration ./internal/biz`。

开发环境之外通过 `KRATOS_HTTP_TIMEOUT` 和 `KRATOS_GRPC_TIMEOUT` 设定超时。

## 知识治理与应用测试

[治理规则](docs/meta-schema.md)区分未知与不限、共同证据与可替代证据、演进中的缺项，以及撤权前后的交付条件。答复依赖稳定的主题身份、完整的声明集合、可靠的修订标识和当前授权。接入外部来源时需核实这些前提。

修改治理规则时，补充相应业务场景的回归测试。[事实判定测试](apps/api/tests/integration/facts_test.go)核对检索范围之外的反证、条件和完整证据组。[蓝图测试](apps/api/tests/integration/blueprint_test.go)覆盖清单重排、跨类型迁移及问题含义的保持。更多用例见[验收对照](docs/v3/product-audit.md)。

[工作区测试](apps/api/tests/integration/workspace_test.go)在临时 SQLite 库检查提交和回滚。[刷新测试](apps/api/tests/integration/refresh_progress_test.go)核对中断恢复、重试和已提交批次。各项业务规则可按下表核实。

| 服务或模块 | 业务场景 | 观测依据 |
| --- | --- | --- |
| [SpaceService](contracts/api/space/v1/space.proto)、[MetaSchemaService](contracts/api/metaschema/v1/metaschema.proto)、[WikiService](contracts/api/wiki/v1/wiki.proto) | 一个空间、蓝图或页面的创建、更新、软删除 | 独立数据库连接读取提交后的字段、乐观锁版本与删除标记 |
| [SourceService](contracts/api/source/v1/source.proto) | 一个来源的创建、首次同步、增量跳过和强制同步 | 返回的同步数量、游标和持久化快照。强制同步同一内容时游标可以不变 |
| [RefreshService](contracts/api/refresh/v1/refresh.proto) | 一个任务从运行到成功、部分完成或失败 | 检查刷新回执、已提交的批次和仍需重试的事项 |
| [编译](apps/api/internal/biz/pipeline.go) | 一次编译事务的提交或回滚 | 页面、发布指针和审计记录。增量刷新可以正常提交且修改页数为零 |
| [发布审计](apps/api/internal/biz/architecture.go) | 一个空间首次和后续提交的发布审计 | 已提交的发布记录数量及其对应的任务 ID。回滚不增加记录 |
| [RetrievalService](contracts/api/retrieval/v1/retrieval.proto) | 单次成功查询命中或未命中 | 对同一关键词在回滚后、提交后分别搜索，核对结果数和摘录 |

### 关键业务决策

下表列出八个影响写入、发布和检索的判断。这些判断假设输入字符串采用有效的 UTF-8 编码，游标、蓝图修订和提交状态来自对应的业务操作。解析、权限、事务与并发行为由应用测试核对。

| 业务 | Go 函数 | 决策规则 |
| --- | --- | --- |
| Space | [requiresCron](apps/api/internal/biz/space.go) | 空日程和 `manual` 跳过 Cron 解析，其余日程必须解析 |
| MetaSchema | [validInstancePolicy](apps/api/internal/biz/meta_schema.go) | 默认值与空白处理后，`free` 允许空清单，`suggested` 和 `strict` 需要非空清单，其余策略拒绝 |
| Wiki | [createPageVersion](apps/api/internal/biz/publication.go) | 同一身份首次发布才创建页面。原稿修订沿用已有实体或事件页面 |
| Source | [skipSync](apps/api/internal/biz/pipeline.go) | 仅当增量同步且游标相同时跳过写入 |
| Compiler | [reusePublication](apps/api/internal/biz/projection.go) | 仅当增量刷新且游标、蓝图版本都未变化时复用发布结果 |
| Audit | [mayRecordPublication](apps/api/internal/biz/pipeline.go) | 没有失败项才能尝试写入发布审计，事务回滚时没有可见记录 |
| Refresh | [refreshStatus](apps/api/internal/biz/pipeline.go) | 中断且未提交时记为失败。有已提交批次后中断，或仍有待办时记为部分完成 |
| Retrieval | [searchLimit](apps/api/internal/biz/actions_retrieval.go) | 请求 0 时取默认值 10，1 至 100 保持原值，其他值用 0 标记拒绝 |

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

## 更新产品文档

修改[产品规格](docs/product-spec.md)的验收场景时，同步更新[回归入口](docs/v3/product-audit.md)。在本目录运行 `sh docs/acceptance.sh --write` 更新场景清单，`task docs:check` 检查引用。
