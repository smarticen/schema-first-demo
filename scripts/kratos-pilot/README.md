# Kratos v3 双协议实验

![迁移边界](boundary.svg)

在仓库根目录用 Go 1.26.0、Buf 1.76.0 运行 `bash scripts/kratos-pilot/run.sh`。脚本临时安装固定版本的三个插件，从现有 ItemService 模板、公共 Proto 和 buf.lock 生成代码，退出后清理临时目录。首次运行需要访问 Go 模块代理和 Buf。无需数据库、注册中心或生产密钥。

## 可重放的 TypeScript 验收

在仓库根目录运行 `bash scripts/kratos-pilot/run.sh --sdk`。额外需要 Node.js、npm 和网络。测试使用 Node 24.24.0，执行 npm ci 后经 gnostic v0.7.1 生成 OpenAPI，openapi-typescript 生成路径类型，tsc --strict 编译，再由 openapi-fetch 请求同一个临时 HTTP 服务。测试代码 `133b5322154a34b109edc70ef6361b6160a99da6` 从空目录重放通过，HTTP 127.0.0.1:41517，gRPC 127.0.0.1:37425，总测试时间 0.116s。

|TS 调用|结果|
|---|---|
|GET /v1/info|200，itemCount 为 42|
|POST /v1/items 不携带身份|401|
|POST /v1/items 演示身份|200，返回 ownerEmail|

插件使用 JSON 命名和字符串枚举。关闭默认的 google.rpc.Status 描述，避免误报 Kratos 错误体。SDK 只验证了以上成功字段和拒绝状态。示例前端、错误体类型、分页和流式 RPC 均未迁移。

## 初版双协议实测

代码 `70f3186657f41ca583f17b68c1ecff2de0302ec9`，基线 `37499a4952d05384feac8dbe01ec7bef157fccff`。云端用上述输入在独立目录重放，HTTP 监听 127.0.0.1:45325，gRPC 监听 127.0.0.1:44663。端口每次随机分配。Go 测试通过，耗时 0.044s。另执行过 `go test -mod=readonly -count=3 .`。

|请求|断言|
|---|---|
|GET /v1/info|200，itemCount 为 42|
|GET /internal/private|404，仅验证未注册路径|
|POST /v1/items 合法输入、匿名|401，AUTH_REQUIRED|
|POST /v1/items 非法输入|400，响应未回显敏感值|
|POST /v1/items 演示凭据|200，ownerEmail 使用 ProtoJSON 字段名|
|gRPC GetHealthInfo|42|
|gRPC CreateItem 匿名、非法输入|Unauthenticated、InvalidArgument|
|App.Stop|两个监听服务均正常停止|

## 生成差异与成本

同一 ItemService 产生 item.pb.go、item_http.pb.go 和 item_grpc.pb.go。这里没有 Connect handler。绑定使用 [Kratos v3.0.0](https://github.com/go-kratos/kratos/releases/tag/v3.0.0)，插件版本见 run.sh。显式指定 ProtoJSON，参见 [v3 编码变更](https://go-kratos.dev/docs/migration/v3-new-features/)。测试夹具只实现两个 RPC，演示令牌仅限回环测试。没有引入 Wire、Ent 或服务发现。

初版独立 go.mod 有 6 项直接依赖，测试代码 151 行，脚本 28 行，Buf 配置 21 行。默认项目运行代码减少 0 行，新增依赖 0 项。用 `git diff --stat 37499a4..70f3186` 查看实际增量。

## 云端候选实验（未提交）

单独编译 sfgo 候选文件并通过 Buf 调用。候选生成器 SHA-256 为 `abdd37ac0d2207bc936893c136cfbb1d36aadfc6730020ec450e7362c2daa8ce`。在 ItemService 测试夹具上，HTTP 返回缓存 MISS，第二次相同 Idempotency-Key 携带重放标记，审计输出未包含完整测试邮箱。授权查询不存在的 Item 得到 HTTP 404 和 gRPC NotFound。候选 runtime.go 423 行，独立服务模板 50 行。此范围不包括应用启动、CORS、追踪和指标，无法据此计算完整净减少量。当前分支未切换默认生成器，以上实验不能通过当前分支重放。

## 旧项目边界

运行 `bash scripts/kratos-pilot/inspect.sh /path/to/project`。Linux 下使用 GNU sort、xargs 和 sha256sum，输出 backend/internal/biz 下所有 Go 源和服务入口的哈希，保存在项目外用于比较。退出码 1 表示检测到 Connect，2 表示未知布局或缺失 Kratos 标记，0 仅表示存在 Kratos 标记。检查只读，不运行生成器。

在旧项目根目录执行 `git grep -nE 'NewConnectServer|connectrpc.com/(connect|vanguard|otelconnect)|@connectrpc/' -- backend go.mod apps packages` 定位耦合。无匹配也不能证明兼容。保留当前 sf 和 SDK 版本，单独建立迁移工作树，记录手写文件清单和哈希。未来切换时应在新目录重生成绑定，逐项合并入口、业务构造、事务端口和鉴权 provider，比较 SDK 请求、状态码、metadata 和错误体，再切换客户端。不要直接覆盖手写文件或删除旧绑定。

当前分支的实验未接入 sf new、add、generate、生产鉴权、策略生成器、真实私有 DAG、事务、OTel、前端、工作负载、文档及部署流水线。未测试 SIGTERM。不能据此推断 Connect wire 兼容或默认模板已切换。
