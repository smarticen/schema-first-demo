# 使用指南

[只使用 Buf 与独立插件](buf.md)可从应用自己的 Proto 生成完整项目。以下章节介绍 `sf` CLI 工作流，包括增量文件管理、迁移与开发服务器。

## 选择目标

`sf new` 默认只创建 `sf.yaml` 和空的 `proto/api/`。写入契约后，`sf generate` 生成应用，`sf dev` 还会构建并启动。默认目标为 Go。`fullstack` 生成 Go 服务和 TypeScript SDK，`typescript` 生成 Node.js 服务和客户端。两者的默认布局都提供 React 页面。

从仓库根目录安装 CLI，然后创建一个空项目。

```sh
go install ./cmd/sf
sf tools install
sf new ../my-app --target fullstack
```

在 `../my-app/proto/api/` 定义服务，或在 `../my-app/proto/model/` 定义资源。写好 Proto 后执行以下命令。

```sh
sf lint -d ../my-app
sf generate -d ../my-app -o ./out/my-app
sf dev -d ./out/my-app
```

已有项目可以跳过 `sf new`。两个仓库示例的入口见[快速体验](../README.md#快速体验)。

### 启动、身份和配置

| 场景 | 设置 |
| --- | --- |
| 开发用 Go | `KRATOS_HTTP_ADDR` 默认 `127.0.0.1:8000`，`KRATOS_GRPC_ADDR` 默认 `127.0.0.1:9000`，`KRATOS_DATABASE_SOURCE` 覆盖 SQLite 文件。 |
| 开发用 Node | `SF_HOST` 默认 `127.0.0.1`，`PORT` 默认 `8000`。可选 `SF_HTTP2_PORT` 提供 h2c 监听，供支持上传流的客户端使用。 |
| [Todo](../examples/todo/)网页 | `sf dev` 默认开启 `SF_DEV_LOCAL=1`。写操作要求本机直接访问并携带 `X-SF-Local: 1`，或提供有效的 `Authorization: Bearer …`。`SF_DEV_LOCAL=0` 可关闭开发身份，`SF_TODO_TOKEN` 配置演示令牌。 |
| CRUD 网页 | 读取和写入均需权限。`sf dev` 支持同源本机直接访问。示例令牌由 `SF_API_TOKEN` 设置。有[角色模型](buf.md#角色授权)时用 `SF_API_ROLES` 绑定角色，未绑定则没有默认授权。未建模角色时保留原有按服务授予读写权限的行为。Node 的所有资源共用 `../data/resources.db`（相对服务工作目录），可用 `SF_DATABASE` 指定其他 SQLite 文件。 |
| 自定义服务 | Go 在 `internal/server/hooks.go` 或应用绑定中实现认证与作用域检查。通用 Node 配置接受 `SF_API_TOKEN`、`SF_API_PERMISSIONS`、`SF_API_ROLES`、`SF_API_SCOPES`，列表用逗号分隔。可替换为 `authenticate(ctx)`。新增服务的权限须显式授予。 |

不要将本地开发身份用于公网或代理部署。上线前接入真实身份提供方、TLS 和密钥管理，限制数据库访问。Node 部署需保留 `web/.build`、`web/dist`（有网页时）及工作区依赖，在 `web/` 运行 `node .build/server/main.js`。Go 全栈构建把静态文件嵌入二进制，运行时仅需服务、配置与数据依赖。

## 项目布局

框架沿用 [Go 模块布局](https://go.dev/doc/modules/layout)的 `cmd/` 与 `internal/` 分工。`cmd/sf/` 是程序入口，`internal/` 包含 CLI、模型解析、插件、模板生成和校验。[proto/](../proto/) 放协议与测试输入，[gen/go/](../gen/go/) 放框架绑定。修改框架契约后运行 `task proto:generate` 和 `task proto:check`。后者还会校验缺失、过期、多余的绑定与散落的协议文件。

每个应用有独立的协议根目录。资源消息放入 `proto/model/`，自定义服务和选项放入 `proto/api/`。已有协议可以直接生成应用，无需先执行 `sf new`。

| 相对目录 | 用途 |
| --- | --- |
| `proto/model/<包>/v1/` | 资源与关系声明，自动生成 `proto/api/` 下的 CRUD 契约 |
| `proto/api/<领域>/v1/` | 应用服务、消息、事件、错误和架构声明 |
| `proto/conf/` | Go 应用配置协议，可按需提供 `conf.proto` |
| `proto/third_party/` | 引用的共享协议。`sf/arch/v2/arch.proto` 和 `errors/errors.proto` 由 CLI 提供 |
| `buf.gen.custom.yaml`、`tools/` | [应用自有插件](#应用自己的-protoc-插件)的 Buf 计划与本地工具 |
| `schema/` | 纯模型的 SQL、业务绑定、模板与覆盖文件，按需创建 |
| `api/`、`internal/conf/` | Go 应用生成的 Protobuf 绑定 |
| `cmd/server/`、`internal/` | Go 入口、装配、服务、用例和适配器 |
| `web/src/`、`web/server/` | 前端和 Node 端实现，`gen/` 子目录由工具管理 |

Buf 模块根会从导入路径中移除。例如 `proto/api/stock/v1/stock.proto` 的导入名是 `stock/v1/stock.proto`。共享文件按依赖解析，外部 Go 消息还需要可导入的 Go 实现和 `go_package` 或映射。希望同时为某服务生成本地处理器时，把服务放进 `proto/api/`。仅导入的远端服务通过本项目的 `file_arch.manifest.topology.channels` 声明远程传输。

Todo 和 Wiki 的应用入口在 `src/cmd/server/main.go`，业务和页面在 `src/internal/` 和 `src/web/`，Wiki 的集成测试在 [src/integration/](../examples/wiki/src/integration/)。在各应用根目录执行 `task generate` [重建 Go 模块、TypeScript SDK 和页面](buf.md#从源码重建-todo-和-wiki)。前端开发用 `npm run dev`，完整验收用 `task verify`。`task dev` 的开发库默认为各应用的 `data/<应用名>.db`。

裸 Protobuf 模块可直接作为 CLI 输入。定制布局时，用 `sf template export --layout --target fullstack ../layout` 导出基线并调整 Buf 插件与映射。运行 `sf generate`、`sf lint --breaking --strict-auth` 和 `sf verify`。兼容性检查需要 Git HEAD 中已有 API，比较时忽略仅来自依赖的差异。

## 建立第一个业务资源

紧凑模型中的每个顶层资源消息使用 `google.api.resource` 声明类型。保留 `id`、`created_at`、`updated_at`、`status` 和编号 10001 至 10004 给生成器。用 `google.api.field_behavior` 声明必填，用 `buf.validate` 约束值域。更新时 `update_mask` 指定改动字段。

只在明确需要一份起始 CRUD 契约时使用 `sf new --resource`。已有完整服务也可按标准五个 CRUD 方法与更新掩码约定，在 `cell.meta` 中声明 `sf.starter = crud`。普通 RPC 生成接口和处理器初稿，由应用实现业务行为。

### 变更资源的存储类型

SQLite 项目用 `__sf_resource_types` 区别具有相同物理存储类型的 Protobuf 字段。修改已有字段前检查数据转换、类型登记和 API 兼容性。托管应用的自动迁移范围见[模型演进](buf.md#字段编号与数据回填)。手写 SQL 通过[版本化迁移](#go-数据库版本管理)维护。

## 多资源应用

资源放在 `proto/model/` 下，可分布于多个文件。生成器按完整资源类型解析引用，自动生成 API、SQL、页面及关联查询。

| 关系或需求 | Proto 写法 | 生成行为 |
| --- | --- | --- |
| 一对多 | 子记录上的 `string` 字段使用 `(google.api.resource_reference).type`，填写目标资源完整类型 | 以目标 ID 建索引并校验。详情可双向跳转、筛选和新增，子表单预填父记录 |
| 必填或可清空 | 加 `(google.api.field_behavior) = REQUIRED` 或省略该项 | 必填引用须存在。可选关系用空串清除。可选自引用和可选回边可以稍后绑定 |
| 一对一 | 在引用上加 `(sf.arch.v2.field_contract).unique = true` | 一个目标最多对应一条有效记录，未绑定的可选引用可以重复 |
| 多对多 | 声明中间消息，包含两条必填引用。在 `type_contract.crud` 中写 `unique_together: ["project_id", "member_id"]` | 生成可编辑的关联资源。可附加角色等字段，相同组合只能建立一次，解除后可重建 |
| 界面 | `crud.title`、`crud.display_field`、`field_contract.meta` 中的 `label` | 生成导航、列表、详情、表单和选择器。展示字段使用普通字符串，链接仍采用稳定 ID |

资源的 `type` 按完整名称精确匹配，末段与消息名一致。引用限定为本应用内的 UUID 字符串。内置关系不解析分层路径、通配类型或外部服务。每个消息可以声明 `string`、`bool`、`int32`、`int64`、`uint32`、`uint64`、`float`、`double`、`google.protobuf.Timestamp` 单值字段。关联是否可为空由 `REQUIRED` 决定。紧凑模型不接受 `optional` 关键字、嵌套类型、集合、枚举或自定义 RPC。需要这些能力时可在 `proto/api/` 另写显式服务。

`sf _plugin crud` 为每个资源生成五个 RPC 和一份错误契约。原始字段号、保留区间、校验和显示选项保留。生成器会拒绝未知目标、重复表、全必填循环和无效联合键。数据库在写入时检查引用，软删除仍被引用的父记录返回 `409 REFERENCE_IN_USE`，重复关联返回 `409 REFERENCE_DUPLICATE`，缺失目标返回 `400 REFERENCE_MISSING`。删除不会级联。

### PostgreSQL 和 MySQL 的增量迁移

选择 `--db postgres` 或 `--db mysql`。修改 Proto 后仍使用同一份输出目录。以下命令以 PostgreSQL 为例。

```sh
app=out/my-app-pg
sf generate -d ../my-app --target fullstack --db postgres -o "$app"
# 变更模型后
sf migrate diff -d "$app" --source ../my-app --dry-run
sf generate -d ../my-app --target fullstack --db postgres -o "$app"
```

直接维护生成应用里的 `proto/model/` 时省略 `--source`，用 `sf generate -d "$app"` 同步。`sf migrate diff` 去掉 `--dry-run` 可单独追加迁移。`sf lint` 只预演，`sf generate` 和 `sf verify` 会写入输出目录，均不会连接部署库执行迁移。`sf verify` 的数据库集成测试仅使用显式指定的测试连接。

- 生成器将描述符投影为[目标表结构](../templates/codegen/sql/resource_server.sql.tmpl)。[Atlas](https://atlasgo.io/versioned/diff) 在[隔离开发库](https://atlasgo.io/concepts/dev-database)中比较现有历史和目标，再回放候选版本。无差异时不会新建版本。提交 `internal/data/sql/migrations/`、`atlas.sum` 和同级的 `crud-model.json`，保留既有历史。`snapshot/` 由回放生成。重建一个空输出目录只会产生新的初始版本。
- 新表、可安全追加的字段和可选引用可自动规划。引用的有效值由数据库生成，复合外键要求目标存在且处于启用状态。软删除子记录后相关键失效，允许重新建立关联。表单、别名、查询、服务和前端 SDK 共用同一模型。
- [按编号演进](buf.md#字段编号与数据回填)支持同号重命名、安全的整数放宽，以及在 Proto 里声明常量或来源编号进行回填。已有托管历史必须包含完整的 `crud-model.json` 和字段编号。删除表或字段、改变已有引用目标等需要评审，不能自动部署。对于不兼容的类型转换或需要自定义数据转换的情况，可以用 `sf migrate new <name>` 追加数据转换并在副本回放。审核后同步 `crud-model.json`，运行 `sf migrate hash` 和 `sf migrate validate`。数据库结构相同也不能自动决定 `uint64` 与 `int64` 的历史值含义。已有手写历史不会自动接管。缺失或损坏的校验和必须先恢复。
- `.sf/crud-layers.json` 记录由 Go 生成器维护的初始业务层、查询和测试。提交这份清单。未手改的文件会随模型刷新。若本地修改与新模板冲突，先保留修改，生成新版本后再合并。自定义业务优先放在独立文件。
- 非空表增加唯一约束前应排查重复记录。隔离回放无法预知生产数据、锁等待和大表重建时间。生产发布前在副本演练，审查 SQL、备份并按发布窗口显式执行 `sf migrate status -d "$app"` 和 `sf migrate apply -d "$app"`。`sf dev` 会直接迁移开发库。

开发时用 `ATLAS_DATABASE_URL` 指定迁移库。Go 用 `KRATOS_DATABASE_SOURCE`，Node 用 `SF_DATABASE_URL`，均须指向同一开发库。

### 在已有应用新增资源

新增消息后重复原生成命令，保持目标、源目录和 `--out` 不变。PostgreSQL 和 MySQL 使用上面的 Atlas 流程。在 Go 或全栈 SQLite 项目中，纯模型可以增加表、普通可选列和可选引用。生成器对照历史重建旧模型，核对迁移与类型登记，使用 Atlas 比较列结构，并补齐 SQLite 的引用触发器。自定义 SQL、重解释旧列和需要回填的变更仍需手工迁移。Node 的 SQLite 布局由工作线程创建新表，已有表加列仍需手动升级。

同一项目可以同时使用 `proto/model/` 与手写的 `proto/api/`。只编辑源模型，避免修改带生成标记的 API。使用相同 `--out` 重新生成会检查文件归属，本地修改过的契约会触发冲突提示。Go 已有迁移和应用维护的业务文件不会被覆盖，调整已部署的表或约束时需[审阅迁移](#变更资源的存储类型)。可用 `sf lint --breaking` 对比 Git HEAD 展开后的 API。

## 检查模型

`sf plan --dir ../my-app --format json` 预览公开处理器、目标能力和已配置的预设。它不验证实现，详见[履约样例](architecture-composition.md#运行履约样例)。`sf lint` 检查契约、依赖、拓扑和分层。使用 `sf verify` 做生成、测试和编译。并发单元和数据流水线见 [Pipeline](pipeline.md)。

## 应用自己的 protoc 插件

在 `proto/api/` 声明自定义 Protobuf 选项，再在业务契约中导入。`proto/model/` 也能按同样路径导入这些选项。CRUD 插件会把资源消息和字段上的标注保留到生成的 API，供应用根目录 `buf.gen.custom.yaml` 中的插件读取。

应用自有的本地插件可以放在 `tools/` 下。在 `buf.gen.custom.yaml` 中声明调用方式和独立输出目录。

```yaml
version: v2
plugins:
  - local: [go, -C, tools/protoc-gen-custom, run, .]
    strategy: all
    out: gen/custom
```

- `sf generate`、`sf dev` 和 `sf verify` 在编译应用前执行一次计划。全栈也只执行一次。未提供计划时跳过。
- 默认输入是当前应用的 API 描述符，包含 `proto/model/` 展开的 CRUD 契约。只有 API 入口进入 `FileToGenerate`，导入的定义仍可解析。只为独立协议生成代码时，可在计划中指定 Buf v2 的 `inputs`，例如 `inputs: [{directory: proto/events}]`。
- 本地命令和显式输入路径相对于应用源目录解析。插件的 `out` 相对于生成项目根目录解析。分离输出时，继续用 `-d` 指向源目录。工具源码和计划无需复制到产物。使用专用输出目录，避免覆盖手写代码或其他插件的输出。共享工程内禁用 `clean: true`。
- 构建只应运行可信应用的插件。插件失败会中止本次生成。

## 自定义布局与模板

```sh
sf template export --layout --target typescript ../my-layout
sf new ../custom-app -r ../my-layout
cd ../custom-app
sf template export
sf template init .sf/custom-docs
```

导出布局提供空白工程骨架。把应用的业务契约和实现放进布局。`-r` 支持本地目录和 Git 仓库，`-b` 选择分支或标签。

`sf template export` 将[内置模板](../templates/codegen/)按原目录结构导出到 `codegen.template_dir`，默认为 `.sf/templates`。模型项目和完整应用都从项目根目录解析该路径。例如，在 `sf.yaml` 设置 `codegen.template_dir: rules` 后，运行 `sf template export` 就会写入 `rules/`。命令行指定目录仅改变本次导出位置。只保留需要改动的文件，缺少的模板会使用内置版本。

- `sf add resource` 使用 `proto/resource.proto.tmpl`、`proto/resource_error.proto.tmpl` 和可选的 `sql/resource_migration.sql.tmpl`。`sf add cell` 和 `sf add pipeline` 分别使用 `proto/cell.proto.tmpl`、`proto/pipeline.proto.tmpl`。
- `sf plan` 和 `sf generate` 在展开 CRUD 模型时使用同一组契约模板。`sf plan` 始终使用内置 CRUD 插件执行计划。
- `sf generate` 按目标路径读取覆盖文件，例如 Go 业务层的 `go/biz.go.tmpl`、角色授权的 `go/rbac.go.tmpl`、页面的 `web/pages/resource.tsx.tmpl` 和项目预设 `mcp` 的 `go/mcp_tools.go.tmpl`。

在 `sf.yaml` 的 `codegen.custom` 中注册额外的生成任务。

```yaml
codegen:
  custom:
    - name: docs
      template_dir: .sf/custom-docs
      data: schema/specs/rules.yaml
      data_schema: schema/specs/rules.schema.json
      out: gen/docs
```

普通 `*.tmpl` 文件使用项目模型，可遍历 `.Services`、各服务的 `.Methods` 和 `.ErrorReasons`。文件名中含 `__service__` 时，每个服务生成一份文件，模板可访问 `.Service`、`.Project` 和 `.Dialect`。单个下划线开头的 `_config.yml.tmpl` 仍生成 `_config.yml`。共享定义写入 `*.partial`，用 `{{define "header"}}…{{end}}` 声明，在同一模板目录内用 `{{template "header" .}}` 调用。`.partial` 文件本身不输出。

使用 `template_dir` 时，可在 `data` 中指定相对项目根目录的 YAML 或 JSON 文件。项目模板通过 `.Data` 读取，按服务展开的模板通过 `.Project.Data` 读取。可选的 `data_schema` 指向 JSON Schema，生成前校验数据，支持文档内引用，禁止加载外部文件。`{{toJSON .Data}}` 可将数据编码为 JSON，`{{fail "说明"}}` 可终止渲染并报告错误。`sf plan --presets` 列出每个预设的数据要求。只有 `react-actions` 和 `sqlc-adapters` 需要 `data`，其余预设不接受数据文件。

使用 `bindings.sqlc: true` 的 Go 或全栈应用可在需要查询类型的 `codegen.custom` 条目中启用 `sqlc: true`。以下配置可追加到该列表。

```yaml
- name: stock-operations
  template_dir: schema/custom_templates/stock
  sqlc: true
  out: gen/stock
```

`sf generate` 和带应用源目录的应用插件会在 sqlc 生成后、Go 模块整理和 Wire 之前渲染这些模板。项目模板可用 `{{with .Query "ListStock"}}{{.Params.WarehouseID}}{{end}}` 读取参数的 Go 类型，按服务展开时使用 `.Project.Query`。查询不存在时生成失败。也可以遍历按方法名索引的 `.Queries`。每项提供 `Name`、`ParamType`、`ResultType` 以及结构体的字段名到类型映射 `Params`、`ResultFields`。结果类型不含尾部的 `error`，无返回值的写入对应空字符串。类型沿用 sqlc 包内的拼写，跨包引用需在模板中加上包名。

元数据来自本次生成的 `internal/queries` 中的 Go 接口和结构体。输出须与该目录分开，独立 `sf _plugin template` 和仅 TypeScript 的目标不提供这一步。

`{{.ScopedQueries "WarehouseID" "ItemID"}}` 按 sqlc 参数结构体推导分组。两个字段时匹配 `WarehouseID string`，三个字段时还需匹配 `ItemID string`。剩余参数的名称和类型由 `ValueField`、`ValueType` 提供。不匹配的方法不参与分组。模板可据此生成绑定参数的调用方法，无需再列查询清单。应用在 Go 中编排读写、决定事务边界并传入相应的查询对象。

模板输出由生成器管理，请选择独立目录。`fullstack` 源码模式启用 `codegen.business_dir` 后，前端模块输出包含 `web/` 下的 `.ts` 文件和 `web/pages/` 下的 `.tsx` 文件。模型项目只同步已配置的覆盖目录和 `codegen.custom` 声明的模板及数据文件。自定义模板和插件会在本地构建时执行，仅加载可信来源。

## 内置 Multicall `protoc` 插件（可独立接入任意 `buf.gen.yaml`）

| 插件 | 作用 | 生成物 |
| :--- | :--- | :--- |
| `protoc-gen-go-errors/v3`（官方） | 读取 `(errors.code)` / `(errors.default_code)` | `*_errors.pb.go`（`Error*`、`Is*`） |
| [`protoc-gen-sf-app`](buf.md) | `strategy: all`。普通 RPC 直接输入，纯资源模型使用 `model=.` | 可独立构建的 Go、全栈或 TypeScript 源码项目 |
| `sf _plugin crud` | 对 `proto/model` 使用 `strategy: all`，渲染模板可用 `opt: dir=…` | 每个资源生成服务和错误契约，交由后续标准插件编译 |
| `sf _plugin go` | `strategy: all`，`opt: go_module=example.com/app` | Kratos 业务、服务、数据层、sqlc 查询、注册、测试和流水线代码。添加 [`components=true`](architecture-composition.md#独立生成-go-组件) 可只生成独立架构包 |
| `sf _plugin errors` | 读取 `(sf.arch.v2.error_contract)` | `*_error_helpers.pb.go`（`DefaultError*`，含 `i18n_key`、`retryable` 与 `fault_class`） |
| `sf _plugin policy` | 使用 `strategy: all` 读取 `file_arch.roles`、`port.policy`、`field_contract.pii`，可用 `opt: dir=…` 指定 RBAC 模板根目录 | `*_policy.pb.go`（自包含 Kratos 中间件：Auth/RBAC、限流、幂等重放、LRU+singleflight 缓存、超时、PII 脱敏审计日志） |
| `sf _plugin topology` | 读取 `depends_on`/`internal`/`deployment.unit`/事件 | `topology.mmd`（Mermaid）、`topology.json`（图、依赖顺序和本地流水线）、`topology.c4`（LikeC4）。`reference=true` 额外输出 `reference.json`，供 `sf docs` 生成接口、字段、权限、配置和事件文档 |
| `sf _plugin typescript` | 与官方 `protoc-gen-es` 和 `protoc-gen-connect-query` 合作 | 服务索引、策略、客户端工厂、可选资源绑定、Node 注册表、处理器和流水线 |
| `sf _plugin template` | 读取 `opt: dir=<tmpl_dir>,go_module=...,db=...,data=...,data_schema=...` | 按用户模板与可选数据文件渲染项目级或 `__service__` 级代码/文档。也可用 `preset=go-effects` 或 `preset=go-fsm` 代替 `dir` |

插件从标准输入读取 `CodeGeneratorRequest`，向标准输出写入 `CodeGeneratorResponse`，生成期错误写入响应的 `error` 字段。`FileToGenerate` 选定业务入口，导入描述符用于解析依赖。拓扑、TypeScript 和通用模板插件能接收未声明 `go_package` 的契约。Go 插件遵循 `protogen` 映射规则，CLI 为本地文件补足缺失映射，并保留用户的 `M文件名=导入路径` 选项。

上表中的 `sf _plugin <名称>` 也可以直接写成 `local: protoc-gen-sf-<名称>`。这些独立命令单独安装，不经过 CLI。

在已经能执行 `buf build` 的应用根目录，可用下面的独立计划只生成 Go 应用层。将内容保存为 `buf.gen.layers.yaml`，执行 `buf generate --template buf.gen.layers.yaml`。`go_module` 应与应用模块一致。

```yaml
version: v2
inputs:
  - directory: proto/api
plugins:
  - local: [sf, _plugin, go]
    out: generated/layers
    strategy: all
    opt:
      - go_module=example.com/app
      - connect=true
```

[独立应用插件](buf.md#持续更新项目)通过 `project` 支持增量更新、手写文件保护和 Atlas 迁移规划。省略该参数时使用专用导出目录。应用层和官方消息绑定分开生成。`sf generate` 在进程内调用同一 Go 插件的解析、校验和模板，并在落盘时处理手写文件、增量方法与已有迁移。TypeScript 的 SDK、处理器和拓扑由 [Buf 计划](../templates/typescript/buf.gen.typescript.yaml) 调用插件生成。独立应用插件可以直接组合布局并调用代码生成工具。CLI 还负责安装应用依赖、编译、增量合并与迁移管理。

独立生成 TypeScript 客户端时，组合 `protoc-gen-es`、`protoc-gen-connect-query` 和 `[sf, _plugin, typescript]` 三个插件。最后一个插件输出客户端索引，对声明了完整 CRUD 契约的公开状态资源还会生成[React 资源页面](buf.md#资源页面)。设置 `opt: server=true` 同时生成 `__sf_node/` 下的服务端文件。Node 端的拓扑插件应指定 `default_language=typescript`。`sf generate --target typescript` 会传递这些参数，将文件分发到 `web/src/gen/`、`web/server/gen/` 和 `web/server/handlers/`，并保留已有处理函数。

错误枚举用 Kratos 官方 `(errors.code)` 驱动 `protoc-gen-go-errors/v3` 生成标准构造函数。`(sf.arch.v2.error_contract)` 补充默认消息、国际化键、可重试标记和故障类别。只声明状态码的错误也会生成 `DefaultError*`。TypeScript SDK 提供 `errorContracts`、`rpcError` 和 `serviceError`。已声明的错误缺少默认文案时，两端都返回空消息。完整选型对照见 [生态对照](ecosystem.md)。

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

`sf generate` 在 `internal/server/validator_gen.go` 中生成校验器，HTTP 和 gRPC 入口共享 `protovalidate.Validator`。

## 自定义 RPC 与流式调用

完整配置可参考 [Wiki 的应用绑定](../examples/wiki/schema/bindings/app.yaml)。在 `schema/bindings/app.yaml` 声明 `application: Application` 后，[Kratos 自动注册公开服务](effects.md#kratos-自动注册公开服务)。除[组合查询](architecture-composition.md#运行履约样例)外，自定义 RPC 调用 `biz.Application` 接口。[应用自己的构造函数](../examples/wiki/src/internal/biz/workspace.go)接收生成的 `biz.Dependencies` 并返回实现。业务方法使用 `internal/biz/contracts/<服务名>` 中的 Go 类型。下表省略了接收者和包名前缀。

| RPC | 业务方法 |
| --- | --- |
| 一元 | `Echo(context.Context, *Frame) (*Frame, error)` |
| 服务端流 | `Watch(context.Context, *Frame, func(*Frame) error) error` |
| 客户端流 | `Upload(context.Context, func() (*Frame, error)) (*Frame, error)` |
| 双向流 | `Chat(context.Context, func() (*Frame, error), func(*Frame) error) error` |

流式 RPC 默认支持 gRPC。声明 `google.api.http` 后，Kratos 的 `protoc-gen-go-http` 会为服务端流生成 SSE，为客户端流和双向流生成 WebSocket。参见 [路由示例](../proto/testdata/stream/v1/stream.proto)。接收回调返回 `io.EOF` 表示对端发送结束，发送错误应直接返回。示例见 [业务实现](../internal/codegen/testdata/streams/app.go) 和 [端到端测试](../internal/codegen/testdata/streams/roundtrip_test.go)。

Map 使用对应的 Go 键值类型。Oneof 每个分支用指针表示，全部为 nil 表示未选择，同时设置多个分支会返回错误。CRUD 持久化时，每个 Oneof 组使用与组名同名的 JSON 文本列，非字符串键值组合的 Map 使用对应字段的 JSON 文本列。请同步更新 SQL 迁移。

### 应用身份与交付复核

应用绑定可以在同一服务中接入现有 HTTP 或 WebSocket 协议。下面使用文档目录举例。未声明的钩子不会添加到应用接口。

```yaml
application: Catalog
middleware: Access
response_guard: CheckResult
principal: Principal
cookie: sid
http_handlers: {Events: /events/}
downloads: /documents
download_auth: AuthorizeDownload
download_guard: CheckPart
```

- `Access(ctx, message, cookie, authorization)` 返回带身份的上下文。`Principal(ctx)` 将该身份提供给生成的策略中间件。`CheckResult(ctx, message)` 在一元调用成功后用同一请求消息复核。并发改变了可见性时可以返回错误，客户端按最新状态重试。流式协议需要在各自的发送边界单独复核。
- `Events() http.Handler` 通过生成的 `biz.EventsPrefix` 注册。前缀必须以斜线开头和结尾，且与其他绑定、`/rpc/`、`/v1/` 不重叠。自定义处理器自行检查授权、来源和消息格式。适用于采用社区协议的独立长连接。
- `AuthorizeDownload(ctx, query, cookie, authorization)` 在读取内容前返回本次授权的上下文。`Download(ctx, query)` 返回文件、名称、媒体类型和错误。配置 `CheckPart(ctx, query) error` 后，生成的处理器在发送响应头与每段至多 32 KiB 的内容前复核原授权。支持 GET、HEAD 和 Range。响应头发出前拒绝返回 403，之后的失败则截断传输。客户端应检查响应完整性，已经发送的字节无法收回。

### 库房查询与视图失效

以下是全栈应用中 `inventory.v1.StockService` 的两个 RPC。已有 `(sf.arch.v2.port)` 时，把 `operation` 加到原选项中，保留原有授权策略。

```proto
rpc ListStock(ListStockRequest) returns (ListStockResponse) {
  option (sf.arch.v2.port) = {
    operation: { kind: KIND_QUERY delivery_guard: "CheckStock" view: "stock" projection: ["items"] }
  };
}
rpc AdjustStock(AdjustStockRequest) returns (AdjustStockResponse) {
  option (sf.arch.v2.port) = {
    operation: { kind: KIND_COMMAND invalidates: "stock" }
  };
}
```

Go 端须绑定 `application` 和 `middleware`，并实现 `CheckStock(context.Context, protoreflect.Message, protoreflect.Message) error`。HTTP、gRPC 和 Connect 共用的访问中间件按完整 RPC 路径选择守卫。处理成功后，若有全局 `response_guard`，先执行它，再把认证上下文、请求和响应传给方法守卫。应用可在此复核库房访问权。复核失败时返回错误并扣留响应，已提交的写入不会自动回滚。

Web 端通过 `@gen/views` 的 `views.stock.method` 取得查询方法，`views.stock.select(reply)` 只选出 `items`。客户端投影不会减少服务器发送的数据，服务器仍须完成授权和敏感字段过滤。调用 `commands["/inventory.v1.StockService/AdjustStock"].run(transport, input, invalidate)` 时，让 `invalidate` 闭包绑定当前用户和库房。命令成功后才异步通知该回调刷新 `stock`，命令失败不通知。刷新失败会记录错误，不改变命令结果。直接调用 RPC 不会触发这个 Web 回调。需要编辑命令参数时，在业务页面[挂载命令表单](buf.md#挂载命令表单)。

## 可选的独立文档服务

运行 `sf docs export --dir ../compute --out ../compute.md` 获取单文件 Markdown。导出依赖 Buf 和 `protoc-gen-openapi`，无需安装文档站的前端依赖。私有文档同时列出端口、状态和 RPC 使用的 Protobuf 消息，流水线可在服务拓扑中查看每段的输入、输出、队列上限和并行度。`--public` 只提供公开视图，发布前仍应审查接口、注释和错误信息。

应用和文档分开启动。Todo 使用 `task docs:dev`，访问 [Todo 开发文档](http://127.0.0.1:8081/)。Wiki 使用 `task docs:build` 和 `task docs:serve`，访问 [Wiki 开发文档](http://127.0.0.1:4321/)。

`sf docs build` 先根据项目 Schema 生成原生 Starlight Markdown（`.md`）页面（含 frontmatter）、`openapi.yaml` 和分层 LikeC4 架构模型，再生成 Astro Starlight 工程并执行 `pnpm install`、LikeC4 静态构建与 `astro build`，最后由 Astro 的 `starlight-openapi`（接口文档）、`astro-mermaid` 和 LikeC4（交互式架构图）完成构建。生成的 Markdown 覆盖：API 接口与数据模型、服务文档与 AI 上下文（Protobuf 描述符、`sf.arch.v2` 选项与拓扑）、RBAC 策略矩阵、错误目录、领域事件目录、配置参考、PII 治理清单、数据库总览与逐表结构（隔离回放 Atlas 迁移）、架构拓扑。LikeC4 模型完全由 `(sf.arch.v2.cell)` / `(sf.arch.v2.port)` 的 `deployment.unit`、`depends_on`、`internal`、`emits_events` 等选项生成，按部署单元分层并提供 System Context 与各部署单元内部视图，支持点击元素查看详情/文档链接和视图切换，无需手写 `.c4`。可在项目 `docs/site.yaml` 中声明自定义 Markdown 页面并指定分组。

其他项目使用 `sf docs build --dir <项目目录> --out <独立输出目录>`。构建时使用 Go、Buf、OpenAPI 插件、迁移回放工具以及 Node.js 22 + pnpm（无缓存首次构建会安装依赖）。构建结果同时输出：

- 现代化 Astro Starlight 静态站点（原生 Markdown 页面、顶部导航、Mermaid 图表与 LikeC4 架构画布）；
- AI / Agent 友好的纯净 Markdown 镜像（`/llms.txt`、`/llms-full.txt` 与逐页 `/raw/<slug>.md`），且内嵌 Go 文档服务支持 `Accept: text/markdown` 内容协商；
- 独立 Go 文档服务二进制 `docs` / `docs.exe`（默认仅监听本机，使用 `-addr` 修改监听地址；包含内部拓扑和表结构，无内置鉴权，请按访问范围部署）。

只要在 `sf.arch.v2.cell` 中声明了 `behavior`，即使是没有 RPC 的内部模块，文档站与 Markdown 镜像也会生成对应的行为模型章节，包含完整状态/迁移表和 Mermaid 状态图。`--public` 不发布内部行为模型。更新契约或迁移后重新构建。

## Go 数据库版本管理

SQLite 的 DDL 快照保留虚拟表和触发器。SQLite 自行创建的影子表不会重复写入 DDL 或业务字典，因此使用 FTS5 的项目可以回放同一份快照。

应用可在 `schema/bindings/app.yaml` 中设置 `sqlc: true`，将命名查询写入应用选定的数据库对应的 `queries/*.sql`。每条查询按 sqlc 语法声明名称和返回方式，例如 `-- name: VisibleArticles :many`。业务代码通过 `Statements.Q(ctx)` 调用生成的方法，传入事务回调中的上下文以复用当前事务。

`scopes` 需要启用 `sqlc: true`。声明 `scopes: {Article: VisibleArticles}` 时，查询应返回一列资源 ID，并接收一个作用域参数。调用 `WithVisibleArticles(ctx, value)` 设置非空作用域后，生成的列表查询将对应 SQL 放入 `id IN (...)` 并绑定参数。参考 [Wiki 的作用域查询](../examples/wiki/schema/sql/queries/shared_visibility.sql)。示例见 [Wiki 应用绑定](../examples/wiki/schema/bindings/app.yaml)。

数据库结构和数据变更统一保存在 `migrations/` 中，业务查询放在 `queries/` 中。应用在 `schema/sql/` 或 `schema/sql/<sqlite|postgres|mysql>/` 维护 SQL，独立生成的 Go 模块将 SQL 写入 `internal/data/sql/`。同一项目不要同时保留所选方言和扁平目录的两份完整迁移。可选的 `sqlc_schema.sql` 仅供 sqlc 解析虚拟表等额外声明，不参与数据库迁移。已执行的迁移保持不变。新增脚本可以在同一版本内完成建表、历史数据转换和索引调整。

[Wiki](../examples/wiki/README.md#选择数据库) 在 `sf.yaml` 默认使用 `db: sqlite`，在 `schema/bindings/app.yaml` 设置 `sqlc: true` 和 `sqlc_alternative: postgres`。启动时按 `KRATOS_DATABASE_DRIVER` 选择其中一个数据库，查询和事务共用同一连接池。

- 把可移植的命名查询放进 `schema/sql/queries/`，用 `sqlc.arg(name)` 声明参数。sqlc 为两个方言分别解析共享文件。专有查询放进 `schema/sql/sqlite/queries/` 和 `schema/sql/postgres/queries/`，文件名不得与共享文件重复。两套查询须有相同的名称、命令、参数数量和结果列数。应用还需保持参数顺序、结果顺序和可读写类型一致，并分别做集成测试。
- 共享 DDL 放进 `schema/sql/migrations/<版本名>/`，差异片段放在各方言的 `migrations/<版本名>/`。生成器按文件名升序逐字节拼接成 `<版本名>.sql`，不插入换行。每个片段自行保留必要的分号及换行。可并存其他版本的完整 SQL 文件，重名片段或同版本整文件冲突会报错。
- 审核新增迁移后分别运行 `sf migrate hash --db sqlite` 和 `sf migrate hash --db postgres`，提交各自的 `atlas.sum`。在生成模块的 `internal/data/sql/{sqlite,postgres}/migrations/` 可找到供 Atlas 直接使用的完整历史。生成时 PostgreSQL 由 sqlc 内建分析器读取迁移，无需连接数据库。`sf migrate validate --db postgres` 使用 Atlas 的隔离开发库进行实际回放。

`sf generate` 在隔离库回放迁移，导出 `internal/data/sql/snapshot/schema.sql` 和 `schema.json`，sqlc 读取 SQL 快照。手写历史由应用维护。纯资源模型按[新增资源](#在已有应用新增资源)规则追加表。SQLite 使用临时文件，PostgreSQL 和 MySQL 的快照需要 Atlas 可用的 Docker 开发库。

`sf dev` 启动前应用待执行版本。Go 应用的 SQLite 路径可用 `KRATOS_DATABASE_SOURCE` 覆盖。使用 `postgres://` 连接地址时可直接复用该地址执行迁移，其他服务器连接需将 `ATLAS_DATABASE_URL` 指向与应用相同的开发库。生产部署独立运行 `sf migrate status` 和 `sf migrate apply`，通过 `--url` 或 `ATLAS_DATABASE_URL` 指定数据库。应用本身不会修改数据库结构。

### 并发更新和数据库测试

Go CRUD 的 `Repo` 和 `Actions` 接口都嵌入 `Transaction`。自定义实现须提供 `InTx`。生成的服务让前后钩子和对应的 CRUD 操作共用一次仓储事务。掩码更新在同一事务中读取、合并、更新和回读，即使没有配置钩子也会开启事务。钩子或写入返回错误时回滚。

新建资源在 PostgreSQL 与 MySQL 上通过行锁保护读改写。自定义存储应按业务设计并发控制和冲突响应。SQLite 仍可能返回 `SQLITE_BUSY`。

PostgreSQL 与 MySQL 的 `sf verify` 通过 Atlas 在 Docker 中回放迁移。要同时运行生成项目的数据库集成测试，请设置 `SF_TEST_DATABASE_SOURCE`，提供独立测试账号的 pgx 或 MySQL 驱动 DSN。测试会创建并清理随机命名的 `sf_test_*` 数据库。没有该变量时，相关测试明确跳过。请与生产账号和生产库隔离。

## 验证本仓库

只改一个应用时，在该应用目录运行一次 `task verify`。任务会生成代码，运行前后端测试、[严格质量检查](ecosystem.md#严格质量验收)和构建。若同时修改了两个应用，在仓库根目录执行 `task verify` 即可依次验收 Todo 和 Wiki。

维护框架代码时，运行 `task check:framework` 进行快速契约和单元测试，或运行 `task test:framework` 执行完整框架测试。详见[维护说明](HANDOFF.md#框架检查)。
