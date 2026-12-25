# 使用指南

## 创建应用

以下命令从仓库根目录开始。先按[快速体验](../README.md#快速体验)准备环境。第 2 步创建默认项目，第 3 步展示可选的自定义布局。

```sh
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

## 内置 Multicall `protoc` 插件（可独立接入任意 `buf.gen.yaml`）

| 插件 | 作用 | 生成物 |
| :--- | :--- | :--- |
| `protoc-gen-go-errors/v3`（官方） | 读取 `(errors.code)` / `(errors.default_code)` | `*_errors.pb.go`（`Error*`、`Is*`） |
| `sf _plugin errors` | 补充官方注解无法表达的 `(sf.v1.error)` 元数据 | `*_error_helpers.pb.go`（`DefaultError*`，含 `i18n_key`/`retryable` metadata） |
| `sf _plugin policy` | 读取 `(sf.v1.method)` 与 `(sf.v1.field).pii` | `*_policy.pb.go`（自包含 Kratos 中间件：Auth/RBAC、限流、幂等重放、LRU+singleflight 缓存、超时、PII 脱敏审计日志） |
| `sf _plugin topology` | 读取 `depends_on`/`internal`/`deployment_unit`/事件 | `topology.mmd`（Mermaid）、`topology.json`（图与拓扑序）、`topology.c4`（LikeC4） |
| `sf _plugin template` | 读取 `opt: dir=<tmpl_dir>,go_module=...,db=...` | 按用户模板渲染项目级或 `__service__` 级代码/文档 |

错误枚举同时声明 Kratos 官方 `(errors.code)` 与 `(sf.v1.error)`：前者驱动官方 `protoc-gen-go-errors/v3` 生成标准构造函数，后者只提供默认消息、i18n key 与 retryable 元数据。`sfopts.EffectiveErrorStatus` 优先读取官方注解，兼容旧 schema 的 `(sf.v1.error).http_status`。完整选型对照见 [生态对照](ecosystem.md)。

## 字段校验（Protovalidate）

字段规则直接写在 Protobuf 上，使用生态标准的 `buf.validate` 注解，不在业务层手写格式校验。`sf generate` 会生成 `internal/server/validator_gen.go`：`NewProtoValidator()` 预编译全部公开 RPC 请求消息的规则，HTTP 与 gRPC 服务器在进入业务层前通过 Kratos `middleware/validate` 执行校验，失败返回 400（gRPC `InvalidArgument`）。必填仍沿用 AIP `google.api.field_behavior`。

```proto
import "buf/validate/validate.proto";

message Todo {
  string title = 2 [(buf.validate.field) = { string: { max_len: 200 }, ignore: IGNORE_IF_ZERO_VALUE }];
}

message GetTodoRequest {
  string id = 1 [
    (google.api.field_behavior) = REQUIRED,
    (buf.validate.field).string.uuid = true
  ];
}

message CreateTodoRequest {
  Todo todo = 1 [(google.api.field_behavior) = REQUIRED];
  option (buf.validate.message).cel = {
    id: "todo.create.title"
    message: "title must not be blank"
    expression: "has(this.todo) && this.todo.title.trim().size() > 0"
  };
}
```

`buf.yaml` 已声明 `buf.build/bufbuild/protovalidate` 依赖（`buf.lock` 固定版本），生成的项目直接依赖 `buf.build/go/protovalidate`。`ignore: IGNORE_IF_ZERO_VALUE` 用于允许部分更新的 message 字段留空；跨字段约束（例如「更新标题时不得为空」）用 message 级 CEL 表达。业务层只保留领域规则（状态迁移、权限、归属等）。

已有项目升级后，`sf generate` 会生成 `internal/server/validator_gen.go`；若 `internal/server/{server,http,grpc}.go` 仍是未注入 `protovalidate.Validator` 的旧骨架（自行确认未做自定义），删除后重新运行 `sf generate` 会按当前模板重建。

## 自定义 RPC 与流式调用

完整配置可参考 [Wiki 的应用绑定](../examples/wiki/schema/bindings/app.yaml)。在 `schema/bindings/app.yaml` 声明 `application: Application` 后，生成器将自定义 RPC 委托给 `biz.Application`。业务方法使用 `internal/biz/contracts/<服务名>` 中的 Go 类型。下表省略了接收者和包名前缀。

| RPC | 业务方法 |
| --- | --- |
| 一元 | `Echo(context.Context, *Frame) (*Frame, error)` |
| 服务端流 | `Watch(context.Context, *Frame, func(*Frame) error) error` |
| 客户端流 | `Upload(context.Context, func() (*Frame, error)) (*Frame, error)` |
| 双向流 | `Chat(context.Context, func() (*Frame, error), func(*Frame) error) error` |

流式 RPC 默认支持 gRPC。声明 `google.api.http` 后，Kratos 的 `protoc-gen-go-http` 会为服务端流生成 SSE，为客户端流和双向流生成 WebSocket。参见 [路由示例](../internal/codegen/testdata/streams/stream.proto)。接收回调返回 `io.EOF` 表示对端发送结束，发送错误应直接返回。示例见 [业务实现](../internal/codegen/testdata/streams/app.go) 和 [端到端测试](../internal/codegen/testdata/streams/roundtrip_test.go)。

Map 使用对应的 Go 键值类型。Oneof 每个分支用指针表示，全部为 nil 表示未选择，同时设置多个分支会返回错误。CRUD 持久化时，每个 Oneof 组使用与组名同名的 JSON 文本列，非字符串键值组合的 Map 使用对应字段的 JSON 文本列。请同步更新 SQL 迁移。

## 可选的独立文档服务

应用和文档分开启动。Todo 使用 `task docs:dev`，访问 [Todo 开发文档](http://127.0.0.1:8081/)。Wiki 使用 `task docs:build` 和 `task docs:serve`，访问 [Wiki 开发文档](http://127.0.0.1:4321/)。

`sf docs build` 先根据项目 Schema 生成带 frontmatter 的 Markdown 页面、`openapi.yaml` 和分层 LikeC4 架构模型，再生成 Astro Starlight 工程并执行 `pnpm install`、LikeC4 静态构建与 `astro build`，最后由 Astro 的 `starlight-openapi`（接口文档）、`astro-mermaid` 和 LikeC4（交互式架构图）完成构建。生成的 Markdown 覆盖：API 接口与数据模型、服务文档与 AI 上下文（Protobuf 描述符、`sf.v1` 选项与拓扑）、RBAC 策略矩阵、错误目录、领域事件目录、配置参考、PII 治理清单、数据库总览与逐表结构（隔离回放 Atlas 迁移）、架构拓扑。LikeC4 模型完全由 `(sf.v1.service)` / `(sf.v1.method)` 的 `deployment_unit`、`depends_on`、`internal`、`emits_events` 等选项生成，按部署单元分层并提供 System Context 与各部署单元内部视图，支持点击元素查看详情/文档链接和视图切换，无需手写 `.c4`。可在项目 `docs/site.yaml` 中声明自定义 Markdown 页面并指定分组。

其他项目使用 `sf docs build --dir <项目目录> --out <独立输出目录>`。构建时使用 Go、Buf、OpenAPI 插件、迁移回放工具以及 Node.js 22 + pnpm（Astro Starlight 依赖由随模板提供的 `pnpm-lock.yaml` 锁定；无缓存首次构建会安装依赖）。构建结果同时输出：

- 现代化 Astro Starlight 静态站点（Zinc/Obsidian + Teal 双色主题、顶部主导航、面包屑、一键复制 Markdown、cURL / grpcurl 示例选项卡、Mermaid 缩放与全屏预览、LikeC4 全宽画布）；
- AI / Agent 友好的纯净 Markdown 镜像（`/llms.txt`、`/llms-full.txt` 与逐页 `/raw/<slug>.md`），且内嵌 Go 文档服务支持 `Accept: text/markdown` 内容协商；
- 独立 Go 文档服务二进制 `docs` / `docs.exe`（默认仅监听本机，使用 `-addr` 修改监听地址；包含内部拓扑和表结构，无内置鉴权，请按访问范围部署）。

更新契约或迁移后重新构建。

## 数据库版本管理

数据库结构和数据变更统一手写在 `migrations/` 中，业务查询放在 `queries/` 中。独立项目使用 `internal/data/sql/`，Todo 示例使用 `examples/todo/schema/sql/`。已执行的迁移保持不变。新增脚本可以在同一版本内完成建表、历史数据转换和索引调整。

`sf generate` 在隔离库回放迁移，导出 `internal/data/sql/snapshot/schema.sql` 和 `schema.json`，sqlc 读取 SQL 快照。生成和校验均不更新迁移或校验和。SQLite 使用临时文件，PostgreSQL 和 MySQL 的快照需要 Atlas 可用的 Docker 开发库。

`sf dev` 启动前应用待执行版本。SQLite 默认使用配置文件中的数据库，支持 `KRATOS_DATABASE_SOURCE` 覆盖。其他数据库需将 `ATLAS_DATABASE_URL` 指向与应用相同的开发库。生产部署独立运行 `sf migrate status` 和 `sf migrate apply`，通过 `--url` 或 `ATLAS_DATABASE_URL` 指定数据库。应用本身不会修改数据库结构。旧库接入步骤见 [Todo 说明](../examples/todo/README.md)。

## 验证本仓库

```sh
task verify:all
(cd examples/wiki && task verify)
```
