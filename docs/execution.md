# 从契约到进程内执行

基线为 [PR #3 合并点](https://github.com/smarticen/schema-first-demo/commit/aaa7514d4d1df7ebb2c5b916526b728e2003ceb7)。本轮[实现快照](https://github.com/smarticen/schema-first-demo/commit/fd04e8693c0699b7ee8562076bea30742f7f9d43)和[终端摘录](execution.log)分别记录代码与本地执行。下图表示选择和依赖关系。API、工作负载、容器可单独使用。

```mermaid
flowchart LR
  P["MethodOptions + service DAG"] --> SF["sf generate"]
  SQL["SQL DDL / queries"] --> sqlc --> Q["Querier"]
  SF --> C["Checkout.RunCheckout"]
  H["POST /v1/checkout"] --> C
  C --> T["database/sql BeginTx"]
  T --> B["手写 Checkout.Biz"]
  T --> Q
  B --> L["Ledger.WithTx"]
  B --> S["Stock.WithTx"]
  L --> Q
  S --> Q
  Q --> DB[("SQLite 两表")]
  W["ReviewEvent options"] --> GO["go-review"]
  W --> TS["review-worker / XState"]
  GO --> M["Stateless"]
  GO --> A["Proto.Actor 本地邮箱"]
  GO --> F["Temporal SDK + worker"]
  F --> D["隔离 dev server"]
  E["环境变量"] --> V["AppConfig / Protovalidate"]
  V --> HTTP["Go HTTP 服务"]
  HTTP --> R["healthz / readyz / 可选 metrics"]
  HTTP --> H
  SF --> I["可选 Compose 和 Kustomize"]
```

## 事务验收

需要 Go 1.26、Buf、sqlc、goverter、tbls、Go/Connect/OpenAPI 插件。用 `sf doctor` 检查。下列命令在仓库根运行，保留临时项目便于检查。

```bash
repo=$PWD
out=$(mktemp -d)
OUT="$out" bash scripts/replay-tx.sh
(cd "$out/shop" && bash "$repo/scripts/tx-http.sh" && bash "$repo/scripts/smoke-api.sh")
bash scripts/check-breaking.sh aaa7514d4d1df7ebb2c5b916526b728e2003ceb7
```

[脚本](../scripts/replay-tx.sh)新建 API，用 `sf add service checkout` 和两次 `sf add module` 建立依赖。手写业务见 [Checkout](../scripts/testdata/checkout.go)。只有上层有 HTTP 路由。方法选项示例为 `option (meta.v1.method) = {transaction: TRANSACTION_REQUIRED};`，公开服务还需保留原有 auth 与 HTTP 映射。

| 方法策略 | 普通入口 | 显式 WithTx |
|---|---|---|
| UNSPECIFIED 或 NONE | 保持原行为，不创建事务 | 不生成 |
| REQUIRED | 开始事务，成功后提交 | 必须显式传入同一连接池创建的有效 scope |
| MANDATORY | 返回 ErrScope，业务不执行 | 仅内部模块，加入已有事务 |

普通入口不会从 context 猜测事务。调用下层需传 `b.Scope` 并使用 `WithTx`。每次调用复制生成的 Biz 依赖，`b.Queries` 使用 sqlc 的 WithTx，业务拿不到原始 sql.Tx。加入者失败会令外层无法提交。禁止把 scope 交给逃逸的后台任务。错误、取消、panic 触发回滚，panic 继续传播。SQLite 延迟约束导致提交失败时清理保留连接，无法清理则丢弃该连接。事务方法拒绝 emits_events，成功事件只能由所有者在提交成功后发送。进程中断仍可能丢消息，可靠投递需另做 outbox 和消费去重。

旧项目先运行 `sf upgrade`。沿用五参数注册的非事务项目可以继续生成。启用事务要在手写 main 的 registerAdditional 最后传入 sqlDB，并使用生成注册。手写注册的 Item、Commerce 等保持原样。只验证了 SQLite 单池，未接入 pgx、跨库或跨进程事务。

## Go 工作负载验收

```bash
go build -o /tmp/sf ./cmd/sf
/tmp/sf new /tmp/review-go --template go-review --module example.org/review
/tmp/sf verify --dir /tmp/review-go
# 单独终端，Temporal CLI 1.11.0
temporal server start-dev --headless --port 17233
# 仓库根目录的另一终端
TEMPORAL_ADDRESS=127.0.0.1:17233 bash scripts/replay-native.sh
```

未设置 TEMPORAL_ADDRESS 时仅使用 Temporal SDK testsuite。设置后每轮额外启动独立 worker 和任务队列，等待服务返回并与 testsuite 比对。四轮只改 [review.proto](../templates/modules/review-contract/schema/review/v1/review.proto)，业务和测试文件校验和不变。表中 Actor 顺序为 A 提交、A 审批、B 提交。

| 累计修改 | 状态 | 服务结果 | 邮箱返回 | 生成 Go 的 SHA256 前缀 |
|---|---|---|---|---|
| 初始 | approved | X-ok | 1, 2, 1 | c910ffba |
| approve 目标改为 rejected | rejected | X-ok | 1, 2, 1 | 7613735a |
| 对调 normalize 与 stamp | rejected | X-OK | 1, 2, 1 | 7d98eb92 |
| approve 绑定 clear | rejected | X-OK | 1, 0, 1 | 7c97e081 |

[Go 依赖锁](../templates/presets/go-review/go.mod.tmpl)使用 [Stateless](https://github.com/qmuntal/stateless) 1.8.0（BSD-2-Clause）、[Temporal SDK](https://github.com/temporalio/sdk-go) 1.53.0（MIT）和 [Proto.Actor](https://github.com/asynkron/protoactor-go/tree/c017ca52c9e1) c017ca52c9e1（该提交 LICENSE 为 Apache-2.0）。共用原 xstate.v1 的线格式和描述符校验，Go 项目无需 Node。只支持平面转换、串行字符串活动和本地按 ID 的计数 Actor。活动顺序需要显式映射到 ExecuteActivity，[protoc-gen-go-temporal](https://github.com/cludden/protoc-gen-go-temporal) 的 RPC 声明不能替代这个顺序。当前无跨进程 grain、闲置回收、持久化重启、历史版本兼容或吞吐量结论。修改 guard、activity、handler 函数用 business.go。新增函数名需补相应实现。

## 运行与交付

SQLite 新模板从 SERVER_LISTEN_ADDR、SERVER_REQUEST_TIMEOUT_SECONDS（1 到 120）、DATABASE_DRIVER、DATABASE_DSN 构造 AppConfig。保留 LISTEN_ADDR 和 SQLITE_DSN 回退。启动校验失败只记录类别。数据库路径由环境提供，外部凭据不得放进契约。/healthz 检查存活，/readyz 检查数据库连接。PROMETHEUS_ENABLED=true 在同一监听地址暴露 /metrics，限受控网络。请求日志为 JSON。现有 OtelConnect 拦截器没有接入 Collector。

[仓库 CI](../.github/workflows/ci.yml)分开执行工作负载和应用验证。生成项目可直接运行 Go 测试，带 pnpm 锁时构建前端，存在部署产物时渲染和构建镜像。可在项目 Actions 变量中指定受信任的 SF_LINUX_AMD64_URL 和 SF_LINUX_AMD64_SHA256，开启 CLI 再生成校验。未设置时跳过该项。工具安装会跳过 PATH 中已有程序。不要将生成项目直接指向不可信的二进制。使用 `deploy.enabled: false` 可关闭部署生成。

在项目内用 `bash "$repo/scripts/smoke-oci.sh"` 执行 Compose、Kustomize、镜像和探针检查。Docker 构建网络无法拉取 Go 模块时可用 `OFFLINE_BUILDER=1`，由宿主机编译静态二进制，再使用生成的最终阶段打包。此路径不验证容器内 Go 编译。远程作业、完整前端和文档构建、PostgreSQL、集群、回滚恢复、OIDC、OTLP 及可靠消息仍需独立验收。

### 本地实测与远程状态

- 真实 HTTP 和 SQLite 的末尾失败返回 500，两表各 0 行。成功请求返回 200，两表各 1 行。独立的并发测试从一次成功开始，再启动 6 个同时存在的事务，最后两表各 7 行。强制延迟外键失败后仍各 7 行。
- 无效超时 121 秒被拒绝，7 秒配置被加载。进程提供健康和就绪响应、请求日志及 Prometheus 的 go_goroutines。终止进程后探针连接失败。尚未做耗时请求和数据库断连注入。
- Compose 配置、Kustomize base 和宿主机编译加生成镜像最终阶段均经过本机执行。非 root 镜像返回健康与 /v1/info。完整 Docker 多阶段构建在访问 proxy.golang.org 时连接被拒。
- [首次远程 CI](https://github.com/smarticen/schema-first-demo/actions/runs/51212894507) 的两个作业均失败，GitHub 返回空步骤列表、runner_id 0、日志 404。具体原因未确认。请以 PR 当前检查为准。
