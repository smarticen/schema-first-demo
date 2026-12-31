# Todo API

[服务入口](cmd/server/main.go)向[任务网页](../web/)和其他调用方提供 [TodoService](../../contracts/api/todo/v1/todo.proto)。[请求处理](internal/service/todo.go)调用[领域逻辑](internal/domain/todo.go)，[业务代码](internal/biz/todo.go)负责标题处理和创建通知。

| 依赖 | 用途和失败处理 |
| --- | --- |
| [SQLite](schema/sql/) | [数据层](internal/data/)在事务内执行 sqlc 查询，操作失败时回滚 |
| [后台任务](internal/workers/) | [创建订阅](internal/domain/workers.go)接收创建事件，入队确认与处理完成分开。进程退出时内存队列不持久化 |

在 [Todo 根目录](../../)运行 `task dev:api` 单独启动 API。在本目录运行 `go build ./cmd/server` 可以直接编译，无需构建网页。

在项目根目录运行 `task build` 时，任务会用 `embed_web` 标签将网页嵌入服务。修改协议后运行 `task api`，修改查询后运行 `task sql`。
