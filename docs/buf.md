# 仅用 Buf 生成应用

`protoc-gen-sf-app` 是独立的本地 Protobuf 插件。一个请求可生成 Go 后端、Go 与 React 全栈应用，或 Node.js 与 React 应用。无需安装 `sf` CLI，生成的应用不依赖框架运行时。只用 Protobuf 契约生成时也无需 `sf.yaml`。

## 安装插件

在仓库根目录运行 `go install ./cmd/protoc-gen-sf-app`。把 Go 二进制目录加入 PATH。应用的生成计划可以直接调用该插件。

| 目标 | 生成内容 | 额外工具 |
| --- | --- | --- |
| `go` | Kratos、HTTP、gRPC、OpenAPI、业务接口与数据层 | Go、`protoc-gen-go`、`protoc-gen-go-grpc`、`protoc-gen-go-http`、`protoc-gen-go-errors`、`protoc-gen-openapi`、Wire。托管 SQL 还需要 sqlc 和 Atlas |
| `fullstack` | Go 后端、Connect 和浏览器 SDK。默认布局还提供 React 页面 | Go 目标工具、Node.js、`protoc-gen-es` 和 `protoc-gen-connect-query` |
| `typescript` | Node.js 服务、浏览器 SDK 与 React 页面 | Node.js 和上述两个前端插件。托管 SQL 还需要 Atlas |

前端插件可安装在应用的开发依赖中。版本参考[生成模板](../templates/typescript/package.json)。指定 `source` 时，插件优先使用该目录的 `node_modules`，其他项目可将 `node_modules/.bin` 加入 PATH。生成 Go 项目时会在临时目录运行 `go mod tidy` 和 Wire。

## 从源码重建 Todo 和 Wiki

在仓库根目录执行。`npm ci` 根据各应用根目录的锁文件安装 `protoc-gen-es` 和 `protoc-gen-connect-query`。[Todo](../examples/todo/buf.gen.yaml) 和 [Wiki](../examples/wiki/buf.gen.yaml) 的 Buf 计划通过 `go run` 调用应用插件。`clean: true` 会先清空各自的 `out/<应用名>/`。开发库保存在 `data/<应用名>.db`，避免被清空。

```sh
npm --prefix examples/todo ci --include=dev
buf generate --config examples/todo/buf.app.yaml --template examples/todo/buf.gen.yaml
npm --prefix examples/todo run check
npm --prefix examples/todo run build
go -C examples/todo/src test ./...

npm --prefix examples/wiki ci --include=dev
buf generate --config examples/wiki/buf.app.yaml --template examples/wiki/buf.gen.yaml
npm --prefix examples/wiki run check
npm --prefix examples/wiki run build
npm --prefix examples/wiki test
go -C examples/wiki/src test ./...
```

两例的 `sf.yaml` 都设置了 `target: fullstack` 和 `codegen.business_dir: src`。Buf 传入 API 描述符，`target=fullstack,source=应用目录` 让插件读取应用的 `sf.yaml`、`proto/conf/` 和 `schema/`。协议、SQL 查询与迁移历史留在应用目录。

