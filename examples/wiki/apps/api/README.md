# Wiki API

[主进程](cmd/server/main.go)提供[空间管理、来源同步、蓝图、刷新、页面和检索](../../contracts/api/)以及[实时编辑](internal/realtime/)。[工作区](internal/biz/workspace.go)执行授权和业务规则。[只读 MCP 入口](cmd/mcp/main.go)与服务共用 Go 模块，通过已配置的端点访问 Wiki。

| 依赖 | 用途和失败处理 |
| --- | --- |
| [SQLite 或 PostgreSQL](schema/sql/) | 持久化原稿与发布记录。启动时取得数据库写入权，无法取得时退出 |
| [来源连接器](internal/connector/) | 遍历授权范围。读取中断时保留上次成功的快照 |
| [后台任务](internal/workers/) | [编译与审计](internal/biz/architecture.go)共用发布事务，写入失败会中止发布 |
| [Embedding](../embedding/) | [向量客户端](internal/domain/embedding_effect.go)调用本机推理服务。未配置模型时使用全文检索和图片相似度 |

在 [Wiki 根目录](../../)运行 `task dev:api`，仅启动 API，无需 Node.js。独立编译使用 `go build ./cmd/server`。根目录的 `task build` 会先构建网页，再使用 `embed_web` 标签把它嵌入二进制文件。

SQL 查询由 `task sql` 更新，[知识规则和入门内容](schema/wiki/)通过 `task catalog` 同步到后端、网页及参考文档。
