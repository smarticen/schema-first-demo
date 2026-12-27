# sf 交接记录

更新于 2026-12-27。参见[快速开始](../README.md)、[使用指南](guide.md)、[架构边界](architecture.md)、[建模范围](architecture-v2-design.md)和[生态选型](ecosystem.md)。

## 从 Protobuf 生成应用

[工作室](../examples/studio/proto/model/studio/v1/studio.proto)用一个文件描述客户、成员、项目、项目成员、任务。`sf dev -d examples/studio --target fullstack -o ./out/studio` 可直接生成并启动。`typescript` 使用同一套页面和 Node 服务。三个目标的验收命令与可复制模型见[多资源应用](guide.md#多资源应用)。

原有上限来自服务选择函数、存储投影和页面入口都只保存一个资源。[CRUD 插件](../internal/plugin/sfcrud/)先把 `proto/model/` 转成普通 API。Go 和 TypeScript 共用[资源与引用解析](../internal/codegen/starter_resources.go)，一次为五个资源生成 25 个 RPC。输入可以是多个文件，也可以直接写多个标记的服务。每个目标只包含所选的本地服务。

- [插件测试](../internal/plugin/sfcrud/gen_test.go)覆盖跨文件引用、循环、字段编号、显示字段和错误配置。[应用测试](../internal/cli/crud_models_test.go)检查独立 Buf 输出、三种目标、兼容性和文件归属。
- [浏览器验收](../tests/web/studio.mjs)使用真实服务，验证两种视口、关联跳转、按外键筛选、批量读取名称、重复分工、删除保护、回滚及权限。`npm --prefix tests/web run studio` 可单独复跑。
- 这部分采用插件、数据库和真实应用测试验证。关系投影和 SQL 触发器尚无 Lean 证明。

### 数据库与模型演进

工作室可以使用 `--db postgres` 或 `--db mysql`，默认保留 SQLite。目录、连接与迁移操作见[增量迁移](guide.md#postgresql-和-mysql-的增量迁移)。

- [目标结构生成器](../internal/codegen/resource_server.go)从相同资源描述生成声明式 SQL。[Atlas 规划](../internal/cli/atlas_crud.go)在隔离库比较目标和历史，在临时目录回放候选，追加新版本。`sf migrate diff --dry-run` 可以预览。`sf dev` 启动前迁移开发库，正式部署独立应用迁移。
- 有效关系使用生成列、复合外键和唯一索引。Go 和 Node 的连接池默认 16，行锁保护掩码更新。历史数据转换、强制回填及部署窗口需要应用负责人审阅。SQLite 的 Go 与全栈项目可以追加普通可选列和可选引用。Node SQLite 仍由独立工作线程管理。
- [四组集成测试](../tests/web/studio-database.mjs)覆盖两种后端与 PostgreSQL 17、MySQL 8.4 的组合。运行 `task test:studio:databases`，在空库操作五个资源，再增加任务备注、审核人，验证旧数据、无效引用回滚、删除保护、历史不变及重复生成。该验收未测定生产吞吐上限。

### 显式服务与流水线

`examples/inventory/` 只有三个契约。用 [库存服务](../examples/inventory/proto/api/stock_item/v1/stock_item.proto)、[错误契约](../examples/inventory/proto/api/stock_item/v1/error_reason.proto) 和[流水线](../examples/inventory/proto/api/frames/v1/frames.proto) 直接生成三个独立目标。

```sh
go install ./cmd/sf
sf verify -d examples/inventory --target go -o ./out/inventory-go
sf verify -d examples/inventory --target typescript -o ./out/inventory-node
sf verify -d examples/inventory --target fullstack -o ./out/inventory
sf dev -d ./out/inventory
```

- [入口](../internal/cli/proto_source.go) 处理目录、模块和首次存储选择。[纯模型追加资源](../internal/cli/crud_migrations.go)在 SQLite 的原始历史完整可复现时追加新表或可选列并更新校验和，手写 SQL 由应用维护。显式 `db: none` 禁用数据库，非 CRUD 业务表需自行提供迁移。
- [Go 插件](../internal/plugin/sfgo/) 可经 Buf 独立生成应用层。CLI 调用同一份生成计划，保留增量方法、绑定、模板和手写文件。官方插件继续处理 Protobuf、gRPC、HTTP、OpenAPI 及标准错误码。
- [TypeScript 插件](../internal/plugin/sftypescript/) 生成 SDK 和 Node 文件。普通服务提供可调用的 React 接口工作台。`sf.starter=crud` 选择内置资源页面和存储。Todo 的专属实现留在 [示例布局](../templates/todo/)。
- CLI 负责选择布局、跟踪文件归属和运行 Buf、Atlas、sqlc、Wire、npm。业务实现仍然由应用开发者维护。详见[生成边界](architecture.md)和[独立插件用法](guide.md#内置-multicall-protoc-插件可独立接入任意-bufgenyaml)。

### 仍由默认布局决定的行为

| 事项 | 当前约定 |
| --- | --- |
| 模块与目录 | 默认目标为 Go。源文件按导入路径放到 `proto/api/`，Go 绑定按源路径位于 `api/`。自定义项目选项写在 `sf.yaml`，自定义布局通过 `sf new -r` 提供 |
| Web 入口 | 默认前端目录是 `web/`。工作台使用实际注册服务的描述符，已有应用页面由项目维护。公开服务中的客户端流与双向流需要支持它们的传输 |
| 多资源 | 所有本地公开的 `sf.starter=crud` 服务共享应用数据库。引用为 UUID，支持一对一、一对多和带属性的多对多。三种数据库均可使用，涉及数据转换的变更需显式迁移 |
| 构建与增量 | Buf 的标准响应只描述要生成的文件。CLI 负责应用布局、历史校验、增量合并、工具调用和输出清理。生产身份、业务规则和具体流水线算法需要实现 |

## 检查应用模型

框架协议和测试输入在 [proto/](../proto/)，三套生成绑定在 [gen/go/](../gen/go/)。示例、生成应用和 `--schema-only` 都在项目各自的 `proto/api/` 写业务契约，配置和共享协议分别在 `proto/conf/`、`proto/third_party/`。

`sf lint --strict-auth` 检查模型约束和对外方法的访问控制。有 Git 基线时加 `--breaking` 比对 HEAD。日常生成应用无需 Lean。安装 [Elan](https://github.com/leanprover/elan) 后，`sf prove` 可独立核对模型，`sf verify --prove` 还会验证实际产物。命令、覆盖范围和故障定位见[语义一致性](semantic-consistency.md)。

## 当前验收链路

在仓库根目录执行。已有产物优先用 `prove --generated`，该命令保留现场。只在可信的工程上执行探针。

```sh
sf verify --dir examples/articles --out ../article-app --proof-out ../Article.lean
sf prove --dir examples/articles --generated ../article-app --check ../Article.lean
sf verify --dir examples/articles --target typescript --out ../article-node
sf prove --dir examples/articles --generated ../article-app --peer ../article-node --out ../Paired.lean
sf prove --dir examples/articles --generated ../article-app --peer ../article-node --check ../Paired.lean
task test:polyglot
task test:wire
task test:semantics
task test:capacity
```

- `internal/semantics` 直接读取原始选项。它和 `internal/archir` 各自识别部署、依赖、通道与可执行路由，检查生成入口及原始定义是否丢失。
- `internal/conformance` 从项目回读实际 Go 构造函数、编译后的服务注册与消息、TypeScript 声明与产物、Connect SDK 和浏览器入口。修改方法绑定、队列容量、输入字段、依赖 DTO、鉴权或编译产物时，证书不能代替重新验证。
- `sf prove` 是独立的可选检查。Lean 直接读取完整的 `FileDescriptorSet`，对照声明、生成计划和实际观测。`--require-bindings` 要求本目标的每个本地单元都有 RPC、类型化工作单元或可执行流水线接线。
- 入口文件和扩展定义在七个插件中统一检查。`Coverage.lean` 负责检查整体接线，防止漏掉整条路径。`Faults.lean` 负责错误状态、别名和消息隐藏。对有本地浏览器路由的全栈应用，`connectAgree` 核对 Go Connect 与 TypeScript SDK 返回的错误响应。
- [Access.lean](../formal/lean/SfCore/Access.lean) 从每个 RPC 的策略推导应当测试的身份，核对探针记录的权限、角色、校验次数、状态和原因。没有通过凭据校验的请求不能提前获得字段诊断。每个方法还必须有一次允许进入输入校验的实测记录。
- `--target` 在纯模型上临时选定生成或验证目标。`--peer` 用同一份描述符分别检查两个实际后端，再检查 [Comparison](../internal/modelproof/paired.lean.tmpl) 中的联合定理。没有本地工作或两端显式部署分工不同会被拒绝。两端都须是可信的项目。
- `task test:polyglot` 直接核对同一库存模型生成的两套应用。两套 SDK 分别访问 Go 和 Node，第三个 Go 客户端重放 SDK 的写入，核对并发幂等、64 位整数、纳秒、局部更新与缓存。只改一端的错误国际化键时，两端各自验证通过，跨端证明必须失败。
- `task test:semantics` 让两种后端处理同一个内部流水线模型。`task test:browser` 另外走真实 HTTP，覆盖默认 404、只有元数据的 400 和改写为 429 的库存错误，以及桌面与手机操作。

### 模型覆盖

| 样本 | 节点 | 内部边 | 同步边 | 已声明容量的边 | 线性链 |
| --- | ---: | ---: | ---: | ---: | --- |
| [通用 Pipeline](../proto/sf/arch/v2/examples/pipeline.proto) | 3 | 2 | 0 | 2 | 三段，在途上界 119 |
| [Todo](../examples/todo/proto/api/) | 2 | 2 | 1 | 0 | 无 |
| [Wiki](../examples/wiki/proto/api/) | 8 | 18 | 10 | 0 | 编译单元有分支，业务负责路由 |
| [文章管理](../examples/articles/proto/api/) | 1 | 0 | 0 | 0 | 无 |
| [IoT Twin](../examples/iot-twin/proto/api/) | 5 | 6 | 3 | 3 | 存在反馈，业务负责路由 |

所有行都检查同步无环、内外端点、已声明的正容量、消息引用和 RPC 契约。线性链还检查节点唯一、路由覆盖、端口消息类型、任务守恒、容量上界及有条件的排空。Wiki 和 IoT Twin 的图证明未覆盖分支或反馈的实际调度。需要链证明时用 `--require-pipeline` 把缺少可执行链或未解决的路由视为失败。

[证明边界](architecture-v2-design.md#5-lean-4-证明与工程验收)和[独立复验](../formal/lean/README.md)列出检查范围。`--evidence-out DIR` 导出原文、报告和证明。`--check-evidence DIR` 重新采样并逐文件比对，不执行包内程序。离线报告无法证明采样来源。业务实现、重试、补偿和投递行为仍需实际验收。

## 可以直接使用的功能

快速生成一个自己的应用，在仓库根目录运行以下命令。已有 `sf` 时可直接从 `sf new` 开始。

```sh
go install ./cmd/sf
sf tools install
sf new ../inventory --target fullstack --resource stock_item \
  --fields "label:string,available:bool,count:int64,release_date:timestamp"
sf dev --dir ../inventory
```

`--target fullstack` 生成 Go 服务和 TypeScript 网页，换成 `--target typescript` 可让前后端都使用 TypeScript。每个 CRUD 资源附带 SQLite、增删改查、分页、类型化表单和局部更新。[文章管理](../examples/articles/README.md)展示了如何只保留模型和迁移，生成同一套可运行应用。

用 `sf new tasks --target fullstack` 创建 Kratos v3 后端与 React 网页，或用 `sf new tasks --target typescript` 创建 Node.js 后端与同一套网页。两个命令二选一，在项目内运行 `sf dev`，打开 [127.0.0.1:8000](http://127.0.0.1:8000/)。应用具有真实 SQLite 持久化、校验、鉴权钩子、筛选、编辑和删除。默认 `sf new tasks` 仍然创建 Go 后端。

已有契约可以直接放在 `proto/api/`，按需提供 `sf.yaml`。运行 `sf verify --out ../app`，把应用生成到独立目录。[库存契约](../proto/testdata/stock/v1/stock.proto)展示了没有 Todo、SQL 或 `go_package` 的服务。Node 的业务入口在 `web/server/handlers/`，Go 的用例在 `internal/biz/`。自定义方法需要实现业务逻辑，缺少实现时返回明确的未实现错误。

## 常驻数据的 Pipeline

[通用示例](../proto/sf/arch/v2/examples/pipeline.proto)描述检查、计算和发布三段。`DATAFLOW_PIPELINE` 指定算子并行度，`COMPOSITION_COMBINATOR_PIPELINE` 表达连接关系，`BOUNDED_BLOCK` 控制背压。`MOVE_COMPUTE_TO_DATA` 独立描述数据局部性。ETL 和 ELT 都是场景。原有分析任务保留在 [Arrow 窗口聚合](../proto/sf/arch/v2/examples/workloads/arrow_window.proto)，保持原包名和架构 ID。

```sh
sf new ../compute --schema-only --target go
sf add pipeline frames --dir ../compute --stages decode:2,gray:4,collect:1 --capacity 32
sf lint --dir ../compute --strict-auth
sf verify --dir ../compute --out ../compute-go --require-pipeline --proof-out ../Application.lean
sf prove --dir ../compute --generated ../compute-go --require-pipeline --check ../Application.lean
sf docs export --dir ../compute --out ../compute.md
```

上述三个入口队列各有 32 个位置，三个阶段并行度合计 7，证书上界为 103。仓库根目录的 `task test:capacity` 让 Go 和 Node 分别阻塞末段，验证第 104 个提交等待、103 份回执互不重复。仓库示例的队列分别为 64、32、16，故上界不同。在 `topology.json` 的 `pipelines[].stages` 中查看执行顺序、类型和每段队列容量。Go 调用 `biz.NewFramesDecodeLocalPipeline` 并注册给 Kratos，Node 调用 `options.cells["frames.v1.FramesDecodeService"].send`。大块数据由应用持有，阶段之间只传 `slot`、`generation`、`offset` 和 `length`。计算内核、内存分配和复用由应用实现。见[接入说明和释放条件](pipeline.md)及[双语言图像计算](../tests/pipeline/README.md)。

## 审查发现与修正

| 审查发现 | 本轮处理 | 可复核入口 |
| --- | --- | --- |
| 同数量的错误权限、任意非空角色、构造时被改写的中间件链可能通过 | 加入等量替换与无关角色挑战，检查切片重写和别名。默认错误回复拒绝额外头与详情 | [准入规则](../formal/lean/SfCore/Access.lean)、[Go 中间件](../internal/conformance/goprobe/adapters.go)、[TS 反例](../internal/conformance/tsprobe/check_test.go) |
| 只比生成计划会漏掉代码中的错误 | 读取真实路由、入口和客户端等产物，检查外部类型的传递引用。加入篡改后的全栈项目和 Node 独立算子回归 | [全栈反例](../internal/cli/conformance_test.go)、[独立算子](../internal/cli/stage_conformance_test.go) |
| 同名类型、相同预算或两个相同的错误实现可能被误判一致 | 每个服务和端口保留全名或可逆索引，独立验证中间值、回执、余额与状态。检查打包与非打包的等价编码 | [执行对照](../tests/pipeline/semantics/)、[实际互通](../tests/wire/) |
| 固定路径被抢先匹配，Query 指向错误方法，编译表面上仍正常 | 检查 Kratos 路由的实际匹配、DTO 绑定、Connect Query 和应用 CRUD 的操作身份 | [Go 探针](../internal/conformance/goprobe/)、[TypeScript 探针](../internal/conformance/tsprobe/) |
| Node 邮箱可能在已提交后报告取消，幂等超时请求可能重复进入内核 | 同步提交和生成回执，等待旧内核退出后才释放幂等键 | [邮箱](../templates/codegen/node_cell_runtime.ts.tmpl)、[策略](../templates/typescript/server/policy.ts) |
| 协议、配置和 Go 绑定散落在源码目录 | 框架和应用各自统一协议根，保留 Go 生成包路径，默认 Buf 计划分开生成 API、选项和配置，防止重复覆盖 OpenAPI | [目录检测](../internal/cli/proto_layout.go)、[生成一致性](../proto/layout_test.go) |
| 外部描述符改过扩展号或嵌套字段，读取时可能丢失边或策略 | 拒绝不兼容的扩展、字段类型、编号、枚举和未识别的模型字段。七个插件使用真实 protoc 结果作反向验证 | [选项检查](../internal/sfopts/schema.go)、[协议测试](../internal/plugin/schema_test.go) |
| 导入共享消息时，无关部署清单可能改写本地语言，未生成的同进程服务可能被漏接 | 从应用输入选择清单和服务，显式追踪依赖，区分本地提供方和远端通道。Node 和浏览器保留消息，过滤无关 RPC | [入口选择](../internal/archir/inputs.go)、[跨包验收](../internal/cli/model_inputs_test.go) |
| 同一套 Go 接口生成和模板可能使用不同的导入映射 | 从 `protoc-gen-go` 读取 `M` 映射，供标准插件、Go 模型和 lint 复用，保留插件自身的覆盖 | [Go 生成计划](../internal/cli/bufplan.go) |
| 协议改名或取消 HTTP 后，旧 Go 绑定仍能参与编译 | 分计划暂存绑定。只移除带生成标记、摘要匹配且由上轮记录的文件。无 Go 服务时中止应用生成 | [文件归属](../internal/cli/go_bindings.go)、[再生成测试](../internal/cli/nosql_test.go) |
| 条件式结论被当作已验证实现，重放可能遗漏应用 | 从编解码往返律推导包装行为。逐项核对具体应用的数据、定理类型和重放文件中的证明体，加入正反例 | [独立检查](../internal/modelproof/obligations.lean.tmpl)、[导出回读](../formal/Export.lean) |
| Wiki 有 14 处未显式声明鉴权，16 处 JSON 字段名绕过路径展开问题 | 声明 4 个公开入口及 10 个受保护入口。升级 Kratos 路径展开实现，恢复原 JSON 名，验证 Git HEAD 兼容性 | [Wiki 协议](../examples/wiki/proto/api/)、[Kratos 版本](ecosystem.md#kratos-路径参数) |
| 流水线只生成单个算子，示例混合了执行方式和特定数据格式 | 两种语言使用同一份线性流水线计划，按端口连接，保留独立并行度、背压与取消语义 | [流水线投影](../internal/archir/pipeline.go)、[图像计算](../tests/pipeline/) |
| 可选 Go 库在初次引用时由 `tidy` 选择版本 | 按实际导入的包补齐 go-streams、go-disruptor 和 suture 的验证版本，保留项目依赖选择和本地替换 | [依赖处理](../internal/cli/runtime_modules.go) |
| 运行时单元能生成但缺少启动、停止和业务调用 | Wire 注入运行时，用例或绑定应用通过 `RegisterArchitecture` 注册，Kratos 管理启停，按注册逆序排空 | [生命周期模板](../templates/codegen/arch_lifecycle.go.tmpl)、[多范式竞态测试](../internal/cli/arch_v2_test.go) |
| 两个示例只能证明契约可生成 | Todo 写入成功后发送脱敏审计事件。Wiki 接入审计 Actor 和编译流水线，文档合并继续使用 Yjs | [Todo](../examples/todo/README.md)、[Wiki](../examples/wiki/README.md) |
| 没有贯穿多种并发方式的独立应用 | IoT Twin 在一条遥测路径中组合有界缓冲、分片、流水线、反馈单写者和副本合并，测试乱序、重复、重启和并发 | [IoT Twin](../examples/iot-twin/README.md) |
| 新旧选项双写、语言和本地部署边界模糊 | 新契约使用 `sf.arch.v2`，统一读取旧声明。检查权限冲突、同步环、消息和端口、分片键、位置和进程内跨部署调用 | [archir](../internal/archir/)、[选项兼容](../internal/sfopts/options.go)、[拓扑检查](../internal/lint/) |
| 硬编码资源模板，空白项目依赖 SQL 示例 | 资源、错误、迁移和单元均可覆盖，Go 支持 `db: none`，SQLite 可显式生成待审阅的建表草案 | [模型模板](../templates/codegen/)、[无数据库应用](../internal/cli/nosql_test.go) |
| 前端缺少自动生成的客户端和可切换的后端 | Buf 调用 Protobuf-ES、Connect Query 和 `sf _plugin typescript`。浏览器 SDK 使用同源 `/rpc`。内部服务不进入浏览器调用表 | [TS 插件](../internal/plugin/sftypescript/)、[跨进程验收](../internal/cli/web_e2e_test.go) |
| 并发写入、流式请求和缓存可能绕过契约约束 | Go 多种传输复用同一策略状态，支持取消等待、幂等冲突检查和读缓存失效。Node 在鉴权、处理和流迭代共享截止时间，审计覆盖失败、缓存和重放 | [Go 策略测试](../internal/cli/policy_transport_test.go)、[Node 测试](../templates/todo/node/test/server.test.mjs) |
| SQLite 列定义相同，模型换型可能误读旧值 | CRUD 资源记录 Protobuf 类型。Go 回放迁移并在启动时比对，Node 在启动时核对列和类型。旧库需追加已审阅的迁移 | [类型登记](../internal/codegen/resource_signature.go)、[升级说明](guide.md#变更资源的存储类型) |
| 只更新开关时也要求重传必填标题 | 两端对标准扁平更新请求按 `update_mask` 应用必填检查。保留请求级 Protovalidate 约束，网页同步必填标记 | [识别规则](../internal/codegen/update_mask.go)、[SDK 验收](../internal/cli/testdata/resource.mjs) |
| 局部更新可能覆盖另一请求修改的字段 | 内置 Go Todo 的三种 SQL 仓储仅更新指定列。新生成的 SQLite 资源用同一事务读取、合并和写入，忽略仅输出字段并检查不可变字段 | [仓储模板](../templates/todo/go/internal/data/todo.go.tmpl)、[并发资源回归](../internal/cli/testdata/resource/article_test.go) |
| 文档测试缺服务全名，PII 清单期望过期 | 恢复全名，断言真实敏感字段，增加并发、状态、位置、监督和生成边界信息 | [文档生成](../internal/cli/docgen.go)、[Todo 文档测试](../internal/cli/cli_test.go) |

## 生成和再生成

- `sf new ../blog --schema-only --target fullstack --resource article` 生成首个 CRUD 契约和 SQLite 迁移。每个 CRUD 服务独立标记 `sf.starter=crud`。省略 `--resource` 时创建空模型，可继续添加流水线或服务。
- `sf add resource article --fields "title:string,published:bool" --with-migration` 在 Go 或全栈 SQLite 项目创建契约及迁移草案。审阅后运行 `sf migrate hash`、`sf migrate validate` 和 `sf verify`。新增接口的访问权限由应用显式授予。TypeScript 目标省略 `--with-migration`，实现注册表中的处理器与存储。
- `sf add cell audit --paradigm actor` 支持 `actor`、`sharded`、`pipeline`、`ringbuf` 和 `crdt`。Go 通过业务内核接线。Node 为前三种生成类型化队列、注册表和初始内核，其余两种保留拓扑并给出提示。两端省略背压时默认每个分片等待容量为 256。`sf add cell` 明确选择 `DROP_NEWEST`，超载返回错误。Go 类型化入口为 `New<Name>Mailbox` 和 `New<Name>Stage`。
- `sf template export` 导出可覆盖模板。`sf template export --layout --target typescript ../layout` 导出完整布局，随后用 `sf new ../custom -r ../layout` 创建项目。`codegen.custom` 支持项目级与服务级的扩展生成。
- 已编辑的处理器、业务内核和 UI 由应用维护。`src/gen/`、`server/gen/`、`*.pb.go`、`*_gen.go`、`wire_gen.go` 和 sqlc 快照由生成器维护。删改契约后运行 `sf verify`，检查保留的手写业务是否需要迁移。
- Todo 和 Wiki 已有 Git 追踪的 `out/` 业务代码。勿整体删除这些目录。需要独立验证时使用不带 `--out` 的 `sf verify --dir examples/todo`。`internal/sfopts/` 只保留读取和校验逻辑。

## 复现验收

在仓库根目录运行。Go 版本要求见 [go.mod](../go.mod)，工具版本见 [mise.toml](../mise.toml)。Node 使用 22.13+ 的 22 系列或 24+。应用的 npm 依赖使用锁文件安装。

```sh
go install ./cmd/sf
sf tools install
task verify:all
(cd examples/wiki && task verify)
go test -race -count=1 -timeout=30m ./internal/{archir,sfopts,lint,codegen,semantics,modelproof,plugin/...,conformance/...,quality} ./proto
go vet ./...
golangci-lint run ./...
git diff --check
```

`task verify:all` 包含工具诊断、协议一致性、形式化证明、四个应用的模型与实际产物、框架测试、双端契约比对、跨语言编解码、逐请求轨迹、满载排空及驻留内存图像计算。浏览器端对两种后端独立执行 `task test:browser`。

```sh
(cd formal/lean && lake build)
protoc -I proto --descriptor_set_out="$(mktemp)" \
  proto/sf/arch/v2/arch.proto proto/sf/arch/v2/examples/*.proto \
  proto/sf/arch/v2/examples/workloads/*.proto
PIPELINE_PASSES=0 task test:pipeline
task test:browser
task bench:web
```

Lean 4.37.1 的重放程序按声明来源、名称、类型和证明体逐项比对。定理总数包含编译器生成的辅助声明，验收依据是[具名义务清单](../formal/Export.lean)和实际检查器退出状态。回归包括[1,024 个服务的同步链](../internal/modelproof/certificate_test.go)和[128 段的流水线](../internal/cli/pipeline_docs_test.go)。

浏览器测试和压测都启动新应用，用完清理。已安装 Chrome 时可用 `CHROME_PATH` 指定绝对路径。见[详细步骤](../tests/web/README.md)。

## 本机历史基线

下表记录增加逐段校验前的性能基线。2026-12-26 在 Apple M3 Max、Go 1.27.5、`GOMAXPROCS=4` 和 Node.js 22.22.2 上执行。下表是三次独立测量的中位数。Go 和 Node 的实现、编译器和运行时不同，关注同一行内三种调度方式的差异。

每种模式处理 64 个槽位，每个槽 8 帧，每帧 256 × 256 个 RGBA 像素，累计 128 MiB。输入占 16 MiB，复用两个 4 MiB 的工作区。计时包括计算、排队、回执校验和计数，排除预热、编译和最终 CRC32。直接并行和流水线的计算并行度均为 4，流水线的检查、计算、发布并行上限依次为 2、4、1。

| 目标 | 工作量 | 串行直接调用 | 四路直接并行 | 三段流水线 |
| --- | --- | ---: | ---: | ---: |
| Go | 灰度 | 30.76 ms | 7.93 ms | 8.66 ms |
| Go | 灰度和六次卷积 | 189.97 ms | 47.57 ms | 49.15 ms |
| Node | 灰度 | 49.84 ms | 20.50 ms | 38.04 ms |
| Node | 灰度和六次卷积 | 370.12 ms | 99.79 ms | 108.16 ms |

各模式两端输出一致。灰度的末轮 CRC32 为 `3080726708`，灰度和六次卷积为 `340608972`。本次计算密集负载下，流水线相对同计算并行度的直接调用多耗时约 3.3% 和 8.4%。当每批只有几十微秒的工作时，排队和消息处理的占比更高。单一计算内核优先比较直接并行或批处理。多段需要各自限流、按容量等待、传播错误和停机排空时，采用流水线并测量实际尾延迟。

`task bench:web` 使用 32 个本地连接发出 Connect JSON 请求。每次建库写入四条任务，预热 2 秒，设置 10 秒采样，每个响应都检查状态和四条记录。下表为三次采样的 RPS 和延迟中位数，成功数为三次合计。六次采样均无超时、非 2xx、请求错误或记录数不符。

| 服务 | `ListTodos` 每秒请求数 | p50 | p99 | 成功数 |
| --- | ---: | ---: | ---: | ---: |
| Go / Connect-Go | 19,070 | 1 ms | 7 ms | 628,985 |
| Node / Connect Node | 11,594 | 2 ms | 5 ms | 381,859 |

这是回环地址上的重复读取，使用默认缓存策略。实际应用需要按数据规模、读写比例、缓存命中率和目标部署单独压测。

浏览器在两种服务、任务和库存两个应用、两档视口下分别操作，覆盖 8 组流程、24 个页面状态。生成的库存模型还验证了必填校验与局部更新。验收未见横向溢出、页面错误或 axe 检出的 WCAG 2.0/2.1 A、AA 违规。自动检查覆盖有限，读屏器、键盘和业务流程仍需实际用户验收。

## 实际边界和下一步

1. **持久性与多副本**。缓存、限流、幂等、队列和在线状态按进程保存。跨实例写入需数据库唯一约束、原子幂等记录或消息系统。业务任务须响应取消信号。超时不能撤销已完成的外部操作。
2. **生成深度**。Go 生成常规 CRUD 与 SQL 适配。TypeScript 为所有标记的 CRUD 资源生成 SQLite 服务、关系表单和客户端。自定义 RPC 的业务实现需要应用提供。领域表单、审批流程、权限映射和审核过的迁移仍属于应用。
3. **并发边界**。自定义 SQL 仓储和重写的更新方法负责事务隔离。SQLite 存在并发写锁和热点分片限制。JSON 子字段上的自定义不可变规则需领域层补充。Go 的 CRDT 内核需满足合并律，Node 异步队列不会把 CPU 密集计算自动并行化。
4. **生态维护**。[Google Wire](https://github.com/google/wire) 上游已归档，保留项目约定的 v0.7.0 并持续验证生成代码。正式部署前替换示例鉴权，关闭 `SF_DEV_LOCAL`，审核跨域、TLS、密钥轮换、备份、监控与地址配置。
5. **未交付的运行后端**。持久工作流、外部消息通道、跨语言网关、跨进程零拷贝和集群调度目前只能表达相关设计意图。按真实场景选配成熟框架，再验收故障恢复和负载上限。
