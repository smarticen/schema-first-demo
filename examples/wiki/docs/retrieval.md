# PostgreSQL 全文检索与中文图文向量

Wiki 的原文、发布记录、权限、条件、证据与撤回状态以应用数据库为准。PostgreSQL 只保存可重建的分词、向量、分片标识与同步标记。模型只返回向量。两者都无权直接产生事实、链接或可交付的答案。

默认运行 `task dev` 使用本机 SQLite FTS5 和图片相似度。完整的中文跨模态路径需要同时配置 PostgreSQL、pgvector 和一个受信任的图文编码服务。以下命令从 `examples/wiki` 运行，首次构建流程见 [README](../README.md)。

检索请求与命中用 `subject` 表示适用对象，`conditions` 按蓝图的稳定字段标识逐项匹配。展示以证据里的完整组合为准。文本条件只按原值匹配，查询有序成员时使用 `fact`。媒体返回的 `version` 标识原件修订，不能作为业务适用条件。关联的步骤才有权说明某张图片适用于什么对象。

## 1. 准备独立索引库

使用支持 pgvector 的 PostgreSQL。已验证 PostgreSQL 17 和 pgvector 0.8。数据库所有者在独立空库中执行一次[索引初始化脚本](../schema/postgres/migrations/001_search.sql)，扩展安装在默认可见的 schema。应用使用独立的运行账户。下面的 `wiki_indexer` 是示例角色名，替换为实际账号。

```sh
psql "$INDEX_OWNER_DSN" -X -v ON_ERROR_STOP=1 -f schema/postgres/migrations/001_search.sql
psql "$INDEX_OWNER_DSN" -X -v ON_ERROR_STOP=1 <<'SQL'
GRANT USAGE ON SCHEMA wiki_search TO wiki_indexer;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA wiki_search TO wiki_indexer;
SQL
export WIKI_PG_DSN="$INDEX_RUNTIME_DSN"
```

使用独立库隔离测试、生产和恢复演练。一个库中的同一空间只能对应一份应用数据和一个当前模型。连接字符串采用 pgx 格式，远程连接建议校验服务端证书。分词、数据库日志和向量仍可能泄露原文或查询信息，按原文的保密等级管理访问、日志、备份和清除周期。禁止记录查询参数及模型请求体。

只设置 `WIKI_PG_DSN` 即启用 PG 全文检索。标题与正文分别使用 A、B 权重，中文使用相邻双字和单字，原始报错码和配置名再对照原文精确加权。Wiki 和原文两个通道独立降序排列。分数相同的同一组步骤按序号排序，再按稳定的原文、条目、锚点和修订标识打破平局。

常规查询将总名额的 60% 四舍五入给 Wiki，余量给原文。精确报错码或传图查询平分名额，奇数时原文多一个，因此只取一条时优先保留直接命中的原文。保底名额仅供符合权限、范围、相关性且未被完整覆盖的候选使用，空位可让给另一通道。直接命中报错码、图片或新鲜原文时保留原件，其他原文仅在同一修订和锚点的整段文字、条件、引用与媒体均已覆盖时折叠。

查询只含一个标识符时，应用库先按其中必需的词段筛出候选。首段可能紧跟其他文字，末段允许带后缀，因此精确匹配仍要核对原文中的完整符号。最多 1,024 个候选时，PG 的全文查询带上整组 ID。超过该规模就改为在 PG 召回后核对，绝不截取前 1,024 个。多个标识符保留并集语义。向量检索、证据完整性与反证检查都不受这组 ID 限制。

`WIKI_PG_QUERY_TIMEOUT` 限制一次前台 PG 查询及必要的追赶时间，默认 `2s`，可设为不超过 `10m` 的正数。超时会丢弃两路候选并改用应用库。服务总时限依然生效。并发连接建立较慢时可在 pgx 连接串中设置 `pool_min_conns=2` 预热两路连接，并按部署需要设置 `connect_timeout`。

### 多图和混合证据页

