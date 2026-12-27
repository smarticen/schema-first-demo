# Web 验收与本机压测

在仓库根目录执行。需要 macOS 或 Linux、项目要求的 Node 与 npm，以及目标应用的 `sf dev` 工具链。脚本优先使用 `SF_BIN` 指定的 CLI，未设置时查找 PATH 上的 `sf`。

```sh
go build -o "$PWD/bin/sf" ./cmd/sf
export SF_BIN="$PWD/bin/sf"
npm --prefix tests/web ci --ignore-scripts
npm --prefix tests/web exec -- playwright install chromium
npm --prefix tests/web test
npm --prefix tests/web run studio
npm --prefix tests/web run bench
```

已有 Chrome 时，可将 `CHROME_PATH` 设为其可执行文件的绝对路径并跳过 Chromium 安装。测试和压测默认顺序运行 `fullstack` 和 `typescript`。只测一个目标时，在命令后追加 `-- typescript` 或 `-- fullstack`。

`studio` 单独运行[工作室模型](../../examples/studio/)验收。它检查从客户建立项目、关联多个成员、下发任务、编辑、解除关联、分页筛选、批量查询显示名称、删除保护和失败回滚。完整 `test` 已包含此用例。

Todo 验收从 `sf new` 开始，库存验收只复制[纯 Proto 模型](../../examples/inventory/)并通过 `sf dev --target … --out …` 启动。每个目标都在独立临时目录运行，使用回环地址、临时端口和空 SQLite 数据库。正常退出或收到 SIGINT、SIGTERM 后，脚本停止服务并清理目录。

- 浏览器测试覆盖 1366×900 和 375×812 下的添加、编辑、勾选、筛选、删除与刷新持久化。库存契约将名称标记为必填，测试空值提交被阻止、只改其他字段仍能保存，并通过 RPC 核对名称、超出 JavaScript 安全整数范围的计数、日期清空和布尔值归零。页面报错、HTTP 错误、横向溢出或 axe 检出的 WCAG 2.0/2.1 A、AA 违规会使测试失败。
- 测试向两个后端分别请求不存在的 Todo 和库存项。Todo 保持默认 404，临时库存契约把未找到改成 429。断言 HTTP 状态、Connect 消息以及原因、国际化键、可重试标记和故障类别四个头的值或缺省。另用不存在的更新路径触发仅声明元数据的 400 错误，检查两种后端都保留空消息。
- 压测写入四条任务后，用 32 个连接向 `ListTodos` 发送 Connect JSON POST 请求，预热 2 秒再采样 10 秒。每个响应须返回四条记录。错误、超时、非 2xx 或响应不符均会失败。输出包含 RPS 和延迟分位数，不设速度门槛。在相同机器和负载下比较结果。