- `out/<应用名>/` 保存生成的 Go 模块、配置、SQL 快照和报告。`web/` 子目录包含 `sdk.ts`、Protobuf-ES 消息与服务描述 `*_pb.ts`、Connect-Query 声明 `*_connectquery.ts` 和资源组件 `pages/*.tsx`。
- 插件生成应用入口 `web/pages/App.tsx`。应用在 `src/web/src/` 扩展业务界面，使用 Tailwind CSS 和 Radix UI。TypeScript 和 Vite 将 `@gen/*` 指向生成的 `web/*`。[清单](../examples/todo/src/web/src/TodoList.tsx)组合任务列表和表单，[图谱](../examples/wiki/src/web/src/features/Graph.tsx)直接使用专用的 Connect-Query 方法。
- 修改 Proto 后重新执行相应的 Buf 生成命令，或在应用根目录执行 `task generate`。`npm run check` 检查手写 TSX 与最新生成类型是否兼容。`npm run build` 通过 [vite-plugin-checker](https://vite-plugin-checker.netlify.app/checkers/typescript) 运行类型检查，并将页面打包到 `src/web/dist/`，供 Go 编译时嵌入。

手写模块 `example.com/<应用名>/app` 在 `src/go.mod` 中用 `replace example.com/<应用名> => ../out/<应用名>` 引用生成模块，无需依赖框架源码。[Todo 入口](../examples/todo/src/cmd/server/main.go)和 [Wiki 入口](../examples/wiki/src/cmd/server/main.go)都调用 `bootstrap.Run(biz.Build, web.Files())` 注入业务和静态文件。只在 `src/` 修改实现，禁止手改生成模块。

Wiki 把[共享查询](../examples/wiki/schema/sql/queries/)和各自的方言查询交给 sqlc。Buf 生成一个 Go 查询接口，启动时[选择 SQLite 或 PostgreSQL](../examples/wiki/README.md#选择数据库)。业务数据、全文索引和向量都在选定的数据库中，图文编码器的配置见[检索说明](../examples/wiki/docs/retrieval.md)。

直接启动可运行 `task --dir examples/todo dev` 或 `task --dir examples/wiki dev`。不用 CLI 时，在仓库根目录执行以下命令，用各应用的 SQLite 迁移脚本初始化临时数据库，再从生成目录加载配置。将 `app=todo` 改为 `app=wiki` 即可验证 Wiki。

```sh
app=todo
(
  set -e
  cd "examples/$app"
  go -C src build -o ../bin/ ./cmd/server
  run_dir=$(mktemp -d)
  export KRATOS_DATABASE_SOURCE="$run_dir/$app.db"
  export KRATOS_HTTP_ADDR=127.0.0.1:8000 KRATOS_GRPC_ADDR=127.0.0.1:9000
  migrations=schema/sql/migrations
  if [ -d schema/sql/sqlite/migrations ]; then migrations=schema/sql/sqlite/migrations; fi
  atlas migrate apply --dir "file://$migrations" --url "sqlite://file:$KRATOS_DATABASE_SOURCE?_fk=1"
  cd "out/$app"
  SF_DEV_LOCAL=1 WIKI_DEV_MAIL=1 ../../bin/server -conf ./configs
)
```

`source` 用于可整体重建的输出，与下文保留本地修改的 `project` 互斥。

## 资源页面

在公开服务的 `cell.state.state_message` 指定资源消息。消息通过 `google.api.resource` 或 `(sf.arch.v2.type_contract).crud` 声明资源，后者可填写 `title` 和 `display_field`。插件检查 Create、Get、List、Update 和 Delete 方法及其输入输出。新建和编辑共用一个资源表单。登录、邀请、同步和搜索等方法只生成客户端。通过 `proto/model/` 展开的 `sf.starter = crud` 资源继续使用已有的 CRUD 工作台。

| 契约 | 生成行为 |
| --- | --- |
| `google.api.field_behavior` | `REQUIRED` 提示必填，`IMMUTABLE` 只在创建时填写，`OUTPUT_ONLY` 不进入表单和更新掩码 |
| `buf.validate` | 在输入时按 Unicode 码点检查字符串长度，提交前用 Protovalidate 验证整个请求 |
| `google.api.resource_reference.type` | 从关联资源的 List 方法读取选项，单个字符串用单选，重复字符串用多选。需要作用域时传入相同的父资源 ID |
| `field_contract.meta` | 可选的 `label` 指定字段名，`multiline = true` 选择多行输入 |
| `state.scope_field`、`state.version_field` | 从上下文和原记录传递作用域、版本号，更新掩码仅含实际改动的可写字段 |

[Todo 契约](../examples/todo/proto/api/todo/v1/todo.proto)生成 `web/pages/Todo.tsx`。默认页面可单独使用。自定义快速添加时可以只显示标题。

```tsx
import { TodoForm } from "@gen/pages/Todo";

export function QuickAdd() {
  return <TodoForm fields={["title"]} submitLabel="添加" />;
}
```

[Wiki 页面](../examples/wiki/proto/api/wiki/v1/wiki.proto)的 `source_refs` 关联[原稿](../examples/wiki/proto/api/source/v1/source.proto)。`<WikiPageForm scope={space.id} />` 可自动加载选项。[空间管理](../examples/wiki/src/web/src/features/Manage.tsx)用 `choices` 传入带版本和段落的引用。应用可以用 `fields` 选取字段、`defaults` 提供创建初值、`onSaved` 串联后续操作。文件上传、嵌套结构、map 与普通重复值使用业务组件处理。显式 `oneof` 需要自定义页面。服务端仍独立校验消息、权限和掩码。

页面由 TypeScript 插件生成，独立使用时须同时运行 Protobuf-ES 与 Connect-Query 插件。依赖版本见[前端清单](../templates/typescript/package.json)。Tailwind 应扫描生成的 TSX 目录。

### 导航、路由和权限

用下方的 `model=model` 计划声明资源和关联即可生成带持久化的 CRUD 应用。选择 `fullstack` 或 `typescript` 时，插件同时生成 [React 工作台](../templates/resource/web/src/app.tsx)和启动入口。已有 API 满足上述 CRUD 契约时，插件从服务描述符生成 [App.tsx](../templates/codegen/web/pages/app.tsx.tmpl) 和各资源页面。Go 目标由 [Kratos 自动注册公开服务](effects.md#kratos-自动注册公开服务)。应用实现普通 RPC，也可[组合查询](architecture-composition.md#运行履约样例)。

两种入口都使用 [React Router](https://reactrouter.com/start/declarative/routing)。以 Todo 为例，`#/Todo` 打开列表，`#/Todo/new` 新建，`#/Todo/<id>` 查看详情，`#/Todo/<id>/edit` 编辑。资源列表决定导航顺序。已声明的父资源引用可生成子资源链接，已有 API 的作用域通过 `?scope=<id>` 传递。

独立项目已包含入口。已有应用采用 `source` 输出时，可在自己的入口调用 `mountApp()`，默认连接同源 `/rpc`。例如只替换列表时，其他模式自动使用生成的页面。

```tsx
import { mountApp } from "@gen/pages/App";
import { TodoList } from "./TodoList";

mountApp({
  views: {
    Todo: route => route.mode === "list" ? <TodoList route={route} /> : undefined,
  },
});
```

- [Todo](../examples/todo/src/web/src/main.tsx) 保留清单和进度交互。[Wiki](../examples/wiki/src/web/src/app/KnowledgeBase.tsx) 在登录后传入 `principal` 和当前 `scope`，用 `layout` 渲染生成的导航。专用功能通过 `extensions` 绑定已有 RPC 描述符。
- 操作要求来自 Proto。浏览器和 Node 共用 [CASL](https://github.com/stalniy/casl) 规则。受保护操作要求有效身份、全部所需权限、指定角色中的任意一个，并检查声明的作用域。菜单、按钮和直接访问的 URL 使用同一规则。编辑还需读取原记录的权限。
- `can(method, principal, scope)` 拒绝未知方法。显式传入 `null` 表示匿名。没有身份查询接口的应用可省略 `principal`，此时 `mayAccess` 允许展示作用域齐备的已知操作，由服务端发起身份挑战。前端隐藏操作不能替代服务端授权。
### 角色授权

在应用的一个输入文件中声明角色。使用 `proto/model` 时也可直接写在资源文件里。下面是 [Todo](../examples/todo/proto/api/todo/v1/todo.proto) 使用的授权关系。

```proto
import "sf/arch/v2/arch.proto";

option (sf.arch.v2.file_arch) = {
  roles: [
    { name: "reader" permissions: ["todo:read"] },
    { name: "writer" inherits: ["reader"] permissions: ["todo:write"] }
  ]
};
```

每个角色只有名称、直接权限和父角色。继承可以有多个父角色，权限取并集，角色要求也接受其子角色。已有 `port.policy.auth` 仍决定每项操作要求什么。普通读操作可以只要求 `todo:read`。同一权限下需要额外限制的操作可以再指定 `roles`，例如 Wiki 的蓝图差异计算同时要求 `schema:read` 和 `admin`，继承了管理员的所有者也能使用。

| 层次 | 生成或接入方式 |
| --- | --- |
| 模型 | 只读取本次生成的输入文件。拒绝多个声明文件、重复角色、未知父角色、循环继承和未声明的 RPC 角色。仅导入第三方协议不会授予权限 |
| Go | 策略插件在声明文件对应的 Go 包下生成 `rbac/roles_policy.pb.go`，由 Casbin 在启动时解析继承。认证钩子返回 `ID`、`Roles` 和必要的 `Scopes`。普通 RPC 由中间件处理，实时协作可调用生成的 `rbac.HasPermission` |
| Node 与浏览器 | SDK 生成同一模型的角色授权和 CASL 规则。Node 的 `authenticate` 返回身份，浏览器向 `Application` 传入当前身份，例如 `{ id, roles: [membership.role], scopes: [space.id] }` |
| 用户和空间 | 用户绑定留在数据库或身份服务。只绑定本次请求所在空间的角色，切换空间时重新查询。服务端不采信浏览器提供的角色。独立的受限令牌也可以只绑定显式权限 |

重新执行 `buf generate` 后构建和重启应用。独立组合插件时，给 `policy`、`typescript` 和 `crud` 使用 `strategy: all`，并包含角色声明文件和全部服务。CRUD 插件把资源文件中的角色保留在生成的 `access/v1/roles.proto`。未声明角色时仍可由外部身份系统提供授权。

默认 CRUD 项目用 `SF_API_ROLES=reader` 把部署时的示例令牌或本机开发身份绑定到角色，多个角色用逗号分隔。声明模型后，未绑定或未知角色不会自动取得读写权限。生产应用应从每次认证得到的用户和空间成员关系确定绑定。[Todo 身份钩子](../examples/todo/src/internal/biz/principal.go)和 [Wiki 空间绑定](../examples/wiki/src/internal/biz/permissions.go)展示了两种接入方式。

## 应用自己的工作区

在项目中使用常规 [Buf v2 生成配置](https://buf.build/docs/configuration/v2/buf-gen-yaml/)。下面的布局以 `proto/` 为应用模块根目录，以 `proto/third_party/` 为独立的导入模块。若使用架构扩展，将 [arch.proto](../proto/sf/arch/v2/arch.proto) 放在 `proto/third_party/sf/arch/v2/`，通过 `import "sf/arch/v2/arch.proto";` 引用。Kratos 错误选项同理放入 `proto/third_party/errors/`。只声明 `google.api.resource` 的资源无需直接引入 sf 选项。只保留用到的依赖和模块。

```yaml
# buf.yaml
version: v2
modules:
  - path: proto
    excludes: [proto/third_party]
  - path: proto/third_party
deps:
  - buf.build/googleapis/googleapis
  - buf.build/bufbuild/protovalidate
```

```yaml
# buf.gen.yaml
version: v2
inputs:
  - directory: proto
    exclude_paths: [proto/third_party]
plugins:
  - local: protoc-gen-sf-app
    strategy: all
    out: .buf/app
    opt:
      - project=app
      - name=app
      - go_module=example.com/app
      - target=fullstack
      - model=model
      - db=sqlite
```

首次解析外部依赖时运行 `buf dep update` 并提交 `buf.lock`。随后执行 `buf generate` 即可。应用自己的插件可以作为同一计划中的另一条 `local` 记录读取原始请求，使用不同的输出路径。

### 选择输入与存储

- `model=model` 仅展开 `proto/model/` 下的文件。模型相对路径可指向文件或目录，可以重复指定。`model=.` 表示全部直接输入都为资源模型。省略 `model` 时保留原始 API，普通 DTO 上的资源注解不会额外创建服务。
- 模型声明使用 `google.api.resource` 标识资源。手写服务和模型共享的消息、选项或枚举应放在单独的 API 文件中。导入文件提供类型解析，单独导入某个服务不会发布它。
- `target` 默认为 `fullstack`，也支持 `go` 和 `typescript`。`go_module` 缺省为 `example.com/<name>`。`dir` 指向模板覆盖目录。使用 `strategy: all`，让跨文件引用在同一请求内完成校验。
- `db` 支持 `none`、`sqlite`、`postgres` 和 `mysql`。托管 CRUD 默认使用 SQLite，普通 RPC 不会引入 CRUD 存储。明确指定 `none` 后再声明托管 CRUD 将报告错误。仅声明 RPC 时生成服务桩，具体业务由应用实现。

## 从已有契约装配应用

### 查询与响应

已有 `sqlc` 查询可以直接绑定到一元 RPC 的列表字段。在 Go 或全栈项目的 `sf.yaml` 增加一个预设，输出目录与 sqlc 自己的目录分开。

```yaml
codegen:
  custom:
    - name: query-bindings
      preset: sqlc-adapters
      sqlc: true
      data: schema/bindings/queries.yaml
      out: gen/operations
```

每个预设在一个输出目录中只写一个固定文件。将同一包的 `scopes` 和 `projections` 放在同一份输入中。若两个条目选择同一预设和同一输出目录，生成器会列出冲突项。不同预设仍可共享目录。生成前还会检查作用域选择器、组合类型、查询方法和投影函数是否重名。

以下为 [Wiki 查询绑定](../examples/wiki/schema/bindings/queries.yaml) 的一个子集。

```yaml
scopes:
  primary: [SpaceID, Email]
  secondary: [ID, SchemaID]
  named: [NewPropertyName]
projections:
  SpaceSummaries:
    rpc: MySpaces
    field: spaces
    fields:
      id: ID
      name: Name
      members: {from: Count, cast: int32}
```

`scopes` 按声明顺序从 sqlc 参数结构中选择字符串键，作用域值由已授权的调用方传入。只需要投影时可省略它。`projections` 以 `:many` 查询名为键，`rpc` 使用唯一方法名或完整 RPC 标识，`field` 指向响应的重复消息。左边使用 Proto 字段名，右边使用 sqlc 的 Go 字段名。生成器核对列和字段类型，只复制列出的值。显式的 `int64` 到 `int32` 缩窄会检查溢出，其他转换或派生值留给领域函数。参见[预设模板](../templates/codegen/go/sqlc_adapters.go.tmpl)与[校验](../internal/codegen/sqlc_projections.go)。

对有四至七个参数字段的查询，可在 `scopes.named` 列出需要适配的 sqlc 方法名。生成器按 `primary` 和 `secondary` 的优先级各选一个字符串键，对其余字段按 Go 字段名排序，每次传入一个带名称和类型的值。例子取自[蓝图历史记录](../examples/wiki/src/internal/biz/schema_history.go)。

```go
schema := ops.SpaceID(space).SchemaID(t.Id)
err := schema.Label(f.Label).PropertyKey(f.Key).NewPropertyName(ctx, db.Q(ctx))
```

不同查询可以复用同一组键。缺少字段时当前类型上没有最终查询方法。这样在 SQL 新增必填参数时，旧调用会在编译期失败。每个不同的字段前缀需要一个生成类型，优先用于遗漏参数可能影响权限、版本或写入位置的操作。未列出的多字段查询继续使用 sqlc 的结构体参数。调用方要核对授权、传入正确的事务句柄，并在修改 SQL 后重新生成和编译应用。查询适配器无法保证两个同为字符串的业务值来自正确的对象。

写 SQL 时先消除同值参数。在 [Wiki 目录查询](../examples/wiki/schema/sql/queries/shared_directory.sql)中，主表和两处链接子查询都写 `sqlc.arg('space_id')`，调用方只传一次。在 SQLite 中想要复用命名参数，整条语句都用命名参数。混用匿名 `?` 时，sqlc 可能把同一个名字展开成多个参数。只需要影响行数时可用 [`:execrows`](https://docs.sqlc.dev/en/stable/reference/query-annotations.html#execrows)，由 sqlc 处理数据库错误与 `RowsAffected`，业务函数判断是否发生版本冲突。

### 多端共用初始数据

在 `codegen.custom` 中把同一份 `data` 交给多个模板。模板可用 `{{ $page := $.ProtoData "metaschema.v1.MetaSchema" . }}` 按插件请求中的 Protobuf 描述符解析一段输入。生成时用 Protovalidate 校验，结果为标准 ProtoJSON。TypeScript 调用 `fromJson(MetaSchemaSchema, {{toJSON $page}})`，文档模板可直接访问 `$page.title`。枚举、64 位整数和特殊类型都按 ProtoJSON 约定解释。外层分组、图标等应用信息可以用 JSON Schema 约束。[Wiki 起始模板](../examples/wiki/schema/custom_templates/starters/)展示了从一份输入生成前端和文档的用法。

### 界面和文档共用字段取值

当字段类型为字符串时，可以在模板里将有序的 `id`、`label` 记录绑定到该字段。示例数据与模板片段如下。

```yaml
delivery:
  - {id: pickup, label: 自提}
  - {id: ship, label: 配送}
```

```gotemplate
{{range .StringChoices "shop.v1.Order.delivery" .Data.delivery}}
- {{.label}} ({{toJSON .id}})
{{end}}
```

[`StringChoices`](../internal/codegen/string_choices.go) 使用本次插件请求中的字段描述符。未知字段、非单值字符串字段、重复标识和空白标签会使生成失败。生效的 `buf.validate` 字符串 `in` 列表必须与记录的标识集合相符，含空串。开放字符串允许只列出界面认识的值，应用仍需处理未知值。其他字段约束和业务校验继续由服务执行，菜单选项还要按权限过滤。

[Wiki 词表](../examples/wiki/schema/wiki/rules.yaml)同时供 [Go](../examples/wiki/schema/custom_templates/rules_go/)、[TypeScript](../examples/wiki/schema/custom_templates/rules_web/) 和[字段指南](../examples/wiki/schema/custom_templates/skill/field-guide.md.tmpl)使用。治理项另有颜色、优先展示和处理建议等属性，模板能直接读取这些属性。

### 从公开 RPC 生成 React 操作

全栈项目在 `sf.yaml` 中选择 [`react-actions`](../templates/codegen/web/react_actions.tsx.tmpl) 预设。

```yaml
codegen:
  custom:
    - name: commands
      preset: react-actions
      data: schema/bindings/actions.yaml
      out: web/pages
```

`schema/bindings/actions.yaml` 只声明展示方式和可选的 RPC 关联。

```yaml
buttons: {primary: "btn btn-primary", link: "text-link"}
menu: popup
guarded:
  checkout: {method: shop.v1.Cart.Checkout, as: primary, label: 结算}
  cancel: {method: CancelOrder, as: item, label: 取消订单}
```

```tsx
import { guarded, ui } from "@gen/pages/actions";

const submit = ui.primary("保存", "submit", { disabled: saving });
const checkout = guarded.checkout(access, openCheckout, { disabled: empty });
```

预设输出 `actions.tsx`，使用项目已有的 React、Radix DropdownMenu、Lucide 和 Protobuf-ES SDK。`item` 保留给菜单项，`Popup` 负责菜单的触发器和 Portal。普通按钮默认 `type="button"`。生成期检查公开方法的唯一性和样式名。渲染时通过传入的 `access.can(method)` 检查当前范围，点击时只执行传入的回调。应用保留确认、并发和失败处理。服务端仍须独立校验调用者及目标资源。参见 [Wiki 操作清单](../examples/wiki/schema/bindings/actions.yaml)。

### 挂载命令表单

全栈目标为公开的 `KIND_COMMAND` 生成 `commandForms`，无需 `react-actions` 预设。命令本身不创建路由，应用须在业务页面选择并挂载。例如[设备校准](../proto/testdata/factory/v1/machine.proto)由当前工厂和设备决定操作对象。

```tsx
import { commandForms } from "@gen/pages/controls";

const Calibrate = commandForms["/factory.v1.MachineService/Calibrate"];
// 在页面组件中返回
<Calibrate key={machineId} principal={user} transport={transport}
  fixed={{ plantId, machineId }} fields={["offset", "profile", "enabled", "cycles"]}
  invalidate={invalidate} />;
```

`fixed` 提供宿主确定的参数，`fields` 只列允许编辑的标量。作用域、敏感字段、不可变字段、仅输出字段和嵌套消息不能作为输入控件。切换目标或替换草稿时更换 React `key`。应用负责服务端授权和[刷新视图](guide.md#库房查询与视图失效)。参见[完整挂载和失败用例](../tests/web/commands/main.tsx)。备好 Go、Buf、npm、Python Playwright 与 Chromium 后，在仓库根目录执行 `bash tests/web/commands/verify.sh` 验证类型和浏览器行为。

### 读取视图

公开视图随 TypeScript SDK 生成 `views` 和 `readers`。例如 `readers.roster(transport, { spaceId }, { signal })` 通过 Connect-Query 调用服务并投影响应。`enabled: false` 跳过网络请求，返回空投影。当输入的 `page_token` 和输出的 `next_page_token` 都是隐式存在性的字符串，且视图只投影一个重复字段时，读取器自动翻页并检查重复令牌。其他视图保留单页语义。应用仍决定何时发起请求、刷新权限和保留草稿。

### 操作身份和只读工具

已有认证钩子可用 `biz.LookupRPC(ctx, msg.Descriptor().FullName())` 读取当前请求的 RPC 信息。中间件记录传输层给出的 `/包.服务/方法`。路径为空、路径未知或请求与路径不符都会返回 `false`。应用直接调用、上下文没有传输绑定时，只允许由唯一请求类型反查。新接口可复用请求类型，公开标记和资源种类仍按方法区分。授权仍要验证实际身份和数据库中的资源归属。

`preset: mcp` 生成工具目录。若需要从受限工具访问已有服务，可另外启用 `preset: mcp-read-client`，输出到 `gen/mcpclient`。它从对外服务中选择带 `mcp_tool` 的一元查询，为 [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) 生成参数 JSON Schema 和 Connect 调用。声明工具时必须具有明确的查询语义、非匿名访问策略、单项权限和绑定的字符串作用域。带事务或发出事件的工具会在生成阶段被拒绝。[Wiki 的适配层](../examples/wiki/src/internal/agent/tools.go)决定哪些权限属于只读、如何绑定空间和凭证、怎样返回业务错误。

## 持续更新项目

在应用工作区根目录执行 `buf generate`。上例将应用写入 `app/`。本地插件的 `project` 必须是相对于运行目录的子目录，每个目标单独指定。输入和输出要分开。请保留 `strategy: all` 并传入完整模型。按路径或类型过滤输入可能被识别为资源删除。

[Protobuf 插件响应](https://pkg.go.dev/google.golang.org/protobuf/types/pluginpb#CodeGeneratorResponse_File)可以声明输出文件，没有删除旧文件的操作。[Buf 的 clean](https://buf.build/docs/configuration/v2/buf-gen-yaml/#clean)会清理整份输出目录。为保留手写文件，指定 `project` 后，本地插件直接更新这个目录，向 Buf 返回执行结果。`out` 只给 Buf 的响应保留，示例使用独立的 `.buf/app`。不要把 `clean: true` 用于共享目录。`buf generate --output` 不会重定向 `project`。多个插件各自发布，不能跨插件回滚。

只需导出源码时，去掉 `project` 并将 `out` 改为一个独立目录。所有文件都经 Buf 写出。使用 `project` 时请为每个项目指定独立空目录，后续更新保留 `.sf/app.json`。新路径上已有同名文件且内容不同时，插件会停止发布。

### 文件归属

提交 `app/.sf/app.json`、生成源码和完整的 `app/internal/data/sql/`。若已有忽略规则匹配 `.sf/`，请单独将 `app.json` 纳入版本控制。本地锁文件 `.sf/app.lock` 不提交。

| 当前文件状态 | 再次生成的行为 |
| --- | --- |
| 只有生成器的内容变化 | 更新该文件。内容完全一致时保留修改时间 |
| 只有应用修改了文件 | 保留应用修改，仍以上一次生成内容为比较基准 |
| 同一文件两边都有不同的改动，或新路径已有不同内容 | 报告冲突，停止发布该项目 |
| 资源或方法已删除 | 清理清单中未改动的旧产物和空目录。改过的旧文件会报告冲突 |
| 其他手写文件、运行时数据 | 保留。其他插件自行管理它们的输出 |

未启用应用绑定的默认布局中，普通 RPC 以及 CRUD 服务的额外 RPC 按方法拆分到 `internal/service/<服务>.<方法>.rpc.go` 和 `web/server/handlers/<完整服务名>/rpc_<方法>.ts`。可直接实现单个方法，也可将业务和组件放在独立文件中。生成的路由、SDK、SQL 和汇总文件随契约更新。自定义整份服务模板时，由应用决定方法布局。重新运行 `npm run build` 会清理编译目录 `web/.build` 并重建页面，避免继续加载已删除的 JavaScript。

发生冲突时先保存手写内容，使用原始文件或独立导出的版本对照合并，再重跑生成。插件在暂存区完成构建和冲突检查，发布出错时尝试恢复原文件。若发布过程中进程被强制终止，检查 `.sf/app.pending/old/` 和版本控制中的原文件，确认恢复一致后移走残留的 `.sf/app.pending`。进程退出时系统会释放项目锁。

### 增量迁移

继续修改字段或 `google.api.resource_reference`，再执行 `buf generate`。首次生成创建基线 SQL 和 `atlas.sum`。之后先校验迁移历史、`crud-model.json` 和 `snapshot/schema.sql`。发生实际表结构变化时，PostgreSQL 和 MySQL 调用 [Atlas migrate diff](https://atlasgo.io/versioned/diff)，使用临时 Docker 开发库回放历史。SQLite 使用 Atlas 比较物理结构，另行同步引用触发器和类型记录，并在内存中校验。相同模型不会追加迁移。

插件只生成待审查的 SQL。它不连接部署库，也不执行 `apply`。从应用工作区审查新增文件后，独立部署步骤可执行以下命令。`DATABASE_URL` 指向待迁移的目标库。

```sh
atlas migrate validate --dir file://app/internal/data/sql/migrations
atlas migrate apply --dry-run --dir file://app/internal/data/sql/migrations --url "$DATABASE_URL"
atlas migrate apply --dir file://app/internal/data/sql/migrations --url "$DATABASE_URL"
```

### 字段编号与数据回填

[Protobuf 字段编号](https://protobuf.dev/programming-guides/proto3/#assigning)只在所属消息内有意义。生成器将资源身份、表名和编号连同物理列、逻辑类型及引用目标写入 `crud-model.json`。更新托管项目时，缺少存储模型或字段编号会停止规划。请从版本控制中还原与迁移历史一致的文件。

保留字段编号可以同时修改名称和放宽类型。例如把 `int32 count = 5` 改为 `int64 total = 5`。给历史行填值需要在新字段上声明来源或常量。

重跑 `buf generate` 即可。迁移先重命名列，再放宽类型、增加回填列、写入历史值，最后使用 Atlas 对比并回放剩余约束。回填只处理这次演进的历史数据。新建记录仍受正常必填校验约束。保留同一条规则继续生成，不会重复覆盖后续业务修改。

| 模型变化 | 生成行为 |
| --- | --- |
| 资源改名 | 更改消息名和资源类型时，将 `(sf.arch.v2.type_contract).crud.identity` 固定为原始资源类型，更新指向它的引用。数据库沿用原记录，客户端改用新服务名 |
| 同号改名 | 物理列名改变时生成列改名语句。若希望数据库列名不变，在新字段保留原来的 `field_contract.column` |
| 同号放宽 | 支持 `int32 → int64`、`uint32 → int64`、`uint32 → uint64`。后两种在服务器数据库上原本就使用 BIGINT |
| 新字段声明 `backfill.literal` | 按目标类型解析文本并回填历史行。时间戳使用 RFC 3339。唯一字段不能统一填同一常量 |
| 新字段声明 `backfill.from_field` | 按编号复制同一消息中上一版已存在、本次仍保留的字段。源字段可以改名。复制时检查类型及引用目标 |
| 已有字段新增回填规则或收紧为必填 | 仅回填原来为零值的行。旧数据中的空串、数值 0 和 false 都可能是合法业务值，启用规则前应确认业务语义 |
| 修改同名字段编号、复用已删除编号、缩窄或不兼容类型、改换引用目标 | 拒绝规划并保留原项目和历史。另设字段编号明确转换，或用分阶段数据迁移处理 |

为新必填字段提供常量或来源字段。编号只能表明身份，无法决定历史行的业务含义。同一轮回填不能互相依赖。唯一约束和外键仍需实际数据满足。已部署的旧客户端可能不识别新 JSON 键、字段掩码或超出旧类型范围的数值。部署时先更新读端再写入新范围，删除字段时在 Proto 中保留旧名和旧编号。

物理删除可能生成 `DROP TABLE` 或 `DROP COLUMN`。请检查 SQL、锁表时间和数据保留方案。历史校验和绑定存储模型，已有 SQL 文件不可改写。Node 的 SQLite 项目也会生成 Atlas 目录。

## 插件组合

同一次 Buf 调用中的多个插件读取同一批原始输入。应用插件调用共享的 [CRUD 生成器](../internal/plugin/sfcrud/)，用 [Buf protocompile](https://pkg.go.dev/github.com/bufbuild/protocompile) 在内存中编译新契约，再将展开后的描述符传给 Go、TypeScript、拓扑和生态生成器。所有目标都在临时目录中组装。插件不会启动 `sf` 或递归调用 Buf。

需要单独使用某一阶段时可安装 `cmd/` 下的对应命令，例如 `go install ./cmd/protoc-gen-sf-crud`。独立命令包括 `protoc-gen-sf-crud`、`protoc-gen-sf-go`、`protoc-gen-sf-typescript`、`protoc-gen-sf-errors`、`protoc-gen-sf-policy`、`protoc-gen-sf-topology` 和 `protoc-gen-sf-template`。自定义插件若需要读取展开后的 RPC，可先单独运行 `protoc-gen-sf-crud`，再把展开后的 API 和应用的导入依赖交给下一次 Buf 生成。