同一条目有多张图片或多段动画时，编码器把每个挂载与图注、条目正文一起编码，每批最多 8 个输入。动画取代表帧，不替换原件。PG 与本地条目索引保存按帧数加权的合并向量，应用库的 `media_embeddings` 只为多挂载条目保存分图向量。查询对当前空间、快照和模型中的这些挂载逐一计算余弦相似度，在来源、条件、证据组和读取权限核对后，对保留的挂载取最大值。它与条目分数共用一次语义排序，不因附件多而重复加分。像素比对直接命中时，命中的挂载排在前面。

单段多个步骤时，Markdown 图片有行号，HTML 中的图片只有在图注可唯一对应一行时才确定该行。不清楚属于哪一步的图片可随原件预览，不推荐到具体步骤。仅由图片命中的原文不能替同段其他步骤加分。引用中的 `id@version#anchor` 均须与下载对象相符。同一内容挂到两处仍需分别授权，公开图片链接无法访问图注、其他图片或文档版面。

同一批内，原文和 Wiki 可以引用完全相同的 PNG 帧。参考服务只在当前请求内复用相同输入的视觉编码，每次出现仍按原先的位置和次数参与计算。每批最多 8 个输入、每项最多 24 帧，复用表至多保留 192 条 512 维向量，不跨请求存储。挂载顺序、图注、上下文和正文的计算仍彼此独立。

SQLite [建库脚本](../schema/sql/migrations/001_wiki.sql)定义证据反向索引和逐图向量表。来源变化后按完整证据组判断哪些条目仍能交付，PG 不再召回受影响页的旧标题和联合向量。独立证据仍完整的条目由本地全文索引补充，交付前重新核对原文和引用。重建索引时保留原文及历史修订。

## 2. 准备本地中文编码器

[参考服务](../retrieval/clip/server.py)使用 ONNX Runtime CPU 和本地 Chinese-CLIP ViT-B/16。锁文件面向 Linux x86-64 和 Python 3.12。仓库不含模型或词表，启动和查询均不会下载它们。

