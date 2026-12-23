# Schema-First CLI (`sf`) — Protobuf Extensions, `protoc` Plugins & Custom Kratos Layout

本项目参考 **go-kratos** 的设计理念，提供一套 **零自研运行时锁定** 的 Schema-First 工具链：

- **默认最佳实践**：内置官方 `go-kratos/kratos-layout` v3 结构（`api/`、`cmd/server/`、`configs/`、`internal/{conf,server,service,biz,data}`），数据层采用 **SQL + sqlc + Atlas**（`sqlite` / `postgres` / `mysql`），依赖注入采用 **Google Wire**。
- **自定义 Layout（Kratos 风格）**：支持 `sf new my-app -r <git-url|local-dir> -b <branch>` 拉取任意自定义布局仓库，自动重写 Go 模块路径；也可用 `sf template export --layout` 导出内置布局作为自定义起点。
- **自定义代码生成模板**：内置代码生成全部基于 Go `*.tmpl`（`templates/codegen/`）。通过 `sf template export` 导出到 `.sf/templates/` 即可覆盖任意生成文件；通过 `sf template init` 创建自定义模板目录，或在 `sf.yaml` 的 `codegen.custom` / `buf.gen.yaml` 中调用 `sf _plugin template`。
- **Protobuf 扩展与 `protoc` 插件**：提供 `third_party/sf/v1/options.proto`（随项目编译为自有的 `api/sf/v1/options.pb.go`，仅依赖 `google.golang.org/protobuf`，零依赖本仓库）：
  - `(sf.v1.service)`：domain、owner、summary、resource（自定义表名、软删除）、**`depends_on`**（服务/模块/数据库/外部存储）、**`deployment_unit`**、**`internal`**（进程内模块，禁暴露 HTTP/gRPC）、**`consumes_events`**
  - `(sf.v1.method)`：auth（public/permissions/roles）、rate_limit、cache、idempotent、audit_log、timeout_ms、**`emits_events`**
  - `(sf.v1.field)`：pii、filterable、sortable、immutable、column、sql_type、unique、index
  - `(sf.v1.error)`：http_status、message、retryable、i18n_key

## 内置 Multicall `protoc` 插件（可独立接入任意 `buf.gen.yaml`）

| 插件 | 作用 | 生成物 |
| :--- | :--- | :--- |
| `sf _plugin errors` | 读取 `(sf.v1.error)` 与枚举后缀 | `*_errors.pb.go`（`Error*`、`DefaultError*`、`Is*`，含 `i18n_key`/`retryable` metadata） |
| `sf _plugin policy` | 读取 `(sf.v1.method)` 与 `(sf.v1.field).pii` | `*_policy.pb.go`（自包含 Kratos 中间件：Auth/RBAC、限流、幂等重放、LRU+singleflight 缓存、超时、PII 脱敏审计日志） |
| `sf _plugin topology` | 读取 `depends_on`/`internal`/`deployment_unit`/事件 | `topology.mmd`（Mermaid）、`topology.json`（图与拓扑序）、`topology.c4`（LikeC4） |
| `sf _plugin template` | 读取 `opt: dir=<tmpl_dir>,go_module=...,db=...` | 按用户模板渲染项目级或 `__service__` 级代码/文档 |

## 体验 Todo 全栈示例（`examples/todo`）

[Todo](examples/todo/README.md) 作为独立应用使用已安装的 `sf`。在框架仓库根目录执行一次 `task install`（等价于 `go install ./cmd/sf`），确保 Go 的二进制目录在 PATH 中。更新框架源码后重新安装即可。

```powershell
cd examples/todo
sf doctor             # 按需执行 sf tools install
task generate
task dev              # http://localhost:8000/
```

另开终端进入同一应用目录，执行 `task docs:dev` 启动独立文档服务，或执行 `task docs:open` 查看离线文档。生成结果和开发数据库位于应用自己的 `out/` 下。旧版根目录的 `out/todo/data/todo.db` 不会自动同步。

## 快速开始

