# Todo

在本目录运行 `task dev`，打开[我的清单](http://localhost:8000/)。服务和网页共用端口。首次启动需要 Go、Node.js 22、npm、Task 和 Atlas。开发命令按锁文件安装依赖，构建页面和服务，应用 SQLite 迁移，再以本地身份启动。开发库位于 `data/todo.db`。

## 运行组件

| 组件 | 职责 | 单独启动 |
| --- | --- | --- |
| [API](apps/api/) | 任务读写、授权、事件订阅和 SQLite 存储 | `task dev:api` |
| [Web](apps/web/) | 编辑任务、展示清单，开发时把请求转发到 API | `task dev:web` |

分开开发时，在 Todo 根目录打开两个终端，分别启动 API 和 Web。仅启动 API 需要 Go、Task 和 Atlas。两个组件各自管理依赖，[对外契约](contracts/)和[模块模板](templates/)由本项目维护。

## 从创建任务看模块边界

| 入口 | 职责 | 下一步 |
| --- | --- | --- |
| [任务页面](apps/web/src/TodoList.tsx) | 编辑标题、备注和完成状态，更新时只发送变化字段 | [客户端组件](apps/web/client/pages/)调用 [TodoService](contracts/api/todo/v1/todo.proto) |
| [服务注册](apps/api/internal/server/) | 接入 HTTP、gRPC、Connect，校验输入与权限 | [请求处理](apps/api/internal/service/todo.go) |
| [业务逻辑](apps/api/internal/biz/todo.go) | 规范化标题，连接创建通知和后台订阅 | [领域操作](apps/api/internal/domain/todo.go)和[事件处理](apps/api/internal/domain/workers.go) |
| [数据访问](apps/api/internal/data/) | 在事务中执行查询，处理版本和存储错误 | [查询与迁移](apps/api/schema/sql/) |

[应用入口](apps/api/cmd/server/main.go)通过 [Wire](apps/api/internal/bootstrap/wire.go) 组合这些模块。[开发身份](apps/api/internal/biz/principal.go)仅为直接的本机浏览器请求或有效令牌提供写权限。服务端执行[方法策略](apps/api/api/todo/v1/todo_policy.go)。单独运行服务可设置 `TODO_TOKEN`。请勿公开开发端口。

## 复用事件订阅方式

[本地模板](templates/languages/go/modules/created-subscriber/)来自正在运行的[审计订阅](apps/api/internal/audit/)。队列和事件复制由[领域模块](apps/api/internal/domain/workers.go)实现。每个订阅有独立的处理函数和序号。先核对原例，预览新模块，再创建并测试。

```sh
sf add module created-subscriber apps/api/internal/audit --lang go --check
sf add module created-subscriber apps/api/internal/metrics --lang go --purpose "统计新建任务" --dry-run
sf add module created-subscriber apps/api/internal/metrics --lang go --purpose "统计新建任务"
task check:go -- ./internal/metrics ./internal/audit -count=1 -v
```

测试覆盖顺序、事件副本隔离、正常停机和停机后拒收。要启用统计，给业务处理函数补测试，然后在 [RegisterWorkers](apps/api/internal/biz/todo.go) 中调用 `metrics.Register(rt, app.events, handle)`。需要订阅内序号时参考 `audit.RegisterOrdered`。普通业务开发无需安装脚手架。

在脚手架仓库根运行 `task check:patterns`，会从 `audit/subscriber.go` 和 `audit/subscriber_test.go` 重新提取候选模板，在临时副本中验证新订阅。提取时只替换小写包名 `audit`，保留事件契约中的 `domain.AuditEventName`。

## 修改与生成

本应用有一个 [Go 模块](apps/api/go.mod)。`apps/api/api/` 下的策略、错误消息和 `apps/web/client/pages/` 下的页面组件可以直接改。带生成标记的文件由各自工具更新，并与输入一起提交。

| 修改 | 应用目录命令 |
| --- | --- |
| Go 业务、网页 | `task check` 依次运行 `check:go`、`check:web`、`test:web`。热更新用 `task dev:web` |
| [服务协议](contracts/api/)或配置 | `task check:proto` 与 HEAD 比较兼容性，可指定 `BASE=origin/main`。用 `task api` 更新 Go、TypeScript 和 [OpenAPI](contracts/openapi.yaml) |
| SQL | `task check:sql` 在内存库回放迁移并编译查询，再用 `task sql` 更新 [sqlc 查询](apps/api/internal/data/db/) |
| 注入关系 | `task wire` |
| 运行前构建或全量检查 | `task build` 或 `task verify` |

更新绑定需要 Buf、sqlc 以及 PATH 中的 Go 插件。用 `task tools` 安装插件和 Wire。数据库迁移单独用 `task migrate`，自定义 SQLite 路径由 `KRATOS_DATABASE_SOURCE` 指定。
