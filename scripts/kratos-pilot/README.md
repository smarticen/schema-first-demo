# Kratos v3 双协议实验

![迁移边界](boundary.svg)

在仓库根目录用 Go 1.26.0、Buf 1.76.0 运行 `bash scripts/kratos-pilot/run.sh`。脚本临时安装固定版本的三个插件，从现有 ItemService 模板、公共 Proto 和 buf.lock 生成代码，退出后清理临时目录。首次运行需要访问 Go 模块代理和 Buf。无需数据库、注册中心或生产密钥。

## 实测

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

独立 go.mod 有 6 项直接依赖，测试代码 151 行，脚本 28 行，Buf 配置 21 行。默认项目运行代码减少 0 行，新增依赖 0 项。用 `git diff --stat 37499a4..70f3186` 查看实际增量。

## 旧项目边界

在旧项目根目录执行 `git grep -nE 'NewConnectServer|connectrpc.com/(connect|vanguard|otelconnect)|@connectrpc/' -- backend go.mod frontend` 定位耦合。无匹配也不能证明兼容。保留当前 sf 和 SDK 版本，单独建立迁移工作树，记录手写文件清单和哈希。未来切换时应在新目录重生成绑定，逐项合并入口、业务构造、事务端口和鉴权 provider，比较 SDK 请求、状态码、metadata 和错误体，再切换客户端。不要直接覆盖手写文件或删除旧绑定。

实验未接入 sf new、add、generate、生产鉴权、策略生成器、真实私有 DAG、事务、OTel、前端、工作负载、文档及部署流水线。未测试 SIGTERM。不能据此推断 Connect wire 兼容或默认模板已切换。