```powershell
# 1. 构建单二进制 CLI 并检查/安装工具链
task install
sf tools install
sf doctor

# 2. 使用默认最佳实践创建项目
sf new ../my-app --name my-app --module example.com/my-app --db sqlite

# 3. 或者参考 kratos 方式使用自定义 Layout 仓库/本地目录
sf template export --layout ../my-layout
sf new ../custom-app -r ../my-layout --module example.com/custom-app

# 4. 覆盖内置生成模板或创建自定义模板
cd ../my-app
sf template export                  # 导出内置 *.tmpl 到 .sf/templates/
sf template init .sf/custom-docs    # 初始化自定义模板目录

# 5. 新增资源、生成与验收
sf add resource article --fields "title:string,body:string,published:bool,views:int64"
sf migrate new create_articles
# 编辑 internal/data/sql/migrations/ 下新建的 SQL，定义 articles 表
sf migrate hash
sf migrate validate
sf generate
sf verify
```

## 可选的独立文档服务

应用目录中的 `task dev` 和 `sf generate` 不编译或启动文档站。需要文档时单独运行 `task docs:dev`，访问 [开发文档](http://127.0.0.1:8081/)。只构建可执行文件可运行 `task docs:build`。

`sf docs build` 先根据项目 Schema 生成带 frontmatter 的 Markdown 页面、`openapi.yaml` 和分层 LikeC4 架构模型，再生成 Astro Starlight 工程并执行 `pnpm install`、LikeC4 静态构建与 `astro build`，最后由 Astro 的 `starlight-openapi`（接口文档）、`astro-mermaid` 和 LikeC4（交互式架构图）完成构建。生成的 Markdown 覆盖：API 接口与数据模型、服务文档与 AI 上下文（Protobuf 描述符、`sf.v1` 选项与拓扑）、RBAC 策略矩阵、错误目录、领域事件目录、配置参考、PII 治理清单、数据库总览与逐表结构（隔离回放 Atlas 迁移）、架构拓扑。LikeC4 模型完全由 `(sf.v1.service)` / `(sf.v1.method)` 的 `deployment_unit`、`depends_on`、`internal`、`emits_events` 等选项生成，按部署单元分层并提供 System Context 与各部署单元内部视图，支持点击元素查看详情/文档链接和视图切换，无需手写 `.c4`。可在项目 `docs/site.yaml` 中声明自定义 Markdown 页面并指定分组。

其他项目使用 `sf docs build --dir <项目目录> --out <独立输出目录>`。构建时使用 Go、Buf、OpenAPI 插件、迁移回放工具以及 Node.js 22 + pnpm（Astro Starlight 依赖由随模板提供的 `pnpm-lock.yaml` 锁定；无缓存首次构建会安装依赖）。构建结果既写出静态站点，也把 Astro 的 `dist/` 嵌入独立 Go 文档服务，部署时只需要目标平台的 `docs` 或 `docs.exe`。默认仅监听本机，使用 `-addr` 修改监听地址。服务包含内部拓扑和表结构，无内置鉴权，请按访问范围部署。更新契约或迁移后重新构建。

## 数据库版本管理

数据库结构和数据变更统一手写在 `migrations/` 中，业务查询放在 `queries/` 中。独立项目使用 `internal/data/sql/`，Todo 示例使用 `examples/todo/schema/sql/`。已执行的迁移保持不变。新增脚本可以在同一版本内完成建表、历史数据转换和索引调整。

`sf generate` 在隔离库回放迁移，导出 `internal/data/sql/snapshot/schema.sql` 和 `schema.json`，sqlc 读取 SQL 快照。生成和校验均不更新迁移或校验和。SQLite 使用临时文件，PostgreSQL 和 MySQL 的快照需要 Atlas 可用的 Docker 开发库。

`sf dev` 启动前应用待执行版本。SQLite 默认使用配置文件中的数据库，支持 `KRATOS_DATABASE_SOURCE` 覆盖。其他数据库需将 `ATLAS_DATABASE_URL` 指向与应用相同的开发库。生产部署独立运行 `sf migrate status` 和 `sf migrate apply`，通过 `--url` 或 `ATLAS_DATABASE_URL` 指定数据库。应用本身不会修改数据库结构。旧库接入步骤见 [Todo 说明](examples/todo/README.md)。

## 验证本仓库

```powershell
task verify:all
```