使用已获授权的一套中文权重。可以按 [OFA-Sys 官方项目](https://github.com/OFA-Sys/Chinese-CLIP) 的部署环境，运行[官方转换程序](https://github.com/OFA-Sys/Chinese-CLIP/blob/31863c707501bf1605d36842f43deb78793dbc5d/cn_clip/deploy/pytorch_to_onnx.py)导出。例如，在已安装官方转换依赖的 Chinese-CLIP 项目中，`WEIGHTS` 指向已创建的绝对目录，`CHECKPOINT` 指向可信的原始权重。

```sh
export PYTHONPATH="$PWD:$PWD/cn_clip${PYTHONPATH:+:$PYTHONPATH}"
python cn_clip/deploy/pytorch_to_onnx.py --model-arch ViT-B-16 --context-length 52 \
  --pytorch-ckpt-path "$CHECKPOINT" --convert-text --convert-vision \
  --save-onnx-path "$WEIGHTS/vit-b-16"
cp cn_clip/clip/vocab.txt "$WEIGHTS/vocab.txt"
```

参考服务读取包含内嵌参数的两个 FP32 单文件和对应的 WordPiece 词表。自有导出由可信构建端生成并审核 `SHA256SUMS`，每行包含完整 SHA-256 和下表中的文件名。将清单保存在部署者可控的位置，通过 `--manifest /path/to/SHA256SUMS` 同时传给 `weights.py` 和 `server.py`。不要仅凭未验证下载物自行生成的摘要信任该下载。

本地验收使用 [Filmroll 发布的 ONNX 导出](https://github.com/seanyao/filmroll-models/releases/tag/models-v1) 和 [OFA-Sys 词表](https://github.com/OFA-Sys/Chinese-CLIP/blob/31863c707501bf1605d36842f43deb78793dbc5d/cn_clip/clip/vocab.txt)。该组文件采用下列内置校验值，无需额外清单。OFA-Sys 仓库声明 [MIT 许可](https://github.com/OFA-Sys/Chinese-CLIP/blob/31863c707501bf1605d36842f43deb78793dbc5d/MIT-LICENSE.txt)，第三方导出仓库未单列权重许可。部署者应核对模型、词表和导出的使用及分发授权。校验值只能确认文件一致性。

| 文件 | SHA-256 |
| --- | --- |
| `vit-b-16.img.fp32.onnx` | `2fa65b2a5e3f5c7c16a26a88d361f7ae42545e233cf53121c1bc81a1055b301f` |
| `vit-b-16.txt.fp32.onnx` | `f466b51afffbc8a5677deb7013b512179b13494f0d595b17f519e87fa690ef3d` |
| `vocab.txt` | `45bbac6b341c319adc98a532532882e91a9cefc0329aa57bac9ae761c27b291c` |

在 Wiki 项目的 `retrieval/clip` 下使用 uv。示例把三份文件放到已忽略的 `weights/` 目录。

```sh
cd retrieval/clip
uv sync --frozen --no-install-project --python 3.12
.venv/bin/python weights.py
.venv/bin/python server.py --threads 2 --port 8765
```

运行 `.venv/bin/python -m unittest -v test_server` 可先检查协议、图片输入与本机校验逻辑，测试无需权重。

服务只监听回环地址，两路模型预热成功后 `GET /health` 才会返回模型标识和 512 维信息。另开终端，在 Wiki 目录设置 `WIKI_PG_DSN` 后运行以下命令。用实际健康检查的标识配置模型，避免跨权重复用向量。

```sh
curl -fsS http://127.0.0.1:8765/health
export WIKI_EMBED_URL=http://127.0.0.1:8765/embed
export WIKI_EMBED_MODEL=cn-clip-b16-v1-1e714f39979de72da95299fb
task dev
```

服务先将关键帧等比补白到 224×224，保留截图四周，再在统一向量空间内归一化并平均同一条目的代表帧。图文输入按视觉与文本 3∶1 合并并归一化，纯文本和纯图各自编码。文本投影使用前 50 个 WordPiece 和两个边界标记，超长内容仍保留原文和全文检索。模型预处理副本不会替换动画原件。阈值 `WIKI_EMBED_THRESHOLD` 接受 (0, 1] 内的余弦相似度，默认 0.25。上线前使用目标产品的问句、真实截图、动图和相似负例分别校准。模型、词表、预处理或融合算法变化均需要新的模型标识和重建。

较慢的 CPU 部署可设置 `WIKI_EMBED_QUERY_TIMEOUT` 和 `WIKI_EMBED_BATCH_TIMEOUT`，分别限制用户查询和单批后台模型调用。两者使用 Go 时间格式，默认 `10s`、`1m`，接受不超过 `10m` 的正数。前台最多再花 5 秒追赶索引，仍受 HTTP / gRPC 请求的总时限约束。

## 3. 运行、降级与恢复

- 原文分片和本机 FTS 在同步事务内更新。后台任务每秒检查已提交的空间变更。正文无需等待一次全局 Wiki 刷新。PG 同步与编码独立重试，重启后从应用库继续。前台查询也可追赶近期变更。
- SQLite 的[提交标记与视图](../schema/sql/migrations/001_wiki.sql)约束当前可用的原文与已发布 Wiki。PG 按空间串行提交整批变更，只重写标记变化的行。检索复核索引版本、模型和本机事务快照。新旧版本交错时丢弃整组 PG 得分，回到当前本机数据。
- PG 使用 GIN 全文索引和 pgvector 精确余弦计算。索引初始化脚本也为 512 维向量建立 HNSW 索引。为避免近似 Top-K 提前漏掉符合条件的候选，当前查询在空间和通道内精确计算向量距离。大库部署应实测延迟和容量。权限、来源、修订、撤回、条件和证据由应用复核，硬过滤之后再分通道做 RRF 排序。
- 查询先核对空间授权，在本机事务中复核会话或 Agent 凭证，并在交付时复查权限、输入与发布状态。使用已有图片查询还要核对该资产的当前修订。来源撤回一经提交，早先计算的 PG 得分就不能继续交付。
- 后台通常在下一轮轮询加同步耗时后删除 PG 中已退出的行。单次同步最多等待 2 分钟。积压、连续变更、服务停用或断连时没有硬性删除时限，运行恢复后继续追赶。删除索引记录不等于抹除旧行版本、WAL 和备份，需按部署方的保留策略管理。需要重建时，在运维窗口停止实例，按空间删除 `wiki_search.heads` 的对应记录并重启，分片会级联移除并按当前有效数据重建。停用模型后旧向量仍可作为可重建缓存存留，查询不会使用它们。
- 查询截图只参与当前计算。外接编码器会收到查询、索引文本与图片，必须使用获准处理这些空间资料的可信服务，禁用留存和请求体日志。内置编码器不接受图片网址。部署到其他主机需自行配置传输保护、隔离和访问控制。

| `retrievalMode` 中的标记 | 含义 |
| --- | --- |
| `fts5` / `postgresql` | 本次采用本机 / PG 的候选检索 |
| `image-similarity` | 本机图片相似度信号，可以与原生模型并用 |
| `multimodal-rrf` / `pgvector` | 使用统一空间的向量信号 / 在 PG 中执行向量检索 |
| `encoder-offline` / `encoder-mismatch` | 模型地址与名称未配齐、模型不可用、响应无效或维度不兼容，本次禁用该语义信号 |
| `partial` | 编码仍在追赶，当前可用向量可能未覆盖所有分片 |
| `pg-offline` / `pg-stale` / `pg-model-changed` | PG 不可用、快照过期或模型变更，回到本机检索 |
| `fact` | 仅做结构化事实判定，不调用向量模型 |

其他部署可实现相同的 HTTP 接口。`POST` 请求包含 `model` 和按顺序排列的 `inputs` 数组。每项提供 `text` 和可选的 `images`，图片为 `data:image/png;base64,...` 内联帧。响应 `vectors` 是顺序相同、维度固定、非零且有限的向量数组，最多 4096 维。服务端应拒绝未知模型标识。

## 4. 验收真实后端

按第 1 节初始化专用测试库，再在 Wiki 目录运行以下测试。未设置测试变量时，依赖真实服务的用例会明确跳过。测试会创建及删除自己的投影，不要指向生产库。

```sh
unset WIKI_PG_DSN WIKI_PG_QUERY_TIMEOUT WIKI_EMBED_URL WIKI_EMBED_MODEL WIKI_EMBED_THRESHOLD
unset WIKI_EMBED_QUERY_TIMEOUT WIKI_EMBED_BATCH_TIMEOUT
export WIKI_TEST_PG_DSN="$INDEX_TEST_DSN"
export WIKI_TEST_CLIP_URL=http://127.0.0.1:8765/embed
export WIKI_TEST_CLIP_MODEL=cn-clip-b16-v1-1e714f39979de72da95299fb
go -C src test -count=1 -p 2 -v ./internal/pgindex
go -C src test -count=1 -p 2 -v ./integration \
  -run 'Test(PostgresSearchLifecycle|PostgresNativeCLIP|PostgresNativeMultiAttachment|PostgresMixedPageIndependentRecall|PostgresIdentifierRecall|ProjectionOfflineUsesCurrentLocalTerms|ProjectionOfflineEncoder|IdentifierRecall|JointImageRetrieval|MediaAttachmentsNeedUniqueSteps|SemanticMediaOrderAndRemoval|VersionedFilePreview|WithdrawalDuringEncoding|WithdrawalOfQueryAsset|SearchStopsAfterSessionLogout)$'
```

`TestWithdrawalDuringEncoding` 和 `TestWithdrawalOfQueryAsset` 覆盖向量模型调用期间的撤回。`TestSearchStopsAfterSessionLogout` 在编码时注销用户，复查搜索、交付和下载权限。`TestPostgresNativeCLIP` 用相同标题和正文、不同图形的两条原文，检验中文描述能否在没有词面重合的情况下找到正确截图或原始 GIF，再验证纯图和中英文图文联合查询。`TestPostgresSearchLifecycle` 使用可控的编码响应单独验证后台追赶、全文命中、更新与撤回。`TestIdentifierRecall` 与 `TestPostgresIdentifierRecall` 使用同一组输入检查相同前缀、不同标点、Unicode 字母紧邻和多个错误码的命中边界。测试结果只适用于这些场景，不能据此推断任意领域的召回率。

`TestPostgresExactCosineRanking512` 用 192 个受控的 512 维向量核对 pgvector 数值与排序。四个查询方向分别配合不限、有限及空的词法候选集，再分 Wiki 和原文通道与双精度余弦参考比较。在 PostgreSQL 17、pgvector 0.8.0 的隔离测试库中，24 份排序一致，564 条分数的最大绝对偏差为 `1.11e-7`。该测试可发现向量分支被词法筛选误伤或阈值判断、数值转换引入的偏差。实际语义效果仍需在业务样本上评估。

## 5. 独立复测目录、检索和演进预览的开销

在 Wiki 目录运行以下命令。基准在临时应用库执行，关闭外接模型和 PostgreSQL。各规模均先通过真实发布得到一个样本，再在同一套表、索引和触发器中批量扩展为 1,000 或 10,000 个不同来源、主题和页面，每页包含一段正文、一个 Wiki 条目和一项原文依据。

```sh
go -C src test -p 1 ./integration -run '^$' \
  -bench '^BenchmarkWikiRetrieval$' -benchtime=1x -benchmem -cpu 1
```

按同一规模比较目录首屏、翻页、属性筛选、检索无结果、唯一词、共享前缀的错误码、广义词和蓝图标题变更预览。每次读取 50 个目录项，检索最多返回 10 个结果。`bound-reads/op` 只统计通过应用 SQL 绑定发起的读取，不含框架仓储调用。`AfterEmbedding` 测量仅写入派生向量后旧游标要求重新翻页的比例，期望为零。

### 固定错误码样本的解释

独立 SQL 对照在同一空间使用 10,000 个主题，每个主题各有一行 Wiki 和一行原文，共 20,000 个分片。正文都含 `common`、`err` 和 `demo`，每个主题有一个独有的编号，正文示例为 `common lookupitem00002 ERR_DEMO_item00002`。查询 `ERR_DEMO_item00002` 时，原先对 `err`、`demo` 和 `item00002` 取并集会返回全部 20,000 行。当前 SQLite 必需词段及词序初筛返回 2 行，分别是这一主题的原文和 Wiki。查询公共词 `common` 仍然可召回全部分片。

这两个数字只表示这组固定数据中进入后续处理的词法候选数，不能推出普遍加速倍数或召回率。独立 PG 语句对照用可控的二维向量验证词法限制不会缩小向量候选。真实 512 维中文模型的图文验收见第 4 节，未把这 20,000 行作为真实模型吞吐样本。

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
go -C src test -count=1 -p 1 ./internal/connector ./internal/ingest
go -C src test -p 1 -run '^$' -bench '^BenchmarkConnectorInventory10000$' -benchtime=1x -benchmem ./internal/connector
go -C src test -count=1 -p 1 ./integration \
  -run 'Test(ReparseKeepsSourceIdentityAndRevision|SameRevisionConflictHoldsOriginalAndCopies|SameRevisionChangedAtConfirmation|ProviderOrdinalCannotGoBackwards|ConnectorWorksheetAttachmentParity|ConnectorPageDenialDoesNotRevokeVerifiedPrefix)$'
```

Go 基准从业务方法调用计时到返回结果，不含数据准备、完整编译、网络和客户端渲染。样本使用统一的单段正文与简单属性。目录普通翻页按更新时间与稳定 ID 定位，精确统计总数仍需扫描匹配索引。复合条件筛选还要检查同一证据组中的条件。部署前需针对多段正文、多个适用维度、跨页依赖和实际分词分布重测。
