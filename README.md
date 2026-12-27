# Schema-First CLI · sf

用一份 Protobuf 契约描述服务、消息、权限和并发方式。`sf` 把契约交给 Buf 和标准 `protoc` 插件，生成独立的 Go 或 TypeScript 应用。在 `proto/model/` 中声明资源和关联，或在 `proto/api/` 中直接定义 RPC。

[使用指南](docs/guide.md) · [内存流水线](docs/pipeline.md) · [设计与验收记录](docs/HANDOFF.md) · [架构边界](docs/architecture.md) · [生态选型](docs/ecosystem.md) · [语义一致性](docs/semantic-consistency.md) · [Lean 证明](formal/lean/README.md) · [贡献指南](CONTRIBUTING.md)

## 只写 Protobuf

[设计工作室](examples/studio/proto/model/studio/v1/studio.proto)只有一个文件。客户、成员、项目、项目成员和任务五个消息声明了六处引用。无需手写服务、请求、SQL、路由或表单。安装工具后在仓库根目录执行以下命令。

```sh
sf dev -d examples/studio --target fullstack -o ./out/studio
```

在[本地页面](http://127.0.0.1:8000/)创建客户和成员。从客户详情新增项目，再从项目详情添加成员、分配任务。把目标改为 `--target typescript -o ./out/studio-node` 可使用独立 Node 后端。见[多资源建模](docs/guide.md#多资源应用)。

### PostgreSQL 和 MySQL

同一份资源模型支持 SQLite（默认）、PostgreSQL 和 MySQL。先启动 Docker，Atlas 会在临时库中生成和回放迁移。

```sh
sf generate -d examples/studio --target fullstack --db postgres -o out/studio-postgres-fullstack
sf generate -d examples/studio --target typescript --db mysql -o out/studio-mysql-typescript
```

修改模型后重复对应命令，保留原输出目录。`sf generate` 只追加迁移，`sf dev` 会迁移指定的开发库。连接参数、SQL 预览和生产部署见[增量迁移](docs/guide.md#postgresql-和-mysql-的增量迁移)。`task test:studio:databases` 在四组独立应用中验证浏览器和数据升级。

### 显式定义服务和流水线

[库存模型](examples/inventory/proto/api/)只有三个 `.proto` 文件，声明一个 CRUD 服务、一组错误和一条三段流水线。源目录中没有 `sf.yaml`、`go.mod`、SQL 或前端代码。安装工具后，在仓库根目录运行以下任一命令。

```sh
sf dev --dir examples/inventory --target fullstack --out ./out/inventory
sf dev --dir examples/inventory --target typescript --out ./out/inventory-node
sf dev --dir examples/inventory --target go --out ./out/inventory-go
```

`fullstack` 用 Go 提供 API 和 React 页面，`typescript` 用 Node.js 提供同一界面，`go` 只生成 Go 服务。网页默认地址为 [127.0.0.1:8000](http://127.0.0.1:8000/)。只生成文件时将 `dev` 换成 `generate`，编译并验收时换成 `verify`。

也可以让 `--dir` 直接指向自己的 Proto 导入根目录。普通 RPC 会生成强类型客户端、服务桩和可用的网页接口工作台，未实现的方法返回 `Unimplemented`。带 [`sf.starter=crud` 的完整资源契约](examples/inventory/proto/api/stock_item/v1/stock_item.proto)还会生成表单、列表、CRUD 逻辑和所选数据库的存储层。领域算法、外部依赖和生产身份由应用实现。详见[输入与输出约定](docs/guide.md#从业务模型生成)。

## 快速体验

推荐用 `fullstack` 体验前后端。需要 Go 1.26.11+、Node.js 22.13+（22 系列）或 24+、npm 和 Git。将 Go 二进制目录加入 `PATH`。在本仓库根目录执行以下命令。

```sh
go install ./cmd/sf
sf tools install
sf doctor --target fullstack
sf new ../tasks --target fullstack --module example.com/tasks
cd ../tasks
sf dev
```

打开 [任务清单](http://127.0.0.1:8000/)，可以新增、修改、筛选和删除任务。`sf dev` 会生成代码、构建前端、应用本地开发库迁移并启动服务。按 Ctrl+C 停止。首次运行需下载依赖。用 `sf verify` 重新生成、测试和编译。

| 创建命令 | 生成项目 | 适用场景 |
| --- | --- | --- |
| `sf new tasks --target fullstack` | Go Kratos v3、Connect-Go 与 React 前端 | 一个 Go 可执行文件提供 API 和静态资源 |
| `sf new tasks --target typescript` | Connect Node 和同一套 React 前端 | 用 TypeScript 开发服务和网页 |
| `sf new tasks` | Go Kratos v3、HTTP、gRPC、sqlc、Atlas、Wire | 兼容原有后端工作流 |

TypeScript 目标只需已构建的 `sf`、Buf、Node.js 和 npm。缺少 Buf 时，`sf tools install --target typescript` 用 npm 安装。`sf doctor --target typescript` 可以检查环境。网页采用 [Protobuf-ES](https://github.com/bufbuild/protobuf-es)、[Connect Query](https://github.com/connectrpc/connect-query-es)、TanStack Query、React、Vite、[Tailwind CSS](https://tailwindcss.com/docs/installation/using-vite)、Radix UI 和 Lucide，预置 [shadcn/ui](https://ui.shadcn.com/docs/installation/vite) 配置。

开发身份只用于本机示例。对外部署前设置 `SF_DEV_LOCAL=0`，按应用接入认证、授权和密钥管理。样例中的 SQLite、缓存、限流和幂等适合单进程验证。跨实例一致性和吞吐目标要用实际负载验收。

## 从自己的模型开始

用 `--resource` 指定第一个业务资源，搭建含表单、列表、详情、分页、局部更新与持久化的应用。默认后端为 Go，换为 `--target typescript` 即可使用 Node.js。查看[文章模型](examples/articles/README.md)了解中文字段标签和校验。

```sh
sf new ../inventory --target fullstack --resource stock_item \
  --fields "label:string,available:bool,count:int64,release_date:timestamp"
sf dev --dir ../inventory
```

处理常驻内存的数据时，可以单独创建计算模型。默认每个队列只传批次引用，大数组由应用持有。以下命令声明三个顺序连接的阶段，计算阶段并行度为 4。

```sh
sf new ../compute --schema-only --target go
sf add pipeline frames --dir ../compute --stages decode:2,gray:4,collect:1 --capacity 32
sf lint --dir ../compute --strict-auth
sf verify --dir ../compute --out ../compute-go
```

安装 [Elan](https://github.com/leanprover/elan) 后，用 `sf prove --dir ../compute --generated ../compute-go --require-pipeline --out ../Application.lean` 核对实际接线。Lean 检查端口、相邻消息类型、路由与负载上界。这个模型最多接纳 103 个排队中或运行中的任务。

[Pipeline 指南](docs/pipeline.md)涵盖算子、队列、背压、取消和内存所有权。运行 `task test:capacity` 对照 Lean 上界测试两端满载停机。完整图像计算用例可用 `task test:pipeline` 复现。

### 验证模型与生成代码

在已经安装 Lean 的环境中，对可信的完整项目执行下面两个命令。`verify` 生成和构建应用，`prove --generated` 复核现有文件、编译后的 Protobuf 描述符和 RPC 注册。`--check` 重新推导证书并交给内核检查。

```sh
sf verify --dir ../inventory --proof-out ../Inventory.lean
sf prove --dir ../inventory --generated ../inventory --check ../Inventory.lean
```

只做模型审查时可省略 `--generated` 和 `--check`。已有纯模型时，用 `--target` 分别构建两种后端，再对照同一份输入复核。

```sh
sf verify --dir examples/articles --target fullstack --out ../articles-go
sf verify --dir examples/articles --target typescript --out ../articles-node
sf prove --dir examples/articles --target fullstack --generated ../articles-go \
  --peer ../articles-node --out ../Articles.lean
```

在框架仓库运行 `task test:polyglot` 可直接比较同一库存模型生成的 Go 和 Node 后端、实测鉴权结果与两套 TypeScript 客户端，再交叉发送真实请求并用 Go 客户端重放写入。实际业务、存储和调度仍需集成测试。参见[语义一致性与证明边界](docs/semantic-consistency.md)。

### 日常开发

- 在应用或独立模型的 `proto/api/` 编写 `.proto`。用 [sf.arch.v2](proto/sf/arch/v2/arch.proto) 描述计算单元、策略与拓扑，`buf.validate` 定义校验。已有 `sf.v1` 契约可继续读取。
- 运行 `sf add cell audit --paradigm actor` 添加内部单写者，或用 `sf add resource article --fields "title:string,published:bool" --with-migration` 生成 Go + SQLite 资源和待审核的建表迁移。审核 SQL 后运行 `sf migrate hash`。
- 运行 `sf generate`。Go 的手写业务放在 `internal/biz/`，Node 的实现放在 `web/server/handlers/`，页面放在 `web/src/`。生成目录和手写文件的边界见[指南](docs/guide.md)。
- 用 `sf template export` 覆盖模板，或用 `sf template export --layout --target fullstack ../layout` 导出完整项目骨架。`sf new ../custom -r ../layout` 会采用该布局。

## 示例和验收

| 示例 | 重点 | 启动方式 |
| --- | --- | --- |
| [设计工作室](examples/studio/) | 单个 Proto，客户、项目、任务、成员及项目分工 | `sf dev -d examples/studio --target fullstack -o ./out/studio` |
| [库存管理](examples/inventory/proto/api/) | 仅三个 Proto 文件，含 CRUD、物理列名、索引和内存流水线 | `sf dev --dir examples/inventory --target fullstack` |
| [文章管理](examples/articles/README.md) | 纯模型生成 React、SQLite、Go 或 Node | `sf dev --dir examples/articles` |
| [图像流水线](tests/pipeline/README.md) | 驻留数据、按引用分段计算、同并行度对照 | `task test:pipeline` |
| [Todo](examples/todo/README.md) | SQL CRUD、校验、幂等与异步审计 | `cd examples/todo && task dev` |
| [Space Wiki](examples/wiki/README.md) | 账号与空间权限、编译流水线、Yjs 协同编辑 | `cd examples/wiki && task dev` |
| [IoT Twin](examples/iot-twin/README.md) | RingBuffer、分片单写者、Actor、流水线与 CRDT | 设置 `SF_TWIN_TOKEN` 后执行 `sf dev --dir examples/iot-twin` |

示例默认使用相同的 HTTP 端口，逐个启动。Wiki 首次注册后可进入「自然观察手册」，在两个窗口打开协作链接，检查实时编辑和权限变化。

框架及示例验收需要 [Task](https://taskfile.dev/)、pnpm 10、`protoc`、Elan 和上述工具。运行 `task verify:all` 与 `(cd examples/wiki && task verify)`。用 `task test:browser` 验证桌面和移动端，用 `task bench:web` 测量本机读请求。详见[验收记录](docs/HANDOFF.md)。

项目仍在演进。模板与生成接口可能变化，请在升级前保留已有业务实现与迁移历史。问题反馈见[支持说明](SUPPORT.md)，安全问题请走[私下报告流程](SECURITY.md)。

本项目使用 [MIT 许可证](LICENSE)。第三方依赖保留各自的许可证。
