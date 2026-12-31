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
| [协作编辑](docs/collaboration.md) | 共享编辑房间与持久化 | [实时服务](apps/api/internal/realtime/)通过 `/live/` 使用 WebSocket |

[应用业务](apps/api/internal/biz/)决定谁可以做什么、何时写入。[领域模块](apps/api/internal/domain/)提供状态转移、读写接口、后台任务和事务边界。[服务适配](apps/api/internal/service/)与[数据访问](apps/api/internal/data/)分别转换外部请求和存储结果。浏览器的[页面组件](apps/web/client/pages/)和[工作区](apps/web/src/app/KnowledgeBase.tsx)随应用维护。

## 开发与生成

`task build` 直接使用仓库中的绑定。更新绑定时准备 Buf 和 sqlc，执行 `task tools` 安装 Go 插件与 Wire，并将 Go 二进制目录加入 PATH。

| 修改 | 应用目录命令 | 更新范围 |
| --- | --- | --- |
| 协议或配置 | `task api` | [Buf 计划](buf.gen.yaml)生成 Go 与前端绑定、OpenAPI |
| SQL | `task sql` | [sqlc](apps/api/sqlc.yaml)产生查询方法，[本地工具](apps/api/tools/queries/)将 PostgreSQL 语句接到相同的查询接口 |
| [Wiki 规则和起始内容](apps/api/schema/wiki/) | `task catalog` | [应用模板](apps/api/tools/catalog/templates/)更新 [Go 规则](apps/api/internal/wikirules/)、[网页取值表](apps/web/client/wiki/)和 [Agent 参考](docs/agent/) |
| Go 依赖注入 | `task wire` | [启动接线](apps/api/internal/bootstrap/) |
| 日常业务与页面 | `task check:go`、`task check:web`、`npm --prefix apps/web test` | 直接使用仓库里的源码 |

`task generate:code` 依次运行前三项。更新时提交输入和对应生成文件。服务端策略、消息、页面、查询到业务对象的转换都由应用维护。全量检查用 `task verify`，浏览器测试用 `task test:browser`。

### 新增来源连接器

在已有的 `connector` 包中添加一种来源，使用[本地 Go 模板](templates/languages/go/modules/connector/)创建指定名称的文件。

```sh
sf add module connector apps/api/internal/connector --lang go --name handbook --add-missing
```

新建连接器实现 `Connector.Walk`，默认返回 `ErrIncomplete`。按生成的模块说明实现分页读取，更新来源规则，并在 `client.connector` 中接入。脚手架仅用于创建模块。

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
