# 生态对照

本仓库遵循**生态优先**：每项能力先核对 Protobuf / Buf / Kratos / Go 生态是否已有成熟方案并直接复用；只有生态确实缺失时才自研，且自研插件必须遵循标准 `protoc` 插件协议（`protogen` 读取 `CodeGeneratorRequest`、写出 `CodeGeneratorResponse`，经 `buf.gen.yaml` 的 `local:` 接入）。生成的项目只依赖成熟开源库，不导入本仓库或任何自研运行时包。

## 能力对照

| 能力 | 生态方案 | 本仓库的角色 |
| :--- | :--- | :--- |
| 字段 / 消息校验 | `buf.build/bufbuild/protovalidate`（`buf.validate` 注解）+ `buf.build/go/protovalidate v1.4.1` 运行时 CEL 校验器；Kratos `middleware/validate`；AIP `google.api.field_behavior` | 只生成 `internal/server/validator_gen.go`：`NewProtoValidator()` 用 `protovalidate.WithMessages(...)` 预编译公开 RPC 请求消息，`validateRequest()` 先跑 AIP 必填再跑 Protovalidate。**不生成校验代码、不手写规则**；Protovalidate 是运行时校验器，Go 不需要校验 codegen 插件 |
| API / gRPC / HTTP / OpenAPI | `protoc-gen-go`、`protoc-gen-go-grpc`、`protoc-gen-go-http`、`protoc-gen-openapi` | 直接经 `buf.gen.yaml` 调用，不包装 |
| 错误构造 | `protoc-gen-go-errors/v3`（读取 `(errors.code)` / `(errors.default_code)`） | 官方插件生成 `*_errors.pb.go` 的 `Error*` / `Is*`；`sf _plugin errors` 只补充官方注解无法表达的 `DefaultError*` / `i18n_key` / `retryable` 元数据（`*_error_helpers.pb.go`），不重复生成构造函数 |
| 错误码 / HTTP 映射 | Kratos `errors` 包 + `(errors.code)` | `sfopts.EffectiveErrorStatus` 优先读取官方注解，兼容旧 `(sf.v1.error).http_status` |
| 编译期选项解析 | 生成的 `internal/sfopts/sfv1/options.pb.go` 与 `internal/sfopts/kratoserrors/errors.pb.go`（`proto/` 下 `.proto` 为唯一源码）+ `proto.GetExtension` + `google.golang.org/genproto/googleapis/api/annotations` | 不再手写 `protowire` 线格式解析，`sf` CLI 自身不依赖 Kratos 运行时；源码协议目录不存放生成 Go 文件 |
| Schema 构建 / lint / breaking | Buf v1.76.0 | `sf lint` 直接调用 `buf lint` / `buf build` / `buf breaking` |
| 数据库访问 | sqlc v1.32.0 | 生成 `internal/data` 查询代码；`statements.go.tmpl` 的原始 SQL map 是绑定模式的逃生通道（见「已知重复」） |
| 迁移 / 快照 | Atlas v1.4.0 CLI | 迁移回放、schema inspect、`schema.json` |
| 依赖注入 | Google Wire v0.7.0 | 生成 `wire_gen.go` |
| AIP 分页 / 过滤 / 排序 / FieldMask / 必填 | `go.einride.tech/aip v0.87.0` | 直接复用；`aip_sql.go.tmpl` 仅因 AIP 没有 SQL translator 而自研 |
| 中间件（校验 / 恢复 / 日志 / 限流 / 熔断 / selector） | Kratos `middleware/*` | 直接复用；`sfpolicy` 只生成策略绑定与组合 |
| 缓存 / 并发 / 限流原语 | `hashicorp/golang-lru/v2`（+expirable）、`golang.org/x/sync/singleflight`、`golang.org/x/time/rate` | 生成代码直接使用 |
| 可观测性 | Kratos `contrib/otel/v3` | 直接复用 |
| 分层导入边界 | golangci-lint `depguard`（v2.16.0） | `sf lint` 优先调用 golangci-lint depguard（用 `internal/lint.LayerBoundaries` 渲染的临时配置）；未安装或无法完成时回退内置 AST 检查 |
| 复杂度 / 密钥扫描 | golangci-lint（`cyclop` / `funlen` / `gocognit` / `gosec`）+ gitleaks | `sf quality check` 优先调用外部工具，并把 `sf.yaml` 的复杂度阈值注入 golangci-lint 有效配置；内置 `gocomplexity.go` 与密钥正则仅在未安装外部工具时作为零依赖回退 |
| 文档站点 | Astro Starlight + `starlight-openapi` + `astro-mermaid` + LikeC4 | 直接复用；`sf docs build` 只负责生成 Markdown 与模型 |
| 拓扑图渲染 | Mermaid / LikeC4 | 直接复用渲染器；`sf _plugin topology` 只负责从 `sf.v1` 选项生成模型 |

## 自研插件与边界

以下能力生态中确实没有等价方案，因此保留自研，但全部遵循标准 `protoc` 插件协议，可独立接入任意 `buf.gen.yaml`：

