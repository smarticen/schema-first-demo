# Wiki 图文向量服务

[启动任务](Taskfile.yml)用 LiteRT-LM 加载 EmbeddingGemma 2，监听本机回环地址。Wiki API 发送文本和可选图片，接收每个样本的向量。[API](../api/internal/biz/embeddings.go)负责索引、检索和超时处理。推理服务不访问 Wiki 数据库。

## 启动

在本目录运行 `task serve`，或在 Wiki 根目录运行 `task model:serve`。首次运行会下载并校验模型。运行环境、缓存和模型来源见[检索说明](../../docs/retrieval.md)。

| 接口 | 用途 |
| --- | --- |
| `GET /v1/models` | 列出已加载的模型 |
| `POST /v1/embeddings` | 按[客户端请求格式](../api/internal/domain/embedding_effect.go)批量计算图文向量 |

默认端口为 `9379`。修改端口时在两个终端设置相同的 `WIKI_LITERT_PORT`。在另一个终端从 Wiki 根目录运行 `task dev:gemma` 接入此服务。仅启动 API 时，按[检索说明](../../docs/retrieval.md)设置 `WIKI_EMBED_URL` 和 `WIKI_EMBED_MODEL`，再运行 `task dev:api`。
