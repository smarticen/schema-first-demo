# Todo 全栈示例

在本目录运行 `task dev`，打开[应用](http://localhost:8000/)。Go 同端口提供页面与 API。`task generate` 会安装 npm 依赖，默认按 [Buf 生成计划](buf.gen.yaml)重建 Go 模块和 TypeScript SDK，再检查类型并用 Vite 构建页面。

[应用入口](src/cmd/server/main.go)调用 `bootstrap.Run(biz.Build, web.Files())`，接入[业务](src/internal/biz/todo.go)、[开发身份](src/internal/biz/principal.go)和[页面](src/web/index.html)。[src/go.mod](src/go.mod) 通过 `replace example.com/todo => ../out/todo` 引用生成模块。业务与测试只在 `src/` 维护，禁止手改 `out/todo/`。

[任务契约](proto/api/todo/v1/todo.proto)在 `file_arch.roles` 中声明 `reader` 与继承它的 `writer`。列表公开，读取详情需要 `todo:read`，写入需要 `todo:write`。[开发身份](src/internal/biz/principal.go)只给本机用户和有效令牌绑定 `writer`。插件为 Go 生成 Casbin 策略，为浏览器生成 CASL 规则。Todo 没有会话查询接口，页面默认由服务端判断每次受保护的请求。

[前端入口](src/web/src/main.tsx)调用生成的 `mountApp`，只扩展清单与详情。去掉 `views` 即可使用完整的默认页面，导航、路由和 Connect Query 由插件接线。[任务契约](proto/api/todo/v1/todo.proto)生成 `@gen/pages/Todo`。[清单页面](src/web/src/TodoList.tsx)复用 `TodoList`、`TodoDetail` 和 `TodoForm`，快速添加只显示标题，完整编辑还可修改备注和完成状态。筛选、进度和弹窗由应用控制。标题长度取自 Proto 校验选项，更新只发送有变化的字段及其掩码。

修改 Proto 后运行 `task generate`。开发页面用 `npm run dev`，单独检查页面和[类型反例](src/web/test/client.contract.ts)用 `npm run check`。`npm run build` 检查类型并将前端打包到 `src/web/dist/`。

Todo 是使用 `sf` 开发的独立应用。在框架仓库内，开发和验收命令默认运行当前源码。独立使用时请将 `sf` 加入 PATH，也可通过 `SF_BIN` 指定可执行文件。可以把本目录的源码单独复制到其他位置，无需保留框架源码。复制时保留 Git 跟踪的文件，排除本地数据库和编译产物。

## 启动应用

需要 Go、Node.js 22.13+（22 系列）或 24+、npm 和 `sf` 工具链。安装 Task 后可使用下列快捷命令。

```powershell
sf doctor           # 缺少工具时执行 sf tools install
task --list
task generate       # 重建 Go 模块、SDK 和页面
task dev            # sf dev，自动生成并执行待应用的迁移
```

打开 [我的清单](http://localhost:8000/)。gRPC 监听 9000。按 Ctrl+C 停止服务。只想启动时可以直接运行 `task dev`。

| 命令 | 用途 |
| --- | --- |
| `task lint` | 检查契约、迁移和分层 |
| `task verify` | 生成前后端代码、检查类型、运行测试并编译应用 |
| `task build` | 重建代码和页面，将 Todo 服务编译到 `bin/` |
| `task docs:build` | 独立生成文档并编译到 `out/todo-docs/` |
| `task docs:open` | 构建文档服务并在默认浏览器打开 http://127.0.0.1:8081/ |
| `task docs:dev` | 构建并启动 [独立文档服务](http://127.0.0.1:8081/) |

在第二个终端进入本目录运行 `task docs:dev`，即可同时使用业务和文档服务。也可以仅运行 `sf docs build` 并单独部署生成的 `docs.exe` 或 `docs`。`sf docs build` 会从 Schema 生成 Markdown 页面、`openapi.yaml` 和分层 LikeC4 架构模型，使用 Astro Starlight（`starlight-openapi`、`astro-mermaid`）与 LikeC4 CLI 经 `pnpm` 依赖构建出静态站点，再把 `dist/` 内嵌到独立 Go 文档服务；内容覆盖 API 接口、数据模型、服务文档、治理矩阵（RBAC、错误、事件、配置与 PII）、数据库总览与逐表结构、交互式 LikeC4 架构图和 AI 上下文，默认仅供本机访问。架构图从 Proto 选项自动生成并按部署单元分层，点击元素可查看详情与文档链接，无需手写 `.c4`。构建文档需要 Node.js 22 与 pnpm；部署产物只依赖生成的二进制或静态文件。修改契约、迁移或拓扑后重新构建文档。

## 本地数据

`sf dev` 默认使用 `data/todo.db`。若生成目录中仍有旧库，请先停服备份，再将备份恢复到新路径，或用 `KRATOS_DATABASE_SOURCE` 指定数据库的绝对路径。独立部署时先运行 `sf migrate apply`，用 `--url` 或 `ATLAS_DATABASE_URL` 指定目标库。应用二进制本身不会执行迁移。

## 源文件与生成结果

- `proto/api/`、`proto/conf/` 定义服务与配置。[应用绑定](schema/bindings/app.yaml)指定自定义的创建、更新和身份解析方法。
- `schema/sql/migrations/` 保存手写 SQL 和 `atlas.sum`。第一版建表，第二版添加部分索引，第三版通过建新表、复制数据和重建索引显式约束主键非空。
- `schema/sql/queries/` 保存 sqlc 命名查询。列表的 AIP 筛选和排序由 Go 动态构建。
- `out/todo/internal/data/sql/snapshot/` 保存回放后的 `schema.sql` 和 `schema.json`。SQL 快照只包含结构，供 sqlc 和测试使用。种子数据与回填逻辑由 Atlas 执行。

## 手写迁移

只编辑尚未应用的新脚本，结构变更和数据修复可以放在同一文件中。

```powershell
sf migrate new add_priority
# 编辑新建文件，审查 SQL 后更新校验和
sf migrate hash
sf migrate validate
sf migrate inspect
task verify
```

将新脚本与 `atlas.sum` 一起提交。历史迁移有误时增加修复版本。临时回放从空库开始，涉及旧数据的更新还应使用代表性数据验证。

## 已有开发库首次接入

先停止写入并备份数据库。只有旧库没有 Atlas 记录，且已确认结构和数据与某个版本一致时，才指定该版本为基线。Atlas 会跳过基线及之前的脚本，立即应用后续版本。以下例子适用于只有初始表、三个普通索引且尚无部分索引的旧版 Todo 库。若有空 ID，先处理这些记录。

```powershell
sf migrate apply --url sqlite://data/todo.db --baseline 20261223122455
sf migrate status --url sqlite://data/todo.db
```

全新数据库直接运行 `task dev`。已有 Atlas 版本记录的数据库会自动应用待执行版本，不需要再设置基线。


## 创建、审计与验证

`todo.v1.TodoService` 通过 `(sf.arch.v2.cell)` 声明数据库表与内部审计模块，通过 `(sf.arch.v2.port)` 声明 `todo.v1.TodoCreatedEvent`。Wire 注入共享的事件总线，Kratos 启停 `NewAuditSupervisor` 托管的单写者。审计模块没有对外路由。

- `sf dev` 的同源本机网页使用 `X-SF-Local: 1`。独立启动的服务默认拒绝受保护的请求，设置 `SF_TODO_TOKEN` 后可通过 Bearer 凭证调用。
- 插入成功才发布创建事件。审计只记录序号、任务 ID 和创建时间。邮箱有 256 个位置，等待入队最多 25 毫秒。进程内投递至多一次，丢弃时记录 `todo.audit_dropped`，已经提交的创建仍返回成功。需要可靠审计时可把待发送事件与任务写入同一个事务。

## 行为契约

[TodoService](proto/api/todo/v1/todo.proto) 的行为图跟踪单个任务 ID 的成功写入。创建时可以直接设为已完成。更新掩码不含 `completed` 时，编辑保持原状态。显式写入 `true` 或 `false` 分别对应 `UpdateTodo.complete`、`UpdateTodo.reopen`，重复写入同一值会回到原状态。软删除后该 ID 进入终态 `deleted`，后续读取、修改和再次删除均返回未找到。

[AuditService](proto/api/audit/v1/audit.proto) 的行为图跟踪同一审计实例实际处理的创建事件。首次处理后从 `empty` 进入 `nonempty`，后续处理保持 `nonempty`。投递失败不计入轨迹。新的审计实例从 `empty` 开始。

[行为测试](src/internal/behavior/behavior_test.go) 在临时 SQLite 库回放项目迁移，通过真实服务执行写入，读取提交后的行与审计记录，逐条核对生成的 Protobuf 描述符。测试覆盖全部声明的转换。并发与投递失败另由[审计测试](src/internal/biz/title_test.go)检查。

[Todo.lean](proofs/Todo.lean) 从描述符提取两张行为图，证明单个 ID 上的成功写入和单个审计实例处理的事件都符合声明。它还证明未选中的字段保持原值、创建信息不随更新变化，且审计顺序与收到的事件一致。Lean 证明针对文件中的程序模型。Go 测试对照真实执行，覆盖 10 条任务转移和 2 条审计转移。两者都不保证每次创建都能投递到审计模块。

[生产决策](proofs/decisions.json)关联两个 Go 函数。[独立规格](proofs/Rules.lean)和[一致性证明](proofs/Decisions.lean)要求创建成功且事件总线存在时才尝试通知，并验证审计序号按 UInt64 回绕。投递成功与否仍由运行环境决定。

安装 Elan 和当前版本的 `sf` 后，在本目录执行以下命令。第一条只检查模型和证明，第二条采集两条单任务轨迹和一条审计轨迹，证明全部 12 步都能在 Lean 程序中逐步重放，并检查 Go 和浏览器 SDK 的实际接线。审计由应用手写接线，工具会提示缺少生成的绑定。要保存证据或重新采样，请参照[复核步骤](../../formal/lean/README.md#验证应用)。

```sh
sf prove --require-behavior --refinement proofs/Todo.lean
sf verify --require-behavior --require-traces --refinement proofs/Todo.lean --decisions proofs
```

保留生成结果并检查并发行为时使用以下命令。

```sh
sf verify --out out/todo
go -C src test ./internal/behavior
go -C src test -race ./internal/biz/... -run TestAuditOnlyRecordsCommittedCreates
```
