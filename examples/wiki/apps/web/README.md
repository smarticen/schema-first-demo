# Wiki 网页

[入口](src/main.tsx)处理登录和工作区切换。[工作区](src/app/KnowledgeBase.tsx)组织原稿、蓝图、协作编辑和知识检索。

| 依赖 | 用途 |
| --- | --- |
| [Wiki 服务契约](../../contracts/api/) | [请求层](src/data/api.ts)调用各领域接口，依据当前会话和空间展示可用操作 |
| [实时服务](../api/internal/realtime/) | 编辑器通过 `/live/` 同步文档。连接和恢复语义见[协作说明](../../docs/collaboration.md) |
| [客户端模块](client/) | 路由、表单和请求处理。Wiki 的命令表单在[本地组件](client/pages/controls.tsx)中维护 |

在 [Wiki 根目录](../../)分别运行 `task dev:api` 和 `task dev:web`。在本目录执行 `npm run build` 将静态站点写入 `dist/`，执行 `npm test` 运行前端测试。浏览器联调由项目根目录的 `task test:browser` 启动。
