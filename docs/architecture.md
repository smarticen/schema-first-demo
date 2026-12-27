# 架构与生成边界

一份 Protobuf 契约同时描述消息、RPC、策略和架构。`sf` 在构建阶段生成项目代码。生成的应用可以脱离脚手架仓库独立编译、运行和部署。

```mermaid
flowchart TD
  R["proto/model 资源消息和引用"] --> X["sf _plugin crud"] --> P
  P[".proto + sf.arch.v2 + buf.validate"] --> B[Buf 描述符与 protoc 插件]
  B --> I["archir 兼容 sf.v1"]
  I --> L[拓扑检查 / 文档 / 模板]
  B --> D[独立读取原始选项和入口]
  D --> P1[应用证书]
  I --> P1
  P1 --> P2[Lean 定理与公理审计]
  B --> G[Go 与 Kratos 插件]
  B --> T[Protobuf-ES 与 Connect Query]
  I --> S[策略与注册表]
  I --> SQL[资源与目标表结构] --> DIFF[Atlas 迁移比较]
  DIFF --> M[版本化 SQL] --> A[Atlas 回放]
  A --> Q[sqlc] --> W[Go 服务]
  A --> N
  S --> W
  G --> W
  S --> N[Node.js 服务]
  T --> N
  T --> C[浏览器 SDK / React]
  C -->|Connect| W
  C -->|Connect| N
  W --> E[产物反射与接线检查]
  N --> E
  C --> E
  E --> P1
```

## 构建过程

