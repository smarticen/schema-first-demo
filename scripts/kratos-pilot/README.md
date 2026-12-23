# Kratos v3 默认服务与验收记录

[迁移前后结构](boundary.svg) · [Quote → Tax → Price 生成拓扑](modules.svg) · [终端输出节选](verification.log)

## 开发与边界

Go 1.26、Buf 1.76、pnpm 10.15.0。HTTP 默认 :8080，gRPC 默认 127.0.0.1:9090，可分别设置 SERVER_LISTEN_ADDR、GRPC_LISTEN_ADDR。Kratos v3.0.0 App 共享策略适配器，HTTP 使用 ProtoJSON，gRPC 使用原生绑定。浏览器通过 OpenAPI 3.0.3、openapi-typescript 和 openapi-fetch 调用 HTTP 路由。Connect 客户端必须迁移，未承诺原协议兼容。

公开服务在 schema/proto 定义 HTTP 注解。sf add module 的私有契约只在 backend/internal 下生成。修改 backend/internal/biz 的回调，保留单一业务实现与显式 WithTx。限流仍用 x/time/rate 按方法和作用域分桶，缓存和幂等记录仅在当前进程有效。demo 身份信任请求头，生产必须替换 Authenticator 并独立验证身份。本次没有接入生产认证、注册中心或可靠消息。密钥通过环境注入。

## 证据范围

- 代码 4d7860e，生成文档 e8d5c3f。使用与提交内容按 Git blob 校验的独立源目录运行，未向 main 写入。task verify:all 通过，含框架测试、两个示例的 Go、SDK、React、LikeC4 与 Astro（30 和 24 页）。pnpm 冻结锁文件离线校验通过。
- 599c00d 的新建 SQLite 项目通过 bash -n 和 smoke。真实原生 gRPC 返回 demo、0，匿名写入为 Unauthenticated。SIGTERM 正常退出。重复生成 19 个业务和生成 Go 文件哈希一致。Compose config 及 Kustomize dev、prod 渲染通过。
- scripts/replay-modules.sh 验证依赖错误、环、重复边和增量生成。真实 HTTP 返回 quote(tax(price(42)))，两个内部入口均为 404。SQLite 回滚、取消、panic 后两表均为 0，正常提交后均为 1，并发后均为 7，延迟约束失败仍为 7。Go-native 和 TS/XState 重放通过。
- 62d443d 对应模板的独立测试使用 PostgreSQL 17.12、pgx 5.7.6、sqlc 和同一组事务回调，TestBoundary 通过，计数与 SQLite 相同，提交失败为 SQLSTATE 23503。临时数据库已关闭。当前环境无 Docker 命令，task verify:postgres 未通过，未验证容器路径。
- 同一版本带 otel 标签运行，Collector 0.130.0 收到 sf-replay 的 /item.v1.ItemService/GetHealthInfo，Trace ID 9c2fab06048a22f2b99843db61b13315。Prometheus 记录一次 GET 200。独立服务验证了权限、缓存、幂等重放、审计脱敏和错误映射。生产认证和完整跨服务追踪不在此范围。
- GitHub Actions 51314193522 和 51314182590 的 applications、worker 都是 runner_id=0、0 步骤。未据此认定 CI 通过。

- 独立 fullstack 执行 sf add service status、sf add module check、sf verify 通过，构建 25 页。SDK 有 StatusService，公开类型及 OpenAPI 不含 CheckService。需使用固定的 pnpm 10.15.0，环境自带 pnpm 11 曾因构建脚本策略导致失败。

## 代码量

从 37499a4 的 Commerce 运行文件 514 行，到生成 runtime.go 423 行和 server.go 50 行，合计 473 行，减少 41 行。新项目多一行所有权标记。统计不含 main、业务、测试或第三方绑定，不能视为项目总代码量差异。移除 Connect、Vanguard、otelconnect，增加 Kratos 核心和独立 contrib/otel 模块及原生 Go gRPC。使用 git diff --stat 37499a4..e8d5c3f 检查整体变化。

## 重放

```bash
go build -o bin/sf ./cmd/sf
export PATH="$PWD/bin:$PATH"
sf tools install
pnpm install --frozen-lockfile
task verify:all
bash scripts/replay-modules.sh fullstack
bash scripts/replay-tx.sh
task verify:postgres
bash scripts/replay-native.sh
bash scripts/replay-worker.sh
root="$PWD"
out=$(mktemp -d)
sf new "$out/demo" --template api-only --module example.com/demo
cd "$out/demo"
sf generate
bash "$root/scripts/smoke-api.sh"
docker compose -f gen/deploy/docker-compose.yml config --quiet
kustomize build gen/deploy/k8s/overlays/dev
kustomize build gen/deploy/k8s/overlays/prod
bash "$root/scripts/smoke-otel.sh"
```

独立实验仍可通过 bash scripts/kratos-pilot/run.sh --sdk 运行。它使用夹具，仅检查传输与客户端。

## 旧项目升级

执行 bash scripts/kratos-pilot/inspect.sh /path/to/project，将哈希清单保存在项目外。退出码 1 表示旧 Connect，2 表示未知布局，0 只表示存在 Kratos 标记。新生成器拒绝旧注册钩子。保留原工作树，新建同名同模块项目，迁入 Proto、SQL 和手写业务文件，逐项对照构造函数、权限和事务端口。重建绑定及前端请求，复查错误体、状态码、metadata、超时和哈希。自定义启动入口和旧模板覆盖没有自动迁移保证，不能直接删除旧项目文件。
