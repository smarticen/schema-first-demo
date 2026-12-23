# 初始化后，增加服务和进程内模块

从仓库根目录运行。先按 README 准备 Go、Buf、sqlc 等工具，执行 `pnpm install`。下面的回放使用 Linux、Bash、GNU sed、curl、Graphviz 的 dot 和项目的 LikeC4。默认在新临时目录保存工程、日志和图。用 `OUT` 指定一个新目录，`PORT` 默认是 18763。

```bash
bash scripts/replay-modules.sh   # api-only，含真实 HTTP 请求
task verify:modules              # 再验证独立 fullstack 工程和 TS 描述符
task verify:all                  # 框架、commerce、helpdesk
```

![从 generated_topology 视图导出的进程内依赖](modules.svg)

这是回放中第一次接好两个模块时的静态拓扑。绿色的 QuoteService 注册在 Connect，两个紫色节点通过 Go 接口在同一进程调用。图从 `schema/arch/*.c4` 与 `gen/arch/generated.c4` 经 `likec4 gen dot` 和 `dot -Tsvg` 产生。[运行记录](modules.log)包含生成前后的 LikeC4 差异和真实请求结果。

## 从空工程开始

```bash
go build -o "$PWD/bin/sf" ./cmd/sf
export PATH="$PWD/bin:$PATH"
sf new ./shop --template api-only --module example.com/shop
cd shop
sf generate
sf add service quote
sf generate
sf add module price
sf generate
sf add module tax
sed -i '/internal: true/a\    depends_on: "internal.modules.price.v1.PriceService"' schema/proto/internal/modules/tax/v1/tax.proto
sed -i '/internal: false/a\    depends_on: "internal.modules.tax.v1.TaxService"' schema/proto/quote/v1/quote.proto
sf verify
```

`add` 只提供起始片段。直接添加相同的 Proto 文件也会被发现。需要 SQL 的域仍用 `sf add domain invoice`，然后在自己的 DDL 中定义 invoices 表。新服务的默认权限为 `quote:write`，业务回调初始返回未实现。按[回放脚本](../scripts/replay-modules.sh)填写三个回调后启动服务。

```bash
SQLITE_DSN=:memory: LISTEN_ADDR=127.0.0.1:18763 go run -buildvcs=false ./backend/cmd/server
# 另一个终端
curl -fsS -H 'X-Demo-Role: admin' -H 'Content-Type: application/json' \
  -d '{"value":"42"}' http://127.0.0.1:18763/v1/quote
# {"value":"quote(tax(price(42)))"}
```

| 阶段 | 主要文件或变化 |
|---|---|
| 初始 | 手写的 ItemService 构造和注册保留，server 中有 registerAdditional 调用 |
| 加 Quote | gen/go/sf/quote/v1、OpenAPI、backend/internal/biz/quote/run_quote.go 和 backend/cmd/server/wiring.sf.go |
| 加 Price 和 Tax | backend/internal/modules 下的 Go 消息、biz 下的 ports.sf.go 和回调、gen/ir/schema-ir.json 的 modules 及依赖、LikeC4 和 Mermaid |
| 再加 Preview 和 Quote → Price | Price 的 Port 新增方法和独立的 preview.go，Quote 同时注入 Price 与 Tax，原回调不变 |

## 边界和迁移

- 一个模块用 `schema/proto/internal/modules/<name>/v1` 下的 Proto service 表达，必须带 `(meta.v1.service).internal = true`，禁止 HTTP 注解。服务和模块的 `depends_on` 使用全限定名。生成前拒绝重复业务包名、重复依赖、未知引用、私有模块反向依赖公开服务和端口环。只有指向内部模块的边参与构造排序。原有服务间通信、db 引用及异步事件有各自的语义。
- 私有消息只交给 protoc-gen-go。公开 Buf 镜像还会过滤服务选项中的内部依赖名，Connect、OpenAPI 和 TS SDK 看不到私有服务。架构文档、IR 和生成器能看到内部结构，发布这些资料前应检查访问范围。Go 的 internal 规则限制 backend 外部包导入，backend 内部的分层仍靠声明、接口和代码审查。
- `sf generate` 运行原有插件并补齐接线和缺少的回调，`sf scaffold` 只补 Go 骨架。每个 Biz 方法仅首次创建，签名变化后按接口手动调整并运行 `sf verify`。同名文件或被编辑的接线、端口、私有 pb.go 会阻止覆盖。不要编辑 gen/ 或托管副本 schema/.sf-proto。移除和重命名需手动审查并清理旧生成物和业务文件。整条外部工具链不保证事务回滚。
- 旧项目已有的显式注册会保留。首次新增自动接线服务时，在 backend/cmd/server/main.go 的 BuildHTTPHandler 前加入 `registerAdditional(srv, cacheStore, limiter, idemStore, logger)`。按本项目实际变量名传参。缺失时 CLI 提示且不重写 main。手动注册且有自定义构造器的服务要接入自动端口，须先迁移其 Biz 构造和注册，避免双重注册。已自动注册的服务直接修改依赖即可。
- `sf template export snippets .sf/templates/snippets` 可导出起始契约、回调和接线模板。使用 sf.yaml 的 templates.override_dir 自定义路径。只在生成时读模板，不用维护第二份依赖清单。
- 支持 api-only 和 fullstack 的 Go 后端、同包请求响应的 unary RPC、fullstack 公开 TS SDK。新增服务名应唯一，采用 FooService 命名。测试使用 SQLite，未覆盖 PostgreSQL、任意目录布局或集群部署。review-worker 保持自己的 Proto/XState 流程，没有新增 TS 后端模块运行时。