1. [CLI](../internal/cli/generate.go) 识别 `proto/model/`、Proto 导入根或 `proto/api/`，读取可选的 `sf.yaml`。裸契约的模块和存储从 [Buf 描述符](../internal/cli/proto_source.go) 推导。纯模型在独立输出目录生成，未指定 `--out` 时 `sf verify` 使用临时目录。参见[目录和迁移规则](guide.md#目录和迁移)。
2. [archir](../internal/archir/) 合并旧版 `sf.v1` 与 `sf.arch.v2`。同一模型驱动语言选择、策略、分层、文档和拓扑。`sf lint` 检查端点、类型、依赖、分区、局部性和并发约束。同步依赖环会被拒绝，异步环仍需设计限流和背压。
3. [Buf](https://buf.build/docs/configuration/v2/buf-gen-yaml/) 调用官方插件和 [sf 的插件](../internal/plugin/)。Go 针对本地输入补足 `M` 映射。TypeScript 插件通过 [protogen 适配](../internal/plugin/protocol.go) 读取同一契约，无需填写 Go 包名。浏览器描述符和 SDK 排除内部服务。内部消息类型仍可用于进程内通信，不能把生成客户端当作访问控制。
4. [Go 插件](../internal/plugin/sfgo/) 和 CLI 复用 [生成器](../internal/codegen/)。独立调用时返回 `CodeGeneratorResponse`，在已有工程中生成时检查增量方法和文件归属。两种入口都根据服务与绑定生成适配代码、业务接口、Wire 依赖和测试。有 SQL 时，Atlas 在隔离库中回放版本，sqlc 从快照和查询生成静态方法。`db: none` 跳过整个数据层。
5. [TypeScript 生成器](../internal/plugin/sftypescript/) 将服务描述符组合为 SDK 和策略表。Node 目标还生成注册表、校验入口和本地队列。普通公开 RPC 使用 [React 工作台](../templates/typescript/console/)，CRUD 服务由 [Go 和 TS 共享的选择逻辑](../internal/codegen/starter_resources.go) 决定。应用自定义模板在首次 TypeScript 构建前执行。Go 全栈把 Vite 静态文件嵌入二进制，Node 用 `sirv` 提供静态资源。

[本地流水线投影](../internal/archir/pipeline.go)由两个后端共同使用。按有向端口关系连接各段，保留各自的并行度和排队容量。`topology.json` 的 `pipelines`、生成代码与文档使用同一份计划。数据局部性独立于算子组合。见 [Pipeline 与内存中的数据](pipeline.md)。

[资源插件](../internal/plugin/sfcrud/)通过独立 Buf 模块一次读取所有输入消息，生成普通 `proto/api/` 服务，避免把模型再次编译成 DTO。可用手写 API 与生成 API 组合。每个 CRUD 服务由 `cell.meta` 中的 `sf.starter = crud` 标识。资源类型按完整名称绑定。数据库引用独立于同步 RPC 依赖，只有全为必填的引用环会阻止单条记录创建。

[资源绑定](../internal/plugin/sftypescript/resource.go)从消息和方法描述符提取类型、标题、更新权限与字段，不需要配置第二套 UI schema。列表按目标资源合并 ID 查询，详情单独授权。独立 Node 和 Go 共享 SQLite 的列、索引、触发器和类型登记。PostgreSQL 与 MySQL 共享[目标表结构](../internal/codegen/resource_server.go)，以生成列和复合外键保证引用有效性。Atlas 在隔离库回放历史并生成增量，见[迁移流程](guide.md#postgresql-和-mysql-的增量迁移)。布局与业务文件由应用维护。

## 接口与运行时

| 路径 | 执行与约束 |
| --- | --- |
| Go 的 HTTP、gRPC 和全栈 `/rpc` | 复用 Kratos 的中间件、同一 Registrar 下的策略实例和身份钩子。受保护的 RPC 先认证、校验权限和角色并限流，再执行 AIP 必填检查与已预编译的 Protovalidate。作用域检查、缓存和幂等重放在输入校验之后。Connect-Go 处理浏览器一元和服务端流。 |
| Node 的 `/rpc` | Connect Node 在解码前执行身份和限流检查，消息经过 AIP 必填检查与 Protovalidate。请求级超时涵盖鉴权、处理器和流迭代。限时结束后应用仍须响应 `ctx.signal`。 |
| Go 进程内单元 | 用例或绑定应用在 `RegisterArchitecture(*biz.ArchRuntime)` 注册工作单元。Wire 构造运行实例，Kratos 管理启动和停止，停止时反序排空。 |
| Node 进程内单元 | `openServices` 将类型化单元传入 `open(options)`。`options.cells[服务全名].send(...)` 提交工作。停止时先关闭应用处理器，再排空单元。 |
| 浏览器 | `createBrowserClients` 暴露一元和服务端流。React 组件使用 Connect Query 与 TanStack Query 管理请求状态及缓存失效。 |

[IoT Twin](../examples/iot-twin/README.md) 把乱序设备读数交给环形缓冲和分片，再由流水线与 Actor 完成决策。Wiki 的 [协作入口](../examples/wiki/out/wiki/internal/biz/stream.go) 校验会话、角色和文档归属，浏览器用 Yjs 合并更新，数据库保存正文，在线状态在进程内维护。跨实例广播、持久化消息投递和工作流恢复需要额外基础设施。详见[建模与可执行范围](architecture-v2-design.md)。

## 所有权与再生成

| 需要修改 | 维护位置 | 检查重点 |
| --- | --- | --- |
| 协议、字段号、权限、并发约束 | `proto/model/` 或 `proto/api/` | Buf 兼容性、拓扑和生成后的实际策略 |
| 数据结构 | `internal/data/sql/migrations/` 或 `schema/sql/migrations/` | 保留已执行历史。自动追加的版本已经计算校验和。手写 SQL 经审阅后用 `sf migrate hash` |
| Go 业务 | `internal/biz/` 与应用绑定 | 初始 CRUD 层用 `.sf/crud-layers.json` 跟踪。保留独立扩展文件，手改与模型变更冲突时先合并 |
| Node 业务 | `web/server/handlers/` 与 `web/server/cells/` | 首次生成后由应用维护。新增 RPC 需补充实现 |
| 页面与组件 | `web/src/` | 避开 `src/gen/`。覆盖移动端、键盘操作、失败与重试 |
| 生成规则 | `.sf/templates/` 或 `schema/templates/`，自定义目录由 `codegen.custom` 指定 | 首次生成、二次生成及用户代码保留 |

Go 增量同步用 AST 和摘要识别已修改的方法。带 `DO NOT EDIT` 的文件由生成器维护。Node 删除契约后会清理对应的 SDK 和注册表引用，原处理器保留供迁移。复用 `--out` 时，`.sf/schema-inputs.json` 记录已复制的契约摘要，遇到本地编辑会提示合并。切换目标或数据库时使用新目录。

Todo 和 Wiki 的 `out/` 已有 Git 跟踪的业务源码。清理前先检查 `git ls-files examples/todo/out examples/wiki/out`。使用 [IoT Twin](../examples/iot-twin/) 可以查看将全部业务作为输入模板管理的布局。

## 验收

`sf prove` 校验源模型、消息、服务、通道与适用的本地工作单元。`sf verify --prove` 增加实际产物检查。`sf prove --generated <应用目录>` 用于复核已有构建。支持的行为、工具依赖与反例见[语义一致性](semantic-consistency.md)和[形式化模型](../formal/lean/README.md)。

`task verify:all` 覆盖工具链、Buf 绑定一致性、Lean、示例建模、框架、两套网页后端、Todo 与 IoT Twin。Wiki 还有独立前端测试，运行 `(cd examples/wiki && task verify)`。质量检查、真实浏览器操作、并发测试和测量范围见[交接记录](HANDOFF.md)。
