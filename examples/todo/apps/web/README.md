# Todo 网页

[入口](src/main.tsx)把[任务清单](src/TodoList.tsx)接入[任务路由](client/pages/App.tsx)。用户可以新建任务、修改标题和备注、切换完成状态。

| 依赖 | 用途 |
| --- | --- |
| [TodoService](../../contracts/api/todo/v1/todo.proto) | [客户端](client/todo/v1/)通过 `/rpc/` 读取和更新任务 |
| [客户端模块](client/) | 路由、表单校验及请求处理。任务字段和操作权限由[本地客户端](client/sdk.ts)定义 |

在 [Todo 根目录](../../)分别运行 `task dev:api` 和 `task dev:web`。在本目录运行 `npm run build` 将静态站点写入 `dist/`。项目根目录的 `task build` 会将网页嵌入 [Go 服务](../api/cmd/server/assets.go)。
