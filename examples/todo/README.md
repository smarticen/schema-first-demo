# Todo 全栈示例

在本目录运行 `task dev`，打开 [应用](http://localhost:8000/)。前端由 Go 同端口提供。只生成代码时运行 `task generate`。

直接在 `out/todo/internal/biz/` 和 `out/todo/internal/service/` 中维护业务和测试。Git 保留已选的实现，新增手写文件用 `git add -f <文件>` 单独纳入。前端入口为 `web/index.html`。请勿整体清空 `out/todo/`。

Todo 是使用 `sf` 开发的独立应用。安装 `sf` 并将它加入 PATH 后，在本目录执行下列命令。可以把本目录的源码单独复制到其他位置，无需保留框架源码。复制时保留 Git 跟踪的文件，排除本地数据库和编译产物。

## 启动应用

需要 Go 和 `sf` 工具链。安装 Task 后可使用下列快捷命令，也可直接运行对应的 `sf` 命令。

```powershell
sf doctor           # 缺少工具时执行 sf tools install
task --list
task generate       # sf generate
task dev            # sf dev，自动生成并执行待应用的迁移
```

打开 [我的清单](http://localhost:8000/)。gRPC 监听 9000。按 Ctrl+C 停止服务。只想启动时可以直接运行 `task dev`。

| 命令 | 用途 |
| --- | --- |
| `task lint` | 检查契约、迁移和分层 |
| `task verify` | 在临时目录生成、测试并编译 |
| `task build` | 生成并编译独立业务服务到 `out/todo/bin/` |
| `task docs:build` | 独立生成文档并编译到 `out/todo-docs/` |
| `task docs:open` | 构建文档服务并在默认浏览器打开 http://127.0.0.1:8081/ |
| `task docs:dev` | 构建并启动 [独立文档服务](http://127.0.0.1:8081/) |

在第二个终端进入本目录运行 `task docs:dev`，即可同时使用业务和文档服务。也可以仅运行 `sf docs build` 并单独部署生成的 `docs.exe` 或 `docs`。`sf docs build` 会从 Schema 生成 Markdown 页面、`openapi.yaml` 和分层 LikeC4 架构模型，使用 Astro Starlight（`starlight-openapi`、`astro-mermaid`）与 LikeC4 CLI 经 `pnpm` 依赖构建出静态站点，再把 `dist/` 内嵌到独立 Go 文档服务；内容覆盖 API 接口、数据模型、服务文档、治理矩阵（RBAC、错误、事件、配置与 PII）、数据库总览与逐表结构、交互式 LikeC4 架构图和 AI 上下文，默认仅供本机访问。架构图从 Proto 选项自动生成并按部署单元分层，点击元素可查看详情与文档链接，无需手写 `.c4`。构建文档需要 Node.js 22 与 pnpm；部署产物只依赖生成的二进制或静态文件。修改契约、迁移或拓扑后重新构建文档。

## 本地数据

默认开发库为 `out/todo/data/todo.db`，请定期备份数据。已有旧库时先停止写入并备份，再将数据库放到该路径。独立部署时先运行 `sf migrate apply`，应用二进制本身不会执行迁移。

## 源文件与生成结果

- `schema/api/`、`schema/conf/` 定义服务与配置。`web/index.html` 嵌入 Go 服务，与 API 同源。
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
sf migrate apply --url sqlite://out/todo/data/todo.db --baseline 20261223122455
sf migrate status --url sqlite://out/todo/data/todo.db
```

全新数据库直接运行 `task dev`。已有 Atlas 版本记录的数据库会自动应用待执行版本，不需要再设置基线。


## 服务拓扑

- 公开服务 `todo.v1.TodoService` 通过 `(sf.v1.service).depends_on` 声明依赖 `db:todos` 与进程内模块 `audit.v1.AuditService`，通过 `(sf.v1.method).emits_events` 声明事件 `todo.v1.TodoCreatedEvent`。
- 进程内模块 `audit.v1.AuditService` 标记 `internal: true`，消费 `todo.v1.TodoCreatedEvent`，不暴露 HTTP/gRPC 接口，由 Google Wire 自动注入到 `TodoUsecase`。
