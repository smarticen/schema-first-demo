# 全文检索与本地图文向量

Wiki [选择 SQLite 或 PostgreSQL](../README.md#数据库与运行) 保存原文、发布记录、权限、证据、全文索引和向量。默认使用 SQLite FTS5 和图片相似度。选择 PostgreSQL 后，全文检索使用同一业务库的 GIN 索引。跨模态检索还需配置受信任的图文编码器。编码器只返回向量，应用在本地计算余弦相似度并核对证据。以下命令从 `examples/wiki` 运行，首次构建流程见 [README](../README.md)。

检索请求与命中用 `subject` 表示适用对象，`conditions` 按蓝图的稳定字段标识逐项匹配。展示以证据里的完整组合为准。文本条件只按原值匹配，查询有序成员时使用 `fact`。媒体返回的 `version` 标识原件修订，不能作为业务适用条件。关联的步骤才有权说明某张图片适用于什么对象。

## 1. 本地候选检索

常规查询将总名额的 60% 四舍五入给 Wiki，余量给原文。精确报错码或传图查询平分名额，奇数时原文多一个，因此只取一条时优先保留直接命中的原文。保底名额仅供符合权限、范围、相关性且未被完整覆盖的候选使用，空位可让给另一通道。直接命中报错码、图片或新鲜原文时保留原件，其他原文仅在同一修订和锚点的整段文字、条件、引用与媒体均已覆盖时折叠。

查询只含一个标识符时，应用库先按其中必需的词段筛出候选。首段可能紧跟其他文字，末段允许带后缀，因此精确匹配仍要核对原文中的完整符号。多个标识符保留并集语义。向量检索、证据完整性与反证检查都不受这组 ID 限制。

### 多图和混合证据页

同一条目有多张图片或多段动画时，编码器把每个挂载与图注、条目正文一起编码，每批最多 8 个输入。动画取代表帧，不替换原件。本地条目索引保存按帧数加权的合并向量，应用库的 `media_embeddings` 只为多挂载条目保存分图向量。查询对当前空间、快照和模型中的这些挂载逐一计算余弦相似度，在来源、条件、证据组和读取权限核对后，对保留的挂载取最大值。它与条目分数共用一次语义排序，不因附件多而重复加分。像素比对直接命中时，命中的挂载排在前面。

单段多个步骤时，Markdown 图片有行号，HTML 中的图片只有在图注可唯一对应一行时才确定该行。不清楚属于哪一步的图片可随原件预览，不推荐到具体步骤。仅由图片命中的原文不能替同段其他步骤加分。引用中的 `id@version#anchor` 均须与下载对象相符。同一内容挂到两处仍需分别授权，公开图片链接无法访问图注、其他图片或文档版面。

[建库脚本](../apps/api/schema/sql/sqlite/migrations/001_wiki.sql)定义证据反向索引和逐图向量表。来源变化后按完整证据组判断哪些条目仍能交付，检索排除受影响页的旧标题和联合向量。独立证据仍完整的条目由本地全文索引补充，交付前重新核对原文和引用。重建索引时保留原文及历史修订。

## 2. 在本机运行 EmbeddingGemma 2 与 Google LiteRT-LM

不启用模型时，`task dev` 仍使用本地全文检索和图片相似度。需要中英文和图文召回时，可以选择 [Google EmbeddingGemma 2](https://huggingface.co/google/embeddinggemma-2) 的 440M 图文版。[RetrievalService](../contracts/api/retrieval/v1/retrieval.proto) 通过 [向量处理函数](../apps/api/internal/domain/embedding_effect.go)调用本机 LiteRT-LM。

在 Linux x86-64 上准备好 Task、uv、curl 和 sha256sum。首次执行 `model:serve` 会用 uv 获取 Python 3.12、[LiteRT-LM 0.21.0](https://pypi.org/project/litert-lm/0.21.0/) 及其依赖，用 curl 下载约 370 MiB 的[固定版图文权重](https://huggingface.co/litert-community/embeddinggemma-2-text-vision-440m-litert-lm/tree/538e6574db281b4fe17993a3212f10c73bd678c6)。[模型任务](../apps/embedding/Taskfile.yml)在导入前和每次启动前检查 SHA-256。损坏文件不会被自动覆盖。常规生成、构建和查询均不会下载模型。

```sh
# 终端一，在 examples/wiki 下
task model:serve
```

```sh
# 终端二，也在 examples/wiki 下
curl -fsS http://127.0.0.1:9379/v1/models
task dev:gemma
```

模型放在独立的 `WIKI_LITERT_HOME`，默认为 `${XDG_CACHE_HOME:-$HOME/.cache}/wiki-litert-lm`。自定义端口时，在两个终端设置相同的 `WIKI_LITERT_PORT`。单独部署时，同时设置 `WIKI_EMBED_MODEL` 与 `WIKI_EMBED_URL` 才会启用模型。只允许受信任的 HTTP 或 HTTPS 端点，路径必须以 `/v1/embeddings` 结尾，不能包含用户信息、查询参数或片段。

```sh
export WIKI_EMBED_MODEL=eg2-tv-440m-92dcbea1-v1
export WIKI_EMBED_URL=http://127.0.0.1:9379/v1/embeddings
export WIKI_EMBED_QUERY_TIMEOUT=45s
export WIKI_EMBED_BATCH_TIMEOUT=4m
```

这个版本把文字、图片或动画代表帧映射到同一 768 维空间。音频未接入。驱动采用 [LiteRT-LM 的多模态请求格式](https://github.com/google-ai-edge/LiteRT-LM/blob/v0.21.0/python/litert_lm_cli/commands/serve/openai_embeddings.py)，外层按样本分批，每个内层数组把一段文字与其图片放在一起编码。文档、搜索和相似度分别使用 `title: none | text: `、`task: search result | query: `、`task: sentence similarity | query: ` 前缀。应用校验返回的模型名、样本索引、数量与向量维度，只接受最多 4096 维的有限非零向量，归一化后按样本索引还原顺序。索引键加上 `litert-lm/eg2-v1/` 前缀，隔离不同版本的向量。更换权重、提示或预处理时也要换标识，等待后台重建。

只在可信的隔离环境中运行推理服务。模板只绑定回环地址，并丢弃服务的标准输出和错误输出，避免断连错误记录正文或图片。应用端每批至多 8 个样本，每个样本至多 24 帧，只发送内联 PNG，拒绝本地路径、外部图片网址和端点重定向。不要把原生 CLI 服务公开给不受信任的客户端。CPU 处理多帧可能耗时数分钟，应按真实负载调整时限和并发。

`WIKI_EMBED_THRESHOLD` 接受 (0, 1] 内的余弦相似度，默认 0.25。上线前使用目标产品的问句、真实截图、动图和相似负例分别校准。

较慢的 CPU 部署可设置 `WIKI_EMBED_QUERY_TIMEOUT` 和 `WIKI_EMBED_BATCH_TIMEOUT`，分别限制用户查询和单批后台模型调用。两者使用 Go 时间格式，默认 `10s`、`1m`，接受不超过 `10m` 的正数。前台最多再花 5 秒追赶索引，仍受 HTTP / gRPC 请求的总时限约束。

## 3. 运行、降级与恢复

通过 `POST /v1/retrieval/search` 验收时，用已登录的浏览器或已有检索授权的客户端。普通 `application/json` 按 Go 标签读取 `space_id`、`top_k`，结果字段为 `retrieval_mode`。采用 OpenAPI 中的 `spaceId`、`topK` 和 `retrievalMode` 时，把 `Content-Type` 与 `Accept` 均设为 `application/protojson`。空间字段必须传入当前成员有权访问的空间。

- 原文分片和全文索引在同一事务中更新，正文检索无需等待 Wiki 编译或图文编码。后台任务补算向量。编码器不可用时仍可使用全文和图片相似度。
- 检索在应用库内核对授权、修订、撤回状态和适用条件，分别对 Wiki 与原文候选进行排序。用已有图片查询时还会核对该资产的当前修订。交付前复查权限、输入与发布状态。
- 查询截图只参与当前计算。外接编码器会收到查询、索引文本与图片，必须使用获准处理这些空间资料的可信服务，禁用留存和请求体日志。内置编码器不接受图片网址。部署到其他主机需自行配置传输保护、隔离和访问控制。

| `retrievalMode` 中的标记 | 含义 |
| --- | --- |
| `fts5` / `postgresql` | SQLite / PostgreSQL 全文检索 |
| `image-similarity` | 本机图片相似度信号，可以与原生模型并用 |
| `multimodal-rrf` | 使用统一向量空间的语义信号参与融合排序 |
| `encoder-offline` / `encoder-mismatch` | 配置不完整、模型不可用、初次建索引未在等待时间内产出向量、响应无效或维度不兼容，本次禁用该语义信号 |
| `partial` | 编码仍在追赶，当前可用向量可能未覆盖所有分片 |
| `fact` | 仅做结构化事实判定，不调用向量模型 |

## 4. 验收检索与编码器

以下命令默认使用临时 SQLite。若要验证 PostgreSQL，在运行测试前按[选择数据库](../README.md#数据库与运行)设置 `WIKI_TEST_DATABASE_URL`。以下用例用本地数据和模拟的 LiteRT-LM 服务验证协议、权限和降级，无需模型权重。

```sh
go -C apps/api test -count=1 -p 2 -v ./tests/integration -run '^Test(SearchLifecycle|CurrentLexicalTerms|OfflineEncoder|BackgroundIndexDrainsBacklogAfterRetry|MixedPageIndependentRecall|IdentifierRecall|JointImageRetrieval|MediaAttachmentsNeedUniqueSteps|SemanticMediaOrderAndRemoval|VersionedFilePreview|WithdrawalDuringEncoding|WithdrawalOfQueryAsset|SearchStopsAfterSessionLogout)$'
```

`TestIdentifierRecall` 检查报错码与相邻字符的匹配边界。`TestWithdrawalDuringEncoding` 和 `TestWithdrawalOfQueryAsset` 覆盖编码期间的撤回。`TestSearchStopsAfterSessionLogout` 检查会话注销后的搜索、交付和下载权限。

### 用真实的 EmbeddingGemma 2 验收

按第 2 节启动服务后，在测试终端显式设置 `WIKI_TEST_LITERT_URL`。使用自定义模型标识时设置 `WIKI_TEST_LITERT_MODEL`。未配置测试端点时，依赖模型的测试会跳过。测试不会读取应用部署端点。

```sh
export WIKI_TEST_LITERT_URL=http://127.0.0.1:9379/v1/embeddings
go -C apps/api test -count=1 -timeout=30m -v -run '^TestNativeEmbeddingGemma2$' ./tests/integration
go -C apps/api test -run '^$' -bench '^BenchmarkEmbeddingRetrieval$' \
  -benchtime=1x -count=3 -timeout=45m ./tests/integration
```

`TestNativeEmbeddingGemma2` 用中文描述、图片和图文联合输入查找截图与 GIF，并验证多附件证据定位、语义归类和段落归位。另有[固定对照集](../apps/api/tests/integration/embedding_bench_test.go)，在六条中文知识和两张几何图中取向量相似度第一名。每组先预热，然后编码 8 项候选，再分两批查询共 16 次。该测试隔离向量信号，不含全文检索、图片哈希、授权和融合排序。

### EmbeddingGemma 2 图文 440M 实测结果

| 中文改写 | 英文查中文 | 中英文查图形 | 合计首位命中 | 编码 8 项候选 | 两批共 16 个查询及打分 |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 5/6 | 6/6 | 4/4 | 15/16 | 10.99 s | 3.38 s |

测试环境为 Linux x86-64、Xeon Platinum 8370C，Go 基准使用 `GOMAXPROCS=2`。三轮首位命中数一致，耗时取各项中位数。批量耗时会随机器负载变化，不能代表单次交互延迟。合成小样本的命中率也不能直接外推到实际知识库。

## 5. 独立复测目录、检索和演进预览的开销

在 Wiki 目录运行以下命令。基准在临时应用库执行，关闭外接模型。各规模均先通过真实发布得到一个样本，再在同一套表、索引和触发器中批量扩展为 1,000 或 10,000 个不同来源、主题和页面，每页包含一段正文、一个 Wiki 条目和一项原文依据。

```sh
go -C apps/api test -p 1 ./tests/integration -run '^$' \
  -bench '^BenchmarkWikiRetrieval$' -benchtime=1x -benchmem -cpu 1
```

按同一规模比较目录首屏、翻页、属性筛选、检索无结果、唯一词、共享前缀的错误码、广义词和蓝图标题变更预览。每次读取 50 个目录项，检索最多返回 10 个结果。`bound-reads/op` 只统计通过应用 SQL 绑定发起的读取，不含框架仓储调用。`AfterEmbedding` 测量仅写入派生向量后旧游标要求重新翻页的比例，期望为零。

### 固定错误码样本的解释

独立 SQL 对照在同一空间使用 10,000 个主题，每个主题各有一行 Wiki 和一行原文，共 20,000 个分片。正文都含 `common`、`err` 和 `demo`，每个主题有一个独有的编号，正文示例为 `common lookupitem00002 ERR_DEMO_item00002`。查询 `ERR_DEMO_item00002` 时，原先对 `err`、`demo` 和 `item00002` 取并集会返回全部 20,000 行。当前 SQLite 必需词段及词序初筛返回 2 行，分别是这一主题的原文和 Wiki。查询公共词 `common` 仍然可召回全部分片。

这两个数字只表示这组固定数据中进入后续处理的词法候选数，不能推出普遍加速倍数或召回率。真实图文模型的验收见第 4 节，未把这 20,000 行作为真实模型吞吐样本。

### 规模边界

本地单线程、每组一次的对照中，1,000 页与 10,000 页的普通首页和下一页分别约分配 80 KB 和 82 KB，独有错误码查询约分配 39 KB。相同条件覆盖全部页时，筛选目录从约 2.6 MB 增至 25.8 MB。公共词命中全部分片时，检索从约 12.9 MB 增至 129 MB。以上是一次调用的累计分配量，不能据此估计进程的峰值内存。高频词仍需检查完整候选集。应使用实际空间规模、属性分布和查询并发复测，避免把选择性查询的延迟套用到大范围召回。

## 6. 原件版面与表格预览

`GetRawFile` 在有页码或幻灯片定位的 `FileLocation` 上返回 `preview_url`。使用同一版本的原件在服务端本地渲染单页 PNG，最长边 1440 像素。PDF 需要 Poppler 的 `pdftoppm`，幻灯片还需要 LibreOffice Impress 和 `pdftotext`。PPT 先按解析流程转为 PPTX。导出包含隐藏幻灯片并核对总页数，演讲者备注仍在文字摘录中单独展示。字体缺失可能改变版面，无法渲染或页数不符时只提供摘录和原件下载。预览不作为事实依据。

服务按当前用户或只读 Agent 授权读取指定挂载、修订和锚点，响应前和分段传输时继续复核。转换使用独立临时目录和 LibreOffice 用户配置，输出文档或图片不得超过 12 MiB。每个进程同时只执行一次预览转换，含排队的 `WIKI_PREVIEW_TIMEOUT` 默认为 `90s`，上限 `5m`。外层请求更短时会先中止。`task dev` 的 HTTP 超时为 `90s`，直接启动服务默认为 `5s`，部署时请给 `KRATOS_HTTP_TIMEOUT`、反向代理和客户端预留转换及下载时间。处理外部文件的服务宜部署在限制网络、内存、CPU 和临时磁盘的隔离环境中。

XLSX 默认打开第一张有数据的工作表，可切换工作表并按单元格、矩形区域或行号定位。CSV 和 TSV 用相同坐标预览。界面每次展示至多 50 行、24 列，公式和链接按提取到的文字显示，不在浏览器中执行。单元格定位沿用原始工作表地址，合并区域保留左上角原值。

## 7. 原件、解析代次与重试

连接器按来源和外部文档记录远端修订键与历史最大顺序号。修订值只在同一来源和外部文档内比较，可包含斜线或任意前缀。每份原件保留文件摘要，正文、位置和媒体指纹按修订与解析代次分别记录。

同一原件重新解析后可产生新的本地引用版本，平台文档身份与远端修订不变。旧引用继续指向原解析结果、定位和文件。重新获取原件需要上游仍允许访问。解析代次与 Wiki 蓝图演进各自独立。

远端回退、同修订换件或同一解析代次的存档指纹不一致时，保留旧快照，暂停把该原件及其转述交付为当前内容。下一轮重新获取并核验原件。仅恢复有效版本或确认新的修订后才能解除。历史下载仍须通过当前授权。

KMS 列表里已返回的正文会与存档核对。仅返回元数据的附件依赖上游版本承诺，若怀疑上游静默覆盖，请运行全量同步以重新读取字节。静态站支持站点地图、页面锚点和常见延迟加载图片属性。多个静态页面引用同一文件时，按地址排序选取一个稳定的引用页面作为所属页面。无法从静态内容推断仅由 JavaScript 生成的链接。

同一轮中断后，已获取的原件、逐项待办和最后成功游标仍保存在应用库。KMS 的位置偏移与飞书的分页令牌不能证明跨次请求的清单相同，重启时会从头核对清单。尚未确认的原件会重新下载。自包含附件仅在新收到的字节摘要、上游修订、所属页面和解析代次均吻合，且没有待核对问题时，才能复用已落盘的解析结果。缺少原件、明确失权、正文冲突和手动全量同步都必须重新核验。直到枚举终页及必要的独立复查结束，才会推进成功游标。

整空间清单的后续页明确拒绝访问时，已核实的兄弟页面可继续读取。未核实分支及其转述暂停交付，原公开分享被撤销，在重新授权后仍然失效。缺口影响未明时暂停空间确定值。上游明确拒绝根来源时则撤回整个来源。临时故障和发现原件变化分别按规格 §4.5、§8.2 处理。

每个来源的 `WIKI_CONNECTOR_LIMIT` 默认 2,000 项，页面和附件都计入。部署可配置 1 至 50,000 的整数，配置无效时采用默认值。超出上限会保留进度、提示枚举未完成，不根据截短清单删除文档。请同时按真实租户的速率、文件大小和解析耗时设置 `WIKI_REFRESH_TIMEOUT`。上限允许的条数并不保证在默认时限内完成。

`BenchmarkConnectorInventory10000` 在内存模拟的 HTTP 响应中运行实际连接器。KMS 样本有 10,000 个页面和空的附件清单，飞书样本有 5,000 个节点及其 5,000 个已登记附件。测试先在清单中途模拟后续页拒绝访问，再重新遍历并确认无重复、无漏项。该用例只计元数据枚举和版本比较，未测真实租户网络、数据库写入、正文解析或完整刷新。

在 Wiki 目录运行以下测试。飞书、KMS 和帮助站采用本地 HTTP 仿真，需另用已获授权的真实租户检查平台接口与账号权限。

```sh
go -C apps/api test -count=1 -p 1 ./internal/connector ./internal/ingest
go -C apps/api test -p 1 -run '^$' -bench '^BenchmarkConnectorInventory10000$' -benchtime=1x -benchmem ./internal/connector
go -C apps/api test -count=1 -p 1 ./tests/integration \
  -run 'Test(ReparseKeepsSourceIdentityAndRevision|SameRevisionConflictHoldsOriginalAndCopies|SameRevisionChangedAtConfirmation|ProviderOrdinalCannotGoBackwards|ConnectorWorksheetAttachmentParity|ConnectorPageDenialDoesNotRevokeVerifiedPrefix)$'
```

Go 基准从业务方法调用计时到返回结果，不含数据准备、完整编译、网络和客户端渲染。样本使用统一的单段正文与简单属性。目录普通翻页按更新时间与稳定 ID 定位，精确统计总数仍需扫描匹配索引。复合条件筛选还要检查同一证据组中的条件。部署前需针对多段正文、多个适用维度、跨页依赖和实际分词分布重测。
