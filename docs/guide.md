# 使用指南

## 选择目标

`sf new` 默认创建 Go 应用。`--target fullstack` 附加可运行的 React 网页，`--target typescript` 使用 Node.js 后端和同一套网页。两种网页都通过同源 `/rpc` 调用服务，采用 Connect 的二进制传输。

```sh
go install ./cmd/sf
sf tools install
sf doctor --target fullstack
sf new ../my-app --target fullstack --module example.com/my-app
cd ../my-app
sf dev
```

打开 [http://127.0.0.1:8000/](http://127.0.0.1:8000/)。另开终端进入生成项目，运行 `npm --prefix web run dev` 启用 Vite 热更新。开发代理默认连接 `127.0.0.1:8000`。通过 `PORT` 切换代理目的端口时，同时设置后端的 `KRATOS_HTTP_ADDR` 或 `PORT`。改动契约后重启 `sf dev`。`sf generate` 和 `sf verify` 都会刷新客户端。

只做 TypeScript 开发时，准备预构建的 `sf`、Buf、Node.js 22.13+（22 系列）或 24+ 以及 npm。缺少 Buf 时可以运行 `sf tools install --target typescript`，使用 npm 全局安装[官方 Buf CLI](https://buf.build/docs/cli/installation/)。运行 `sf doctor --target typescript`、`sf new ../node-app --target typescript` 和 `sf dev --dir ../node-app`。CLI 使用工作区内的 `package-lock.json` 安装固定版本的 Protobuf-ES、Connect Query、Biome 和 TypeScript。服务项目在 `web/server/package.json` 管理额外依赖。Go 全栈项目不含该工作区。

### 启动、身份和配置

| 场景 | 设置 |
| --- | --- |
| 开发用 Go | `KRATOS_HTTP_ADDR` 默认 `127.0.0.1:8000`，`KRATOS_GRPC_ADDR` 默认 `127.0.0.1:9000`，`KRATOS_DATABASE_SOURCE` 覆盖 SQLite 文件。 |
| 开发用 Node | `SF_HOST` 默认 `127.0.0.1`，`PORT` 默认 `8000`。Todo 使用 `SF_TODO_DB`。可选 `SF_HTTP2_PORT` 提供 h2c 监听，供支持上传流的客户端使用。 |
| Todo 网页 | `sf dev` 默认开启 `SF_DEV_LOCAL=1`。写操作要求本机直接访问并携带 `X-SF-Local: 1`，或提供有效的 `Authorization: Bearer …`。`SF_DEV_LOCAL=0` 可关闭开发身份，`SF_TODO_TOKEN` 配置演示令牌。 |
| `--resource` 网页 | 读取和写入均需权限。`sf dev` 支持同源本机直接访问。示例令牌由 `SF_API_TOKEN` 设置，按当前命中的 CRUD 服务授予相应读写权限。Node 使用 `SF_DATABASE` 指定 SQLite 文件。 |
| 自定义服务 | Go 在 `internal/server/hooks.go` 或应用绑定中实现认证与作用域检查。通用 Node 配置接受 `SF_API_TOKEN`、`SF_API_PERMISSIONS`、`SF_API_ROLES`、`SF_API_SCOPES`，列表用逗号分隔。可替换为 `authenticate(ctx)`。新增服务的权限须显式授予。 |

不要将本地开发身份用于公网或代理部署。上线前接入真实身份提供方、TLS 和密钥管理，限制数据库访问。Node 部署需保留 `web/.build`、`web/dist`（有网页时）及工作区依赖，在 `web/` 运行 `node .build/server/main.js`。Go 全栈构建把静态文件嵌入二进制，运行时仅需服务、配置与数据依赖。

## 目录和迁移

框架沿用 [Go 模块布局](https://go.dev/doc/modules/layout)的 `cmd/` 与 `internal/` 分工。`cmd/sf/` 是程序入口，`internal/` 包含 CLI、模型解析、插件、模板生成和校验。[proto/](../proto/) 放协议与测试输入，[gen/go/](../gen/go/) 放框架绑定，[formal/lean/](../formal/lean/) 放可独立编译的模型与定理。修改框架契约后运行 `task proto:generate` 和 `task proto:check`。后者还会校验缺失、过期、多余的绑定与散落的协议文件。

每个应用有独立的协议根目录。资源消息放入 `proto/model/`，自定义服务放入 `proto/api/`。只写协议时可以省略 `sf.yaml`，也可以用 `sf new --schema-only` 创建含项目选项的模型目录。

| 相对目录 | 用途 |
| --- | --- |
| `proto/model/<包>/v1/` | 资源与关系声明，自动生成 `proto/api/` 下的 CRUD 契约 |
| `proto/api/<领域>/v1/` | 应用服务、消息、事件、错误和架构声明 |
| `proto/conf/` | Go 应用配置协议，可按需提供 `conf.proto` |
| `proto/third_party/` | 引用的共享协议。`sf/v1/options.proto`、`sf/arch/v2/arch.proto` 和 `errors/errors.proto` 由 CLI 提供 |
| `schema/` | 纯模型的 SQL、业务绑定、模板与覆盖文件，按需创建 |
| `api/`、`internal/conf/` | Go 应用生成的 Protobuf 绑定 |
| `cmd/server/`、`internal/` | Go 入口、装配、服务、用例和适配器 |
| `web/src/`、`web/server/` | 前端和 Node 端实现，`gen/` 子目录由工具管理 |

Buf 模块根会从导入路径中移除。例如 `proto/api/stock/v1/stock.proto` 的导入名是 `stock/v1/stock.proto`。共享文件按依赖解析，外部 Go 消息还需要可导入的 Go 实现和 `go_package` 或映射。希望同时为某服务生成本地处理器时，把服务放进 `proto/api/`。仅导入的远端服务通过本项目的 `file_arch.manifest.topology.channels` 声明远程传输。参考[多语言契约](../proto/sf/arch/v2/examples/polyglot_commerce.proto)。

已有 `schema/api/`、`schema/conf/` 的纯模型和 `api/`、`internal/conf/`、`third_party/` 的老应用仍可读取。迁移时按表移动 `.proto` 文件，保持包名、导入名、字段号和 Go 包路径。保留原位置的 Go 文件。一次迁移完整个应用，混用两组协议源会报错。纯模型可以先用新的 `--out` 验证，再迁移业务文件。不要清空已有的 `out/`。

完整应用需同步调整 `buf.yaml` 和 `buf.gen*.yaml`。可用 `sf template export --layout --target fullstack ../layout` 导出基线，按实际目标合并自己的插件与映射。Go 应用如仍使用 Kratos v3.0.0，可在应用根目录运行 `go mod edit -require=github.com/go-kratos/kratos/v3@v3.0.1-0.20261123032133-56cfd65deee9`，采用[路径参数修订](ecosystem.md#kratos-路径参数)。完成后运行 `sf generate`、`sf lint --breaking --strict-auth` 和 `sf verify`。兼容性检查需要 Git HEAD 中已有 API，比较时忽略仅来自依赖的差异。

## 建立第一个业务资源

```sh
sf new ../catalog --resource article --target fullstack \
  --fields "title:string,published:bool,views:int64,publish_at:timestamp"
sf verify --dir ../catalog
sf dev --dir ../catalog
```

`--target go` 生成 Kratos 服务，`fullstack` 增加网页，`typescript` 生成 Node 服务与网页。`--resource` 默认使用 SQLite，也可选 `--db postgres` 或 `--db mysql`。省略 `--fields` 时生成 `title:string,content:string`。其余支持类型为 `bool`、`int32`、`uint32`、`int64`、`uint64`、`float`、`double` 和 `timestamp`。自动保留 `id`、`status`、`created_at`、`updated_at`。软删除后普通查询不可见。

在 `proto/api/article/v1/article.proto` 中调整 `cell.meta` 的 `title` 和 `field_contract.meta` 的 `label`，运行 `sf generate`。看[完整契约](../examples/articles/proto/api/article/v1/article.proto)中的中文标签和条件校验。网页根据描述符处理数值、布尔开关、日期与时间，只提交变化字段的 `update_mask`。`IMMUTABLE` 字段只在创建时可编辑，`OUTPUT_ONLY` 字段只用于展示。修改数据库字段后需要另行审阅并迁移已有数据。

对于脚手架的扁平资源，用 `(google.api.field_behavior) = REQUIRED` 声明必填字段。网页从描述符生成必填标记。创建和 `update_mask=["*"]` 会检查完整资源。局部更新时只检查被选中的资源字段，请求外层和资源 ID 仍须合法。`buf.validate` 规则始终在整个请求上执行，条件校验可参考[文章模型](../examples/articles/proto/api/article/v1/article.proto)中引用 `update_mask.paths` 的 CEL。嵌套资源和额外请求字段沿用完整的必填检查。

例如名称必填且有长度限制时，应让未选中的零值跳过字段规则，已选中名称的必填性由 `REQUIRED` 检查。数量非负直接声明 `gte = 0`。Node 项目中 `web/test/server.resource.test.mjs` 的 `input` 是可编辑的合法请求样本，SQLite 边界值单独测试。

```proto
string label = 2 [
  (google.api.field_behavior) = REQUIRED,
  (buf.validate.field) = {string: {min_len: 1, max_len: 100}, ignore: IGNORE_IF_ZERO_VALUE}
];
int64 count = 4 [(buf.validate.field).int64.gte = 0];
```

### 变更资源的存储类型

每个 CRUD 资源的 SQLite 表在 `__sf_resource_types` 中保存排序后的字段名、显式物理列名和 Protobuf 类型。表单标签、权限和校验变化无需改表。同为 SQLite 整数的 `int64` 和 `uint64` 可以表达不同的业务值。变更字段名或类型时，需要先按旧契约确认已有值的含义。

- Go 和全栈项目在 `sf lint` 和 `sf generate` 中用 Atlas 回放历史并对照类型，服务启动时核对实际数据库。旧项目缺少记录时，错误中附有建表和登记语句。可以参考[追加迁移](../examples/articles/schema/sql/migrations/002_register_article_types.sql)。`sf migrate hash` 只在审阅新的迁移后执行，不改历史文件。
- Node 在首次创建表时同时登记。已有表缺少记录或实际列、类型不匹配时启动失败。`node web/.build/server/schema.js` 只打印预期 SQL。升级旧脚手架前先合并新版 `schema.ts` 与 `resource-store.ts` 初始化逻辑，见[迁移说明](../templates/resource/README.md)。
- 迁移前备份并在副本验证实际转换。同一事务内转换数据和登记类型，检查更新前的类型和受影响行数。升级后同步调整应用维护的服务、仓储、用例和 UI，再用 `sf verify` 验收。普通 `sf add resource` 与已有自定义数据库不使用这张登记表。


- `cell.meta` 中的 `sf.starter = crud` 可标记多个公开服务，每项遵循生成的 `<domain>.v1.<Resource>Service` 和标准请求形状。标记由 `sf new --resource` 写入。后续生成只读取契约。`sf add resource` 保留原有首页、身份和业务实现。
- 首次创建 Go 应用时，`sf` 写入初始版本化迁移并计算校验和。`sf dev` 才对开发库应用迁移。Node 在独立工作线程初始化 SQLite，检查存量表结构，拒绝直接改写不匹配的表。Node 资源查询支持单字段相等、以 `OR` 连接的 ID 等值条件（最多 100 项）、字符串包含、单字段排序和游标翻页，游标绑定当前查询。并发插删可能改变偏移分页的结果。
- 浏览器通过 Connect 传输 Protobuf。直接使用 Kratos REST 传大整数和时间戳时，将 `Content-Type` 和 `Accept` 都设为 `application/protojson`，64 位整数用十进制字符串。默认 `application/json` 使用 Go JSON 表示。
- Go 自定义时间字段使用 `*time.Time`，未设置与 Unix 纪元相互独立。SQLite 的 64 位无符号值采用同位宽有符号存储，生成的排序单独处理符号位。Go AIP 过滤的无符号整数字面量范围为 `0` 至 `9223372036854775807`。

## 多资源应用

[工作室示例](../examples/studio/proto/model/studio/v1/studio.proto)仅包含一个 `.proto`。在 `proto/model/` 下编写一个或多个 proto3 文件。每个顶层消息对应一个资源。无需定义 `service`、请求响应包裹消息、语言包名、数据库、框架配置或页面路由。可以用下面的两张表起步。

```proto
syntax = "proto3";
package studio.v1;

import "google/api/field_behavior.proto";
import "google/api/resource.proto";
import "sf/arch/v2/arch.proto";

message Customer {
  option (google.api.resource) = { type: "studio.example.com/Customer" name_field: "id" };
  option (sf.arch.v2.type_contract).crud = { title: "客户" display_field: "name" };
  string name = 1 [(google.api.field_behavior) = REQUIRED];
}

message Project {
  option (google.api.resource) = { type: "studio.example.com/Project" name_field: "id" };
  option (sf.arch.v2.type_contract).crud = { title: "项目" display_field: "title" };
  string title = 1 [(google.api.field_behavior) = REQUIRED];
  string customer_id = 2 [
    (google.api.resource_reference).type = "studio.example.com/Customer",
    (google.api.field_behavior) = REQUIRED,
    (sf.arch.v2.field_contract).meta = { key: "label" value: "客户" }
  ];
}
```

将上面的文件放入 `my-app/proto/model/studio/v1/studio.proto`，运行 `sf dev -d my-app --target fullstack -o ./out/my-app`。也可以直接验收五资源示例。三个目标分别使用独立目录。

```sh
sf verify -d examples/studio --target go -o ./out/studio-go
sf verify -d examples/studio --target typescript -o ./out/studio-node
sf verify -d examples/studio --target fullstack -o ./out/studio
sf dev -d ./out/studio
```

| 关系或需求 | Proto 写法 | 生成行为 |
| --- | --- | --- |
| 一对多 | 子记录上的 `string` 字段使用 `(google.api.resource_reference).type`，填写目标资源完整类型 | 以目标 ID 建索引并校验。详情可双向跳转、筛选和新增，子表单预填父记录 |
| 必填或可清空 | 加 `(google.api.field_behavior) = REQUIRED` 或省略该项 | 必填引用须存在。可选关系用空串清除。可选自引用和可选回边可以稍后绑定 |
| 一对一 | 在引用上加 `(sf.arch.v2.field_contract).unique = true` | 一个目标最多对应一条有效记录，未绑定的可选引用可以重复 |
| 多对多 | 声明中间消息，包含两条必填引用。在 `type_contract.crud` 中写 `unique_together: ["project_id", "member_id"]` | 生成可编辑的关联资源。可附加角色等字段，相同组合只能建立一次，解除后可重建 |
| 界面 | `crud.title`、`crud.display_field`、`field_contract.meta` 中的 `label` | 生成导航、列表、详情、表单和选择器。展示字段使用普通字符串，链接仍采用稳定 ID |

资源的 `type` 按完整名称精确匹配，末段与消息名一致。引用限定为本应用内的 UUID 字符串。内置关系不解析分层路径、通配类型或外部服务。每个消息可以声明 `string`、`bool`、`int32`、`int64`、`uint32`、`uint64`、`float`、`double`、`google.protobuf.Timestamp` 单值字段。关联是否可为空由 `REQUIRED` 决定。紧凑模型不接受 `optional` 关键字、嵌套类型、集合、枚举或自定义 RPC。需要这些能力时可在 `proto/api/` 另写显式服务。

`sf _plugin crud` 为每个资源生成五个 RPC 和一份错误契约。原始字段号、保留区间、校验和显示选项保留。框架使用 `10001–10004` 对应 `id`、`created_at`、`updated_at`、`status`。保留这些字段名和编号。生成器会拒绝未知目标、重复表、全必填循环和无效联合键。数据库在写入时检查引用，软删除仍被引用的父记录返回 `409 REFERENCE_IN_USE`，重复关联返回 `409 REFERENCE_DUPLICATE`，缺失目标返回 `400 REFERENCE_MISSING`。删除不会级联。

### PostgreSQL 和 MySQL 的增量迁移

[工作室](../examples/studio/proto/model/studio/v1/studio.proto)的五个资源可直接用于 `go`、`fullstack` 和 `typescript`。运行 `sf doctor --target fullstack --db postgres` 检查工具。PostgreSQL 和 MySQL 需要 Docker 与 Atlas，生成时无需提供部署凭据。每个后端和数据库组合使用独立的输出目录。也可在模型的 `sf.yaml` 中设置 `db: postgres` 或 `db: mysql`。

```sh
sf generate -d examples/studio --target fullstack --db postgres -o out/studio-postgres-fullstack
sf generate -d examples/studio --target typescript --db mysql -o out/studio-mysql-typescript
```

假设第一次发布的任务已有工时和执行人。要加备注和可选审核人，只需在 `Task` 中追加两个字段。

```proto
string notes = 6;
string reviewer_id = 7 [
  (google.api.resource_reference).type = "studio.example.com/Member",
  (sf.arch.v2.field_contract).meta = { key: "label" value: "审核人" }
];
```

```sh
app=out/studio-postgres-fullstack
sf migrate diff -d "$app" --source examples/studio --dry-run
sf generate -d examples/studio --target fullstack --db postgres -o "$app"
sf migrate validate -d "$app"
```

直接维护生成应用里的 `proto/model/` 时省略 `--source`，用 `sf generate -d "$app"` 同步。`sf migrate diff` 去掉 `--dry-run` 可单独追加迁移。`sf lint` 只预演，`sf generate` 和 `sf verify` 会写入输出目录，均不会连接部署库执行迁移。`sf verify` 的数据库集成测试仅使用显式指定的测试连接。

- 生成器将描述符投影为[目标表结构](../templates/codegen/resource_server.sql.tmpl)。[Atlas](https://atlasgo.io/versioned/diff) 在[隔离开发库](https://atlasgo.io/concepts/dev-database)中比较现有历史和目标，再回放候选版本。无差异时不会新建版本。提交 `internal/data/sql/migrations/`、`atlas.sum` 和同级的 `crud-model.json`，保留既有历史。`snapshot/` 由回放生成。重建一个空输出目录只会产生新的初始版本。
- 新表、可安全追加的字段和可选引用可自动规划。审核人初始为空。引用的有效值由数据库生成，复合外键要求目标存在且处于启用状态。软删除子记录后相关键失效，允许重新建立关联。表单、别名、查询、服务和前端 SDK 共用同一模型。
- 删除表或字段、类型转换、列重映射、改换引用目标、新增必填关系等会停止自动发布。先用 `--dry-run` 查看 SQL，必要时用 `sf migrate new <name>` 追加数据转换并在副本回放。审核后同步 `crud-model.json`，运行 `sf migrate hash` 和 `sf migrate validate`。数据库结构相同也不能自动决定 `uint64` 与 `int64` 的历史值含义。已有手写历史不会自动接管。缺失或损坏的校验和必须先恢复。
- `.sf/crud-layers.json` 记录由 Go 生成器维护的初始业务层、查询和测试。提交这份清单。未手改的文件会随模型刷新。若本地修改与新模板冲突，先保留修改，生成新版本后再合并。自定义业务优先放在独立文件。
- 非空表增加唯一约束前应排查重复记录。隔离回放无法预知生产数据、锁等待和大表重建时间。生产发布前在副本演练，审查 SQL、备份并按发布窗口显式执行 `sf migrate status -d "$app"` 和 `sf migrate apply -d "$app"`。`sf dev` 会直接迁移开发库。

#### 开发连接

以下值为本机已有开发库的示例。`sf dev` 会比较迁移和应用连接的主机、端口、数据库和 PostgreSQL 搜索路径。数据库账号可以不同。生产凭据应通过环境或凭据管理服务提供。

```sh
export ATLAS_DATABASE_URL='postgres://app:local@127.0.0.1:5432/studio?sslmode=disable'
export KRATOS_DATABASE_SOURCE="$ATLAS_DATABASE_URL"
sf dev -d out/studio-postgres-fullstack
```

```sh
sf generate -d examples/studio --target fullstack --db mysql -o out/studio-mysql-fullstack
export ATLAS_DATABASE_URL='mysql://app:local@127.0.0.1:3306/studio'
export KRATOS_DATABASE_SOURCE='app:local@tcp(127.0.0.1:3306)/studio?parseTime=true&charset=utf8mb4'
sf dev -d out/studio-mysql-fullstack
```

Node 使用 `SF_DATABASE_URL`，省略时读取 `ATLAS_DATABASE_URL`。Go 用 pgx 或 go-sql-driver/mysql，Node 用 pg 或 mysql2。两端的 `SF_DB_POOL_SIZE` 默认为 16。连接池按实际副本数、数据库连接预算和压测结果调节。Node 的资源查询最多接纳 256 个执行中和排队的操作。MySQL 8.4 使用 utf8mb4 二进制排序规则，有索引的普通字符串上限为 768 个字符。MySQL 连接应使用可信 TLS 配置。

运行 `task test:studio:databases` 会创建一次性数据库和应用，通过桌面与移动页面操作五类资源，再修改临时 Proto，检查增量迁移、数据保留和重复生成。它不会复用现有服务。单独测试生成应用时，Go 的 `SF_TEST_DATABASE_SOURCE` 需有权创建和清理测试库，Node 的 `SF_TEST_DATABASE_URL` 只能指向已迁移且可丢弃的空库。

### 在已有应用新增资源

新增消息后重复原生成命令，保持目标、源目录和 `--out` 不变。PostgreSQL 和 MySQL 使用上面的 Atlas 流程。在 Go 或全栈 SQLite 项目中，纯模型可以增加表、普通可选列和可选引用。生成器对照历史重建旧模型，核对迁移与类型登记，使用 Atlas 比较列结构，并补齐 SQLite 的引用触发器。自定义 SQL、重解释旧列和需要回填的变更仍需手工迁移。Node 的 SQLite 布局由工作线程创建新表，已有表加列仍需手动升级。

同一项目可以同时使用 `proto/model/` 与手写的 `proto/api/`。只编辑源模型，避免修改带生成标记的 API。使用相同 `--out` 重新生成会检查文件归属，本地修改过的契约会触发冲突提示。Go 已有迁移和应用维护的业务文件不会被覆盖，调整已部署的表或约束时需[审阅迁移](#变更资源的存储类型)。可用 `sf lint --breaking` 对比 Git HEAD 展开后的 API。

## 从业务模型生成

`--dir` 可以指向只含 `.proto` 的目录。导入路径以 `proto/api/`、`proto/` 或直接传入的导入根为准。`proto/third_party/` 放共享定义，`proto/conf/` 放可选 Go 配置协议。使用独立导入根时，对应目录为 `third_party/` 与 `conf/`。依赖中的服务不会注册为本地服务。

```sh
sf lint --dir examples/inventory --target go
sf verify --dir examples/inventory --target fullstack --out ./out/inventory
sf generate --dir examples/inventory --target typescript --out ./out/inventory-node
sf dev --dir ./out/inventory
```

| 源模型 | 脚手架提供 | 应用开发者负责 |
| --- | --- | --- |
| 普通 `service` 和 RPC | 消息、路由、类型化客户端与处理器初稿。带网页的目标为本地公开 RPC 提供 React 接口工作台 | 在 `internal/service/` 和 `internal/biz/` 或 `web/server/handlers/` 实现具体行为 |
| [显式 CRUD](../examples/inventory/proto/api/stock_item/v1/stock_item.proto) | CRUD、SQLite、表单、详情与分页，字段由契约决定 | 用 `sf.starter=crud` 标记每个要生成管理页的公开服务，并遵循其状态字段、五个 RPC 和掩码约定 |
| [内部流水线](../examples/inventory/proto/api/frames/v1/frames.proto) | 工作单元、通道、容量、并发控制和生命周期 | 实现每段计算，提供数据引用指向的存储 |

首次生成时，项目名来自目录。符合 `<模块>/api/<相对目录>` 的 `go_package` 可以确定模块名，省略时默认 `example.com/<项目名>`。目标默认为 Go。配置写入输出工程，源模型保持不变。单文件也可以直接放在导入根。脚手架只对这些顶层文件放宽 Buf 的 `PACKAGE_DIRECTORY_MATCH`，保留原始导入路径、包版本和其余 lint 规则。正式项目建议按 `<包>/v1/*.proto` 排列。同一 Protobuf 包内的 `go_package` 请统一填写或全部省略，这样能通过 Buf 的一致性检查。

未声明数据库的普通服务会跳过数据层。全新 Go 或全栈项目的 CRUD 资源从 Proto 推导第一份 SQLite 迁移并用 Atlas 创建校验和。[新增资源](#在已有应用新增资源)可追加建表迁移。增加字段、改变字段类型或物理列映射时，应审查并新增迁移。Node 用同一份生成的存储定义校验 SQLite，支持 `column`、`index` 和 `unique`。PostgreSQL 和 MySQL 使用 `--db` 选择。自定义 SQL 类型和额外业务表由应用维护。

### 可选项目配置

用 `sf new ../models --schema-only --target fullstack --resource article` 只生成契约、配置和第一份迁移，或用 `sf new ../models --schema-only --target go` 创建空模型目录。在其中执行 `sf add pipeline`、`sf add cell` 或编写自定义接口，运行 `sf verify --out ../app` 获取应用。未设置 `--out` 时，`sf verify` 自动清理临时目录。

需要固定名称或目标时，在含有 `proto/` 的项目根目录添加 `sf.yaml`。以下配置可以搭配[库存接口样例](../proto/testdata/stock/v1/stock.proto)使用，将文件放到 `proto/api/stock/v1/stock.proto`。

```yaml
name: inventory
target: typescript
```

```sh
sf verify --out ../inventory-app
cd ../inventory-app
sf dev
```

在 `web/server/handlers/stock.v1.StockService.ts` 实现 `getStock` 等方法。初始桩返回 Connect `Unimplemented`。生成器按完整服务名维护注册表，创建后保留应用的处理函数。给已有服务加 RPC 后在该文件补上实现。删除服务后注册表会去掉它，原文件保留供迁移。`web/src/gen/sdk.ts`、`web/src/gen/**/*_pb.ts`、`*_connectquery.ts` 和 `web/server/gen/` 是生成物。普通公开服务的工作台读取实际 SDK，支持一元请求和服务端流。可通过模型中的 `web/` 源码和锁文件提供自己的页面。纯内部工作单元不需要网页。

若使用 `sf.yaml` 配置 Go 或全栈目标，请设置 `go_module`。显式 `db: none` 禁用 SQL，显式数据库配置可使用 PostgreSQL 或 MySQL 的内置 CRUD 迁移，其他业务表需提供版本化迁移。切换后端时选择新的输出目录。重复生成到同一目录时，`.sf/schema-inputs.json`、`.sf/schema-imports.json` 和 `.sf/schema-config.json` 分别跟踪已复制的 API、导入和配置协议。编辑上游 `proto/api/` 后重新生成。上游已删、本地未改动的副本会移除，发生编辑冲突时先将改动合回上游。

```ts
import { createBrowserClients } from "./gen/sdk.js";

const clients = createBrowserClients({ baseUrl: location.origin + "/rpc" });
const stock = await clients["stock.v1.StockService"].getStock({ id: "a" });
```

浏览器客户端只暴露一元和服务端流。Node 客户端可通过 `createClients(transport)` 使用支持 HTTP/2 的传输。对比见 [Connect 的浏览器协议说明](https://connectrpc.com/docs/web/choosing-a-protocol/)。跨语言部署时，为远程服务配置可达地址或网关，生成 SDK 不会部署远程进程。

Go 项目把 `protoc-gen-go` 的 `M` 映射作为标准插件、模板和 lint 的共同基线，单个插件已有的显式选项优先。纯模型使用输出工程的生成计划。`.sf/go-bindings.json` 记录常规 Go 绑定的上一次生成结果。协议改名、删除或停用 HTTP 后，下次生成会移除已记录且未改动的过期绑定。手写的服务、业务和测试需要随接口演进。旧应用首次升级时请检查未被清单记录的历史生成物。

## 检查模型

`sf lint --strict-auth` 要求对外 RPC 明确声明访问控制。`auth: {}` 要求认证，`auth: { public: true }` 允许公开调用，`roles` 或 `permissions` 表示进一步限制。仅兼容模式下可省略声明，旧模型的省略行为可能允许匿名调用。生产应用还需接入可信身份与权限来源。

安装 [Elan](https://github.com/leanprover/elan) 后，在应用根目录运行 `sf prove --out ../Application.lean`。验证本地流水线时可加 `--require-pipeline`，无可运行的链或有未解决的本地路由便失败。不带 `--generated` 的 `sf prove` 仅读取模型，通过后才保存证书。应用日常生成和运行不依赖 Lean。对于只有编译后描述符的场景，使用带依赖的 `sf prove --descriptor-set model.binpb`。该格式没有插件的 `FileToGenerate` 清单，默认采用 Go 并纳入描述符集合中的服务。用 `--target typescript` 选择 Node 目标，用可重复的 `--file-to-generate` 传入应用文件的导入名。目录模式会自动读取项目配置和入口。

```sh
buf build proto/api --as-file-descriptor-set -o ../model.binpb
sf prove --descriptor-set ../model.binpb --target typescript \
  --file-to-generate frames/v1/frames.proto --require-pipeline
```

这段示例在有 `buf.yaml` 的完整应用中运行。纯模型直接用 `sf prove --dir <目录>`。

对于可信项目，用 `sf verify --prove` 同时检查生成结果。要保留证书并复核产物，可在完整应用根目录依次执行以下命令。

```sh
sf verify --proof-out ../Application.lean
sf prove --generated . --check ../Application.lean
```

纯模型与输出工程分离时，使用 `sf verify --dir <模型> --out <应用> --proof-out ../Application.lean`，复核时使用 `sf prove --dir <模型> --generated <应用> --check ../Application.lean`。复核会执行项目初始化和本地构建工具，检查现有的 Go 与 TypeScript 绑定，不重写应用。完整流程见[语义一致性](semantic-consistency.md)。

同一纯模型可在 `sf generate`、`sf verify`、`sf dev` 和 `sf prove` 上用 `--target` 选择 `go`、`fullstack` 或 `typescript`。只有输出工程的 `sf.yaml` 写入所选目标。纯 Proto 输入可推断模块名，显式使用 `sf.yaml` 时 Go 和全栈目标需要 `go_module`。选择新的输出目录以免混用两个目标的产物。完整工程始终采用自己的配置。

```sh
sf verify --dir examples/articles --target fullstack --out ../articles-go
sf verify --dir examples/articles --target typescript --out ../articles-node
sf prove --dir examples/articles --target fullstack --generated ../articles-go \
  --peer ../articles-node --out ../Articles.lean
sf prove --dir examples/articles --target fullstack --generated ../articles-go \
  --peer ../articles-node --check ../Articles.lean
```

`--peer` 适用于实现同一组本地服务和工作单元的另一个后端。对各自负责不同服务的异构部署，按目标分别验收。两套应用都会运行探针，只检查受信任的工程。

可证条件及未覆盖的运行时行为见[形式化说明](../formal/lean/README.md)。接口兼容性、字段策略、迁移与应用代码分别由 `sf lint`、`sf verify` 和集成测试检查。

## 增加资源和并发单元

```sh
# 在 Go 或 fullstack 的 SQLite 项目内
sf add resource article --fields "title:string,body:string,published:bool,views:int64" --with-migration
# 审核新建的 SQL 后执行
sf migrate hash
sf migrate validate
sf verify
```

`--with-migration` 生成单独的建表草案，不改写已应用的迁移和校验和。省略它时，用 `sf migrate new create_articles` 自行编写 DDL。Node 使用 `sf add resource article --fields "title:string"` 生成契约、客户端和处理函数入口，在 `web/server/handlers/` 对接存储。Node Todo 和默认 SQLite 资源使用有界工作线程。PostgreSQL 与 MySQL 项目的 `--with-migration` 会标记新资源，运行 `sf generate` 后由 Atlas 统一规划。其他服务自行选择存储。

```sh
sf add cell audit --paradigm actor
sf add cell inventory --paradigm sharded --shards 8
sf add cell scoring --paradigm pipeline --workers 4
sf add pipeline frames --stages inspect:2,compute:4,publish:1 --capacity 64
sf add cell ingress --paradigm ringbuf --capacity 1024
sf add cell replica --paradigm crdt
sf generate
```

Go 在业务的 `RegisterArchitecture` 挂接内核，Kratos 接管启停，见 [IoT Twin](../examples/iot-twin/README.md)。Node 通过 `open(options)` 的 `options.cells` 获取 Actor、分片和流水线，用 `options.cells["audit.v1.AuditService"].send({ key: "a", value: 1n })` 投递。内核位于 `web/server/cells/`。单个 Node 单元模板默认队列容量 256，满载拒绝。`sf add pipeline` 将多个算子按顺序接成有界阻塞流水线，阶段间只传消息。大数据通过小型批次引用原地访问，详见 [Pipeline 指南](pipeline.md)。异步并发适合 I/O，CPU 密集任务应交给工作线程。Node 的 RingBuffer 和 CRDT 保留在拓扑中，生成时会提示。详见[能力边界](architecture-v2-design.md)。

## 自定义布局与模板

```sh
sf template export --layout --target typescript ../my-layout
sf new ../custom-app -r ../my-layout
cd ../custom-app
sf template export
sf template init .sf/custom-docs
```

`-r` 支持本地目录和 Git 仓库，`-b` 选择分支或标签。修改 `.sf/templates/` 中的同名文件覆盖内置生成模板。`sf add resource` 使用 `resource.proto.tmpl`、`resource_error.proto.tmpl` 和可选的 `resource_migration.sql.tmpl`，`sf add cell` 使用 `cell.proto.tmpl`，`sf add pipeline` 使用 `pipeline.proto.tmpl`。已有应用的自定义目录通过 `sf.yaml` 注册。

```yaml
codegen:
  custom:
    - name: docs
      template_dir: .sf/custom-docs
      out: gen/docs
```

`__service__` 文件名按服务展开，模板可以访问 `.Service.Cell`、`.Project` 和 `.Dialect`。普通文件使用项目模型。模板输出由生成器管理，请选择独立目录。纯模型工程可使用 `schema/templates/` 和 `schema/custom_templates/`。自定义模板和插件会在本地构建时执行，仅加载可信来源。

## 内置 Multicall `protoc` 插件（可独立接入任意 `buf.gen.yaml`）

| 插件 | 作用 | 生成物 |
| :--- | :--- | :--- |
| `protoc-gen-go-errors/v3`（官方） | 读取 `(errors.code)` / `(errors.default_code)` | `*_errors.pb.go`（`Error*`、`Is*`） |
| `sf _plugin crud` | 对 `proto/model` 使用 `strategy: all`，渲染模板可用 `opt: dir=…` | 每个资源生成服务和错误契约，交由后续标准插件编译 |
| `sf _plugin go` | `strategy: all`，`opt: go_module=example.com/app` | Kratos 业务、服务、数据层、sqlc 查询、注册、测试和流水线代码 |
| `sf _plugin errors` | 读取 `(sf.arch.v2.error_contract)` 及旧版错误元数据 | `*_error_helpers.pb.go`（`DefaultError*`，含 `i18n_key`、`retryable` 与 `fault_class`） |
| `sf _plugin policy` | 读取 `port.policy` 和 `field_contract.pii` 及旧版策略 | `*_policy.pb.go`（自包含 Kratos 中间件：Auth/RBAC、限流、幂等重放、LRU+singleflight 缓存、超时、PII 脱敏审计日志） |
| `sf _plugin topology` | 读取 `depends_on`/`internal`/`deployment_unit`/事件 | `topology.mmd`（Mermaid）、`topology.json`（图、依赖顺序和本地流水线）、`topology.c4`（LikeC4） |
| `sf _plugin typescript` | 与官方 `protoc-gen-es` 和 `protoc-gen-connect-query` 合作 | 服务索引、策略、客户端工厂、可选资源绑定、Node 注册表、处理器和流水线 |
| `sf _plugin template` | 读取 `opt: dir=<tmpl_dir>,go_module=...,db=...` | 按用户模板渲染项目级或 `__service__` 级代码/文档 |

插件从标准输入读取 `CodeGeneratorRequest`，向标准输出写入 `CodeGeneratorResponse`，生成期错误写入响应的 `error` 字段。`FileToGenerate` 选定业务入口，导入描述符用于解析依赖。拓扑、TypeScript 和通用模板插件能接收未声明 `go_package` 的契约。Go 插件遵循 `protogen` 映射规则，CLI 为本地文件补足缺失映射，并保留用户的 `M文件名=导入路径` 选项。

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
      - go_module=example.com/inventory
      - connect=true
```

独立插件适合专用生成目录。应用层和官方消息绑定分开生成。`sf generate` 在进程内调用同一 Go 插件的解析、校验和模板，并在落盘时处理手写文件、增量方法与已有迁移。TypeScript 的 SDK、处理器和拓扑由 [Buf 计划](../templates/typescript/buf.gen.typescript.yaml) 调用插件生成。CLI 负责组合项目布局、安装依赖并调用构建工具。

在已有项目中独立接入 TypeScript 时，保留 `protoc-gen-es`、`protoc-gen-connect-query` 和 `[sf, _plugin, typescript]` 三个插件。最后一个插件默认输出客户端索引，设置 `opt: server=true` 同时生成 `__sf_node/` 下的服务端文件。Node 端的拓扑插件应指定 `default_language=typescript`。`sf generate --target typescript` 会传递这些参数，将文件分发到 `web/src/gen/`、`web/server/gen/` 和 `web/server/handlers/`，并保留已有处理函数。

错误枚举用 Kratos 官方 `(errors.code)` 驱动 `protoc-gen-go-errors/v3` 生成标准构造函数。`(sf.arch.v2.error_contract)` 补充默认消息、国际化键、可重试标记和故障类别。只声明状态码的错误也会生成 `DefaultError*`。TypeScript SDK 提供 `errorContracts`、`rpcError` 和 `serviceError`。已声明的错误缺少默认文案时，两端都返回空消息。官方状态码优先，取值范围及 Connect 响应规则见[错误契约验证](semantic-consistency.md#错误码如何跨语言核对)。完整选型对照见 [生态对照](ecosystem.md)。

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

流式 RPC 默认支持 gRPC。声明 `google.api.http` 后，Kratos 的 `protoc-gen-go-http` 会为服务端流生成 SSE，为客户端流和双向流生成 WebSocket。参见 [路由示例](../proto/testdata/stream/v1/stream.proto)。接收回调返回 `io.EOF` 表示对端发送结束，发送错误应直接返回。示例见 [业务实现](../internal/codegen/testdata/streams/app.go) 和 [端到端测试](../internal/codegen/testdata/streams/roundtrip_test.go)。

Map 使用对应的 Go 键值类型。Oneof 每个分支用指针表示，全部为 nil 表示未选择，同时设置多个分支会返回错误。CRUD 持久化时，每个 Oneof 组使用与组名同名的 JSON 文本列，非字符串键值组合的 Map 使用对应字段的 JSON 文本列。请同步更新 SQL 迁移。

## 可选的独立文档服务

运行 `sf docs export --dir ../compute --out ../compute.md` 获取单文件 Markdown。导出依赖 Buf 和 `protoc-gen-openapi`，无需安装文档站的前端依赖。私有文档同时列出端口、状态和 RPC 使用的 Protobuf 消息，流水线可在服务拓扑中查看每段的输入、输出、队列上限和并行度。`--public` 只提供公开视图，发布前仍应审查接口、注释和错误信息。

应用和文档分开启动。Todo 使用 `task docs:dev`，访问 [Todo 开发文档](http://127.0.0.1:8081/)。Wiki 使用 `task docs:build` 和 `task docs:serve`，访问 [Wiki 开发文档](http://127.0.0.1:4321/)。

`sf docs build` 先根据项目 Schema 生成带 frontmatter 的 Markdown 页面、`openapi.yaml` 和分层 LikeC4 架构模型，再生成 Astro Starlight 工程并执行 `pnpm install`、LikeC4 静态构建与 `astro build`，最后由 Astro 的 `starlight-openapi`（接口文档）、`astro-mermaid` 和 LikeC4（交互式架构图）完成构建。生成的 Markdown 覆盖：API 接口与数据模型、服务文档与 AI 上下文（Protobuf 描述符、`sf.arch.v2` 选项与拓扑）、RBAC 策略矩阵、错误目录、领域事件目录、配置参考、PII 治理清单、数据库总览与逐表结构（隔离回放 Atlas 迁移）、架构拓扑。LikeC4 模型完全由 `(sf.arch.v2.cell)` / `(sf.arch.v2.port)` 的 `deployment_unit`、`depends_on`、`internal`、`emits_events` 等选项生成，按部署单元分层并提供 System Context 与各部署单元内部视图，支持点击元素查看详情/文档链接和视图切换，无需手写 `.c4`。可在项目 `docs/site.yaml` 中声明自定义 Markdown 页面并指定分组。

其他项目使用 `sf docs build --dir <项目目录> --out <独立输出目录>`。构建时使用 Go、Buf、OpenAPI 插件、迁移回放工具以及 Node.js 22 + pnpm（Astro Starlight 依赖由随模板提供的 `pnpm-lock.yaml` 锁定；无缓存首次构建会安装依赖）。构建结果同时输出：

- 现代化 Astro Starlight 静态站点（Zinc/Obsidian + Teal 双色主题、顶部主导航、面包屑、一键复制 Markdown、cURL / grpcurl 示例选项卡、Mermaid 缩放与全屏预览、LikeC4 全宽画布）；
- AI / Agent 友好的纯净 Markdown 镜像（`/llms.txt`、`/llms-full.txt` 与逐页 `/raw/<slug>.md`），且内嵌 Go 文档服务支持 `Accept: text/markdown` 内容协商；
- 独立 Go 文档服务二进制 `docs` / `docs.exe`（默认仅监听本机，使用 `-addr` 修改监听地址；包含内部拓扑和表结构，无内置鉴权，请按访问范围部署）。

更新契约或迁移后重新构建。

## Go 数据库版本管理

数据库结构和数据变更统一保存在 `migrations/` 中，业务查询放在 `queries/` 中。独立项目使用 `internal/data/sql/`，Todo 示例使用 `examples/todo/schema/sql/`。已执行的迁移保持不变。新增脚本可以在同一版本内完成建表、历史数据转换和索引调整。

`sf generate` 在隔离库回放迁移，导出 `internal/data/sql/snapshot/schema.sql` 和 `schema.json`，sqlc 读取 SQL 快照。手写历史由应用维护。纯资源模型按[新增资源](#在已有应用新增资源)规则追加表。SQLite 使用临时文件，PostgreSQL 和 MySQL 的快照需要 Atlas 可用的 Docker 开发库。

`sf dev` 启动前应用待执行版本。SQLite 默认使用配置文件中的数据库，支持 `KRATOS_DATABASE_SOURCE` 覆盖。其他数据库需将 `ATLAS_DATABASE_URL` 指向与应用相同的开发库。生产部署独立运行 `sf migrate status` 和 `sf migrate apply`，通过 `--url` 或 `ATLAS_DATABASE_URL` 指定数据库。应用本身不会修改数据库结构。旧库接入步骤见 [Todo 说明](../examples/todo/README.md)。

### 并发更新和数据库测试

默认 Todo 仓储按 FieldMask 更新指定列。SQLite 和 PostgreSQL 使用单条 `UPDATE … RETURNING`，MySQL 在同一事务中更新与回读。自定义 Todo 仓储可以实现 `TodoPatchRepo`。只有旧 `TodoRepo` 接口的实现会沿用读改写逻辑，需自行保证并发一致性。

新建资源通过仓储事务执行读取、掩码合并、更新和回读。PostgreSQL 与 MySQL 通过行锁保护读改写。对于自定义绑定、已有手写业务、多个进程或自定义数据库，按业务设计事务、乐观锁和冲突响应。SQLite 仍可能返回 `SQLITE_BUSY`。

PostgreSQL 与 MySQL 的 `sf verify` 通过 Atlas 在 Docker 中回放迁移。要同时运行生成项目的数据库集成测试，请设置 `SF_TEST_DATABASE_SOURCE`，提供独立测试账号的 pgx 或 MySQL 驱动 DSN。测试会创建并清理随机命名的 `sf_test_*` 数据库。没有该变量时，相关测试明确跳过。请与生产账号和生产库隔离。

## 验证本仓库

```sh
task verify:all
(cd examples/wiki && task verify)
task test:browser
task bench:web
```

网页验收使用临时项目、独立端口和空数据库。已有 Chrome 时可用 `CHROME_PATH` 指定可执行文件。详见[浏览器验收和本机压测](../tests/web/README.md)。
