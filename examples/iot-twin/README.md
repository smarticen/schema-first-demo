# IoT Twin

用一个 Go 服务登记设备、处理乱序遥测并返回限流决策。对外提供 Kratos HTTP 和 gRPC 接口，设备状态保存在 SQLite。这个示例通过 [Protobuf 契约](proto/api/twin/v1/twin.proto)、[绑定](schema/bindings/app.yaml)和[业务模板](schema/custom_templates/twin/internal/biz/kernel.go.tmpl)生成，无需在产物中改代码。

## 运行

需要 Go 1.26.11+、Git 和 [Task](https://taskfile.dev/)（CI 使用 v3.55.0）。将 Go 二进制目录加入 `PATH`，在本目录执行 `sf tools install` 安装生成工具。仓库内也可以直接用 `go run ../../cmd/sf tools install`。

在框架仓库内，Task 默认通过 `go run ../../cmd/sf` 使用当前源码。单独复制本示例时，保留 `sf.yaml`、`proto/`、`schema/` 和 `Taskfile.yml`，Task 默认使用 `PATH` 中的 `sf`。两种布局都可用 `SF_BIN="/opt/my tools/sf" task generate` 指定可执行文件。

在本目录执行 `task verify` 完成生成、检查、编译和竞态测试。使用已安装的 CLI 时也可直接运行 `sf verify`。临时验收不需要设置令牌。

启动前在两个终端配置同一个私有环境变量 `SF_TWIN_TOKEN`。以下 Bash 命令从终端读取令牌，不会把令牌写入命令历史。第一个终端运行服务。

```bash
read -rs SF_TWIN_TOKEN
export SF_TWIN_TOKEN
task dev
```

第二个终端使用 curl 和 jq 登记设备、上报两次测量值并读取快照。

```bash
read -rs SF_TWIN_TOKEN
export SF_TWIN_TOKEN
api=http://127.0.0.1:8000/v1/devices
auth="Authorization: Bearer $SF_TWIN_TOKEN"
json="Content-Type: application/json"
id=$(curl -fsS -H "$auth" -H "$json" -H 'Idempotency-Key: device-a' \
  -d '{}' "$api" | jq -er '.device_id')

curl -fsS -H "$auth" -H "$json" -d '{"sequence":2,"milli_celsius":72000,"battery":10}' \
  "$api/$id/readings"
curl -fsS -H "$auth" -H "$json" -d '{"sequence":1,"milli_celsius":30000,"battery":80}' \
  "$api/$id/readings"
curl -fsS -H "$auth" "$api/$id"
```

最后一次读取保留序号 2，`throttled` 为 `true`。温度为 72°C，电量低于 20% 的每个百分点再加 1 分，达到 80 分触发限流。这是本地演示规则。未配置令牌或未提交正确令牌时接口返回 401。

## 一次上报如何执行

1. Protovalidate 检查设备 ID、正序号、温度和电量范围。并发请求写入有 256 个槽位的 MPSC 环形缓冲区。
2. 根据规范化的设备 ID 路由到 8 个单写者分片之一。同一设备的处理串行，其他分片可以并行。
3. 分片从数据库读取已提交快照，创建 `CRDTReplica` 合并新读数。序号更高者胜出，相同序号取温度更高者，再取电量更低者。重复或落后的读数不会递增存储版本。
4. 4 个流水线工作线程计算风险分，受监督的单写者通过每次请求独立的缓冲通道反馈决策。分片采用乐观锁保存快照，成功后才返回。
5. Kratos 停机时按注册的逆序排空环形缓冲区、分片、计算流水线与决策邮箱。

单进程演示只持久化已提交快照。队列在内存中，SQLite 使用单连接，登记接口的幂等记录仅在本进程有效。客户端在超时后可以用相同序号和内容重发读数。跨节点复制、生产网关的密钥轮换及设备隔离需要单独设计。

## 测试

[HTTP 集成测试](schema/custom_templates/twin/integration/twin_test.go.tmpl)覆盖鉴权、校验、幂等重试、进程重建后的旧读数和 4 台设备的 96 次并发上报。[合并测试](schema/custom_templates/twin/internal/biz/kernel_test.go.tmpl)检查交换律、结合律、幂等性与逆序重放。

```sh
sf verify --out out/iot-twin
go -C out/iot-twin test -race -count=3 ./internal/biz/... ./integration/...
```
