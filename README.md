# Schema-First Framework CLI (`sf`)

[Kratos v3 迁移、实测和旧项目升级](scripts/kratos-pilot/README.md) · [架构对照图](scripts/kratos-pilot/boundary.svg)

新建 Go API 项目后，在 `schema/proto` 定义服务和 HTTP 注解，在 `schema/db` 编写 SQL。用 `sf add service` 或 `sf add module` 扩展，运行 `sf generate` 后在 `backend/internal/biz` 补充业务回调。生成的注册位于 `backend/cmd/server/wiring.sf.go`，双协议服务位于 `backend/internal/server`，公开 SDK 类型位于 `gen/ts/sf/schema.d.ts`。演示身份信任请求头，仅用于本地开发。

[本轮执行覆盖图、运行对照与验收命令](docs/execution.md) · [本地终端记录](docs/execution.log)

一个**单二进制、零运行时锁定、100% 组装成熟开源生态**的 Schema-First 框架与 Layout 脚手架工具。

- **无自研运行时依赖**：所有生成的项目（以及 `examples/` 下的独立示例）直接依赖官方/社区流行开源库（Kratos v3.0.0、HTTP/gRPC、Kratos contrib/otel、Protovalidate、`rs/cors`、`hashicorp/golang-lru/v2`、`x/time/rate`、`x/sync/singleflight`、`modernc.org/sqlite`、`sqlc`、`Atlas`、`goverter`、`tbls`、`openapi-fetch`、`Astro Starlight`、`Scalar`、`LikeC4`）。
- **单二进制 Multicall**：`sf` 内嵌规范 `proto/`、完整 Layout `templates/`（`fullstack` / `api-only` / `review-worker` / `go-review` / `snippets`）与 3 个内置 `protogen` 插件（`sf _plugin go|ts|docs`），可在电脑任意目录独立运行。

[软件架构覆盖与优先缺口](docs/architecture.md) · [Proto 工作负载回放](docs/workload-replay.md)

用 `task verify:all` 验证两个完整示例，`task verify:postgres` 在独立容器中检查跨模块事务。可选 OTLP 与 Prometheus 的[回放步骤](docs/execution.md#运行与交付)使用生成的 API 项目。

![可选执行路径](docs/execution.svg)

[历史全链路覆盖图](docs/coverage.svg) · [重绘源文件](docs/execution.dot)

## 初始化后继续生成

用 `sf add service quote` 新增公开服务，用 `sf add module price` 新增进程内 Go 包。在 QuoteService 的服务选项中加入 `depends_on: "internal.modules.price.v1.PriceService"`，运行 `sf generate`。已有手写 Biz 方法会保留。

[增量生成、旧项目迁移和真实 HTTP 回放](docs/incremental.md) · [LikeC4 结构图](docs/modules.svg)

## 快速开始

```powershell
# 1. 构建单二进制 sf CLI
task build

# 2. 检查/安装外部开源 CLI 工具（buf / atlas / sqlc / tbls / goverter / protoc-gen-*）
./bin/sf.exe doctor
./bin/sf.exe tools install   # 仅在有缺失工具时执行（跨平台纯 Go）

# 3. 在任意目录创建完全独立的项目（支持 --template fullstack|api-only, --db sqlite|postgres）
./bin/sf.exe new ../my-app --name myapp --module example.com/myapp --template fullstack --db sqlite
cd ../my-app
sf verify

# 4. 可选，追加 SQL 业务域模板，并自行在 schema/db/schema.sql 建立 billings 表
sf add domain billing

# 5. 一键并发启动 Go Server + React Web + Astro Starlight Docs（带彩色日志前缀）
sf dev
```

## 验证本仓库（CLI + 临时目录独立新建项目 + 两个独立示例项目）

```powershell
task verify:all
```

## 启动示例项目（单命令并发起全部服务）

```powershell
task dev:commerce   # :8080 (API) / :5173 (Web) / :4321 (Starlight+Scalar+LikeC4)
task dev:helpdesk   # :8081 (API) / :5174 (Web) / :4322 (Starlight+Scalar+LikeC4)
```

## 内部模块示例 · review-worker

在 [review.proto](templates/modules/review-contract/schema/review/v1/review.proto) 定义事件、状态转移、异步步骤与按 ID 分发的 Actor。生成 Go 和 TS 消息、可执行 XState 接线、事件字段表与 Mermaid 图。无需安装数据库、前端或全局 Buf。使用 Go 1.26、Node 22+、npm 和 Git。

```sh
go build -o bin/sf ./cmd/sf
./bin/sf new ../review --template review-worker --module example.org/review
(cd ../review && npm ci --ignore-scripts)
./bin/sf verify --dir ../review
# Linux / Bash，在临时目录重放三次结构变更、字段互操作及失败用例
task verify:worker  # 或 bash scripts/replay-worker.sh
```

[模板说明](templates/presets/review-worker/README.md)包含业务修改位置、升级方式和边界。导出定制时同时保留 review-contract 模块。只需在 business.ts 编写守卫、活动与处理函数。CLI 没有引入业务运行时依赖。

| 使用位置 | 锁定版本与上游许可 |
|---|---|
| 生成 | [Buf](https://github.com/bufbuild/buf) 1.76.0（Apache-2.0），[Go protobuf](https://github.com/protocolbuffers/protobuf-go) 1.36.12（BSD-3-Clause） |
| TS 事件 | [Protobuf-ES](https://github.com/bufbuild/protobuf-es) 2.17.0（插件 Apache-2.0，运行库 Apache-2.0 AND BSD-3-Clause） |
| TS 工作负载 | [XState](https://github.com/statelyai/xstate) 5.33.5（MIT） |

[查看三类运行差异及生成代码](docs/workload-replay.md) · [上一版消息互操作记录](docs/review-worker-replay.md)。