| 插件 | 为什么自研 | 接入方式 |
| :--- | :--- | :--- |
| `sf _plugin errors` | 官方 `protoc-gen-go-errors/v3` 只生成 `Error*` / `Is*`，不表达默认消息、i18n key、retryable | `protogen` 标准插件，`buf.gen.yaml` 的 `local:` |
| `sf _plugin policy` | 生态没有从 Protobuf 选项生成 Kratos 鉴权 / 限流 / 幂等 / 缓存 / 审计中间件的等价插件；生成代码只组合 Kratos 与成熟库 | 同上 |
| `sf _plugin topology` | 拓扑模型来自 `sf.v1` 自有选项，生态无等价插件；渲染交给 Mermaid / LikeC4 | 同上 |
| `sf _plugin template` | 消费 `codegen.ProjectModel`、`__service__` 展开与增量同步，`protoc-gen-gotemplate` 不是 drop-in | 同上 |
| `aip_sql.go.tmpl` | AIP 提供解析 / 分页 / FieldMask，但没有 SQL translator | 模板生成，不新增运行时依赖 |

## 零依赖回退

- **分层检查**：`sf lint` 优先运行 `golangci-lint run --enable-only depguard`（配置由 `internal/lint.LayerBoundaries` 经 `internal/quality.RenderDepguardRules` 渲染）。未安装 golangci-lint、或 schema-only 临时目录尚未生成快照导致无法加载包时，回退到 `internal/lint.CheckLayers`（Go AST）。两条路径由同一份规则 spec 驱动，测试保证 `.golangci.yml.tmpl` 与渲染结果不漂移。
- **质量门禁**：`sf quality check` 以 golangci-lint（`cyclop` / `funlen` / `gocognit` / `gosec` / `depguard`）与 gitleaks 为主；`cyclop` / `funlen` 阈值由 `sf.yaml` 注入临时有效配置，不要求重写项目自身的 `.golangci.yml`。未安装外部工具时才运行内置复杂度与密钥检查，缺失工具会在报告中标注。
- **schema-only 目录**：`sf lint` 在临时目录中运行，不要求 golangci-lint 存在。

## 保留边界

- `templates/codegen/statements.go.tmpl` 只服务 `schema/bindings/app.yaml` 的动态命名查询逃生通道；sqlc 生成静态方法，无法表达运行期按名字选择语句。常规 CRUD 一律使用 sqlc query 文件。
- 迁移执行、校验与回放均由 Atlas 完成；`internal/dbsnapshot` 只为 `sf lint` 和文档生成提供零依赖的结构化表/关系元数据，不实现迁移引擎。
- `proto/` 源码树只放 `.proto` 与嵌入入口；`proto/sf/v1/options.proto` 的生成类型位于 `internal/sfopts/sfv1/options.pb.go`，`proto/kratos/errors/errors.proto` 的生成类型位于 `internal/sfopts/kratoserrors/errors.pb.go`，生成项目则位于各自模块内。`sf` CLI 自身不依赖 `github.com/go-kratos/kratos/v3` 运行时，Kratos 仅由本地安装的官方 `protoc-gen-go-http` / `protoc-gen-go-errors` 插件和生成后的应用使用。
- `sfpolicy` 的限流 / 缓存 / 幂等为进程内实现；多实例部署需要外部存储（如 Redis）或网关层限流。

## 版本基线

以下版本已对照本地 Go module cache 与 `goproxy.cn` 核实：

| 组件 | 版本 |
| :--- | :--- |
| `buf.build/go/protovalidate` | v1.4.1 |
| `buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go` | v1.36.12-20261204210525-474a40234d2e.2 |
| `github.com/go-kratos/kratos/v3` | v3.0.0 |
| `github.com/go-kratos/kratos/cmd/protoc-gen-go-errors/v3` | v3.0.0-20261123032133-56cfd65deee9 |
| `github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3` | v3.0.0-20261123032133-56cfd65deee9 |
| `google.golang.org/protobuf` | v1.36.12 |
| `google.golang.org/grpc` | v1.86.0 |
| `github.com/google/gnostic/cmd/protoc-gen-openapi` | v0.7.1 |
| `github.com/bufbuild/buf` | v1.76.0 |
| `github.com/sqlc-dev/sqlc` | v1.32.0 |
| `github.com/google/wire` | v0.7.0 |
| Atlas | v1.4.0 |
| `go.einride.tech/aip` | v0.87.0 |
| `github.com/hashicorp/golang-lru/v2` | v2.0.7 |
| `golang.org/x/sync` | v0.25.0 |
| `golang.org/x/time` | v0.16.0 |
| Go | 1.26.11 |
| Task | v3.55.0 |
| `modernc.org/sqlite` | v1.64.0 |
| `github.com/jackc/pgx/v5` | v5.14.0 |
| `github.com/go-sql-driver/mysql` | v1.11.0 |
| golangci-lint | v2.16.0 |

`github.com/envoyproxy/protoc-gen-validate` 使用另一套 `validate.rules` 注解，与 Protovalidate 不兼容，不引入。
