# Wiki 实现与验收

[产品规格](product-spec.md)给出目标，[治理规则](meta-schema.md)说明知识的适用条件和发布边界，[验收对照](v3/product-audit.md)列出应用测试与外部实测的入口。本文记录运行方式。


## 1　哪一份记录可以改变什么

|问题|当前事实源|派生结果和检查位置|
|---|---|---|
|SQL 查询怎样生成|[共享业务查询](../apps/api/schema/sql/queries/)与[方言目录](../apps/api/schema/sql/)|sqlc 生成 `apps/api/internal/queries`，业务和检索查询共享事务|
|服务入口与授权|[契约](../contracts/api/)、[服务注册](../apps/api/internal/server/)和[权限](../apps/api/internal/biz/permissions.go)|Buf 生成传输绑定，应用检查会话及资源范围|
|哪些资料获得了授权|当前空间、成员、授权目录、来源实例、当前同步指针|[请求鉴权](../apps/api/internal/biz/permissions.go)和[媒体请求](../apps/api/internal/biz/resources.go)在访问时检查。撤回后不能持旧链接取证|
|原文写了什么|按来源、原稿修订和位置标识的原始材料。文档库的可编辑原件只采用明确完整保存的修订|[不可变原稿](../apps/api/internal/biz/state_workspace.go)与[编辑器投影](../apps/api/internal/biz/materialize.go)。评论、在线状态和光标不进入正文|
|下次应采用什么结构|管理员显式保存的完整目标和退役动作|[演进计划](../apps/api/internal/biz/evolution.go)使用规范化后的生效态与保存态计算净差异。未提交表单只存在于打开它的浏览器|
|线上页面应怎样理解|同一笔发布事务写入的结构、页面、条目、条件、证据与来源声明|[冻结、组装](../apps/api/internal/biz/projection.go)和[提交](../apps/api/internal/biz/publication.go)。索引、目录、引用图、摘要和工具响应由它派生|
|能否给出确定答复|有效发布与当前来源共有的声明、当前全集的一致性、授权和完整依据|[单值判定规则](product-spec.md#57-结论范围与证据)与 [判定测试](../apps/api/tests/integration/facts_test.go)|

原稿可以相互矛盾。页面的 `quality=current` 表示当前投影可供阅读。只有[来源声明判定器](../apps/api/internal/biz/resolve_facts.go)能返回确定值。检索命中、段落反馈和模型摘要只能提供参考。

### 首次导入与重试

同一份原稿可以投向多个主题。首次导入以原稿和投向一起记录未完成项，另存对应页面、类型与来源修订。某条关联暂时无法解析时，保留它和依赖它的页面，独立页面仍能发布。重试会重新核验来源和已发布主题。不能借重试丢弃原有页面。已有类型的结构迁移必须完整验证并原子切换。

[准备阶段](../apps/api/internal/biz/bootstrap.go)先装入空间内的候选集合，分窗口校验，每个窗口最多 128 页。[发布阶段](../apps/api/internal/biz/import_batches.go)把相互依赖的页面放在同一批。若依赖组超过窗口，就等整组准备好再一起提交。每次提交前以全量原稿和这次将可见的全部页面重算主题和证据。如果缺少声明的对象或依据，就合并后续批次再验。每一批在同一事务内核验输入代次、提交增量、登记未完成项、推进发布号并写入审计。后续批次失败，已经提交的批次仍可读。窗口限制的是准备步长，内存仍随候选集合和证据总量增长。

[自动内链](../apps/api/internal/biz/mentions.go)只解析当前空间内唯一匹配的标题和别名，绕过代码、显式链接、转义文本和自引用。重名保留原字面文本。自动插入的跳转标记只用于阅读与导航。比对原件、复用编译结果和索引摘录时保留原文措辞。

### 从原稿读取普通字段

原稿开头可以有一段逐行填写的元数据。允许先写一级标题。比如下面的“部门”和“启用日期”分别对应文本和日期字段。

```markdown
# 设备借用

部门：技术支持
启用日期：2026-03-01

借用前请先登记。
```

[字段解析](../apps/api/internal/biz/property_names.go)要求已选中对应段落并且每行都有冒号。每行的值保留为一项，单值字段出现多个不同值时须修正原稿。每个值都能追溯到实际修订上的 `p1` 或 `p2`，移除一条记录时单独撤回。按字段 ID 填写的值优先。字段改名保留已生效的历史名称。不同字段曾用同一名称时，停止按该名称自动填值。原件分流、关系、动态清单、条件、适用范围和问题维度需显式指定，正文里提到的内容不会自动变成这些判断。

### 自动归类的边界

先使用管理员指定的投向、已发布投向和唯一的名称、别名或字面提示。若有多个字面匹配，交给管理员选择。为新原件启用[语义归类](../apps/api/internal/biz/semantic_routing.go)需要配置可信 `WIKI_EMBED_URL` 和 `WIKI_EMBED_MODEL`，并单独指定 `WIKI_CLASSIFY_MIN`。只启用向量检索不会自动改变类型选择。

服务把本空间允许选择的类型名称与说明、原件标题和正文开头最多 2,048 个 Unicode 码点送给该模型。按余弦相似度四舍五入到百万分之一，最高分要达到 `WIKI_CLASSIFY_MIN`，还要领先另一候选至少 `WIKI_CLASSIFY_GAP`（默认 0.08）。两者均应为 (0, 1] 内且取整后为正的数，部署前应按实际领域校准。例中模型仅负责选类型。它拿不到为页面命名、撰写字段、合并身份、替换原文或作答的接口。遇到含声明的原件、转述、人工投向、待核定来源和未开放回溯的历史材料时不会发起归类请求。独立的原文检索索引仍可能编码这些材料。严格实体清单在选型之后照常生效。

分数过低、相近或相同时保留未归类材料供检索，治理视图提示人工选择。模型服务错误或候选向量缺失时保留原稿并停止这次发布。不能剔除掉未返回的对手后选出赢家。已经发布的类型在后续更新中沿用，模型升级不会静默重新解释现有主题。

### 没有板块标题的原稿

带有标题的原稿按明确的章节对应关系编译。需要从无标题的普通原稿中提取板块时，在蓝图中为板块填写“撰写要求”，并在服务器上另设 `WIKI_SECTION_MIN`。它控制段落分配的最低分，与类型归类共用可信编码器和 `WIKI_CLASSIFY_GAP`。留空即停用推断，原有明确标题仍然生效。已有原稿可以通过添加明确标题、保存完整修订再更新来纠正误分。

例如排障手册的两个板块分别设为“症状”与“处理”，撰写要求可分别写“出现的错误信息”和“按顺序执行的修复操作”。下文先记录处理步骤，后记录症状。

```text
1. 选择工作表
2. 检查列名

导入表格时出现 ERR_ROW_12
```

[分配器](../apps/api/internal/biz/semantic_sections.go)只向模型提供板块名称、撰写要求及各段原文的开头。每项要求和段落各限 2,048 个 Unicode 码点。模型每批最多处理 8 项输入，只返回向量。编号步骤、列表与普通段落先由程序确定可以选的形式。普通段落不能被模型改成操作步骤。引用按原稿定位，即使蓝图把症状排在处理之前，症状仍引用第二段，两个步骤仍来自第一段。

已选定段落的人工归类、结构化声明、标明适用范围的条目、带有元数据头的文档和转述案例保留显式规则。整段模型分配有歧义时，该页不能凭部分结果发布。同类型、同一原稿修订的既有分配可沿用原板块键，模型变更不会改投新板块。删除板块或改变形式时仍须经过演进校验。相关边界见[测试](../apps/api/tests/integration/semantic_sections_test.go)。

### 自动更新与重试

[定时更新](../apps/api/internal/biz/schedule.go)按当前分钟收集到期空间，释放数据库游标，再提交给[编译管线](../apps/api/internal/biz/pipeline.go)。并发上限读取管线的实际工作线程数。手动刷新、全量重建、失败重试共用同一空间的执行名额。运行中收到的多次请求只登记一次补跑，定向重试取来源并集，全量重建优先。补跑使用新的任务号、最后一个请求的身份和新冻结的输入。每次执行的总时限由 `WIKI_REFRESH_TIMEOUT` 指定，格式如 `15m`。未设置或无法解析为正时长时使用 5 分钟。网络请求、格式解析和模型调用各自还受更短的独立时限约束。

手动更新和定向重试可设置 `background=true`。收到任务号时，[运行记录](../apps/api/internal/biz/refresh_progress.go)已写入。省略该选项沿用同步调用。空间里正在更新时，后来请求共用[一次补跑](../apps/api/internal/biz/refresh_queue.go)和独立的排队编号。补跑启动时再次核对请求者当前权限。页面只轮询更新记录，结束后再刷新本空间目录、当前页和治理数据。

每个外部来源显示同步情况。展开记录时按当前读取权限获取名称。`changed_count` 是变更页数，包含 `withdrawn_count` 计入的撤回页。页面从当前目录转为归档或移除时计入一次。以后再改动历史副本或再次全量重建不重复计数。`publication_count` 与发布、引用、检索变更及审计在同一事务内推进。仅当本轮正常结束且没有提交任何批次时显示“无变化”。即使页面数量没变，蓝图生效仍算一次发布。

[选择数据库](../README.md#数据库与运行)后，PostgreSQL 使用专用连接上的会话级咨询锁限制写入进程。SQLite 使用文件锁。同一个 SQLite 数据库文件只允许一个 Wiki 服务进程。多个用户可同时在线。应用工厂通过 `pragma_database_list` 取得 SQLite 已打开的主文件名，在恢复任务、启动工作线程和接收请求之前用 `gofrs/flock` 尝试取得排他锁。第二个进程即使换端口也会退出。文件查询、锁操作或文件身份核对出错时中止启动。匿名内存库没有跨进程共享的主文件，不需要锁。

Linux 直接锁住主文件。其余支持的平台使用解析符号链接后的 `.wiki.lock` 伴随文件，拒绝多硬链接的主文件。需使用可靠执行操作系统锁的本地文件系统。服务运行期间不得替换数据库、移动伴随文件或让其他写入程序绕开准入检查。停服排空后关闭锁，进程崩溃时由操作系统释放。不要用手动删除锁文件的方式接管数据库。

取得锁后才核对上一进程遗留的执行和排队记录。未发布记为失败，已提交过批次记为部分完成。保留最近成功批次及原始待办，管理员可以重新核对并重试。重启不会替离线用户重新使用旧凭证执行。多实例部署需要另行设计协调和回收机制。

## 2　如何验证

在 `examples/wiki` 目录工作，工具安装见 [README](../README.md)。修改治理规则时，要补充对应的应用回归用例。日常开发用 `task dev` 快速启动，契约变化时可单独用 `task generate` 更新绑定。

完成变更后运行一次 `task verify`，包括代码生成、前后端构建、应用测试和严格质量检查。涉及页面交互或多人协作时，再运行 `task test:browser`。浏览器验收使用临时数据库，需预先安装 Playwright Chromium 或配置 `WIKI_CHROMIUM`。

下列命令用于在生成后单独排查问题。

|命令|检查范围|
|---|---|
|`npm --prefix apps/web test`|客户端、路由、相对光标、含删除集的持久化确认|
|`go -C apps/api test -count=1 ./...`|临时 SQLite、Kratos、Connect、标准 WebSocket、受控连接器与 MCP 测试|
|`go -C apps/api test -race -count=1 ./...`|Go 竞态检测，需要启用 cgo|

|验收情境|可复查的证据|
|---|---|
|空间切换、刷新并发、计划中再保存、审计失败回滚|[工作区](../apps/api/tests/integration/workspace_test.go)、[刷新进度](../apps/api/tests/integration/refresh_progress_test.go)、[演进](../apps/api/tests/integration/governance_test.go)|
|清单调整、动态关联、稳定页面、三种退役与同名消歧|[演进测试](../apps/api/tests/integration/governance_test.go)、[身份历史](../apps/api/internal/biz/schema_history.go)|
|对象和适用条件不能交叉拼接，未知不能当通用，条件组合必须逐行核对|[反例实测](../apps/api/tests/integration/evidence_policy_test.go)、[检索](../apps/api/tests/integration/retrieval_test.go)|
|截图、步骤媒体、原图回放、下载和撤销|[媒体](../apps/api/tests/integration/media_test.go)、[文件](../apps/api/tests/integration/uploads_test.go)|
|外部资料、附件、分页、部分失败和重试|[受控 HTTP 服务](../apps/api/tests/integration/connectors_test.go)。真实租户还需验证授权、返回字段、配额和删除语义|
|同一文档先后加入、同时修改、断线同步、降权|[标准提供者](../apps/api/tests/integration/live_test.go)、[编辑后发布](../apps/api/tests/integration/collaboration_test.go)、[浏览器](../apps/web/e2e/workspace.spec.ts)|
|Agent 只读接入、案例幂等和拒绝覆盖人工修订|[MCP](../apps/api/tests/integration/mcp_test.go)、[案例](../apps/api/tests/integration/cases_test.go)|

## 3　协作服务

浏览器先用生成的 `DocumentStatus` 获取当前角色、`serverPath`、`room`、已提交快照的状态向量与删除集。`serverPath` 默认为 `/live`，房间名为 `空间 UUID.文档 UUID`。浏览器在同源 Cookie 下直接连接标准 `WebsocketProvider`。普通的 Yjs 客户端不需要实现应用的 Protobuf 握手。应用的文档结构为顶层 `blocks` 数组和 `comments` 数组。每个正文区块是带有 `id`、`type` 及 `Y.Text` 类型 `text` 的 `Y.Map`，任务项另有完成标记。光标使用相对位置。第三方客户端必须遵守[文档约束](../apps/api/internal/document/document.go)。

`ygo` 管理房间、副本、同步消息、Awareness 和背压。`/live/` 由服务端注册。Kratos 登录与空间角色接入由 [Wiki 适配层](../apps/api/internal/realtime/handler.go)负责。连接时验证权限，写入前在事务内重验，发送前检查收件人，空闲连接也定期复查。客户端关闭 BroadcastChannel 旁路。本地未确认编辑使用账号、空间和文档隔离。会话撤销后服务端拒绝后续读写。无法收回已经显示或导出到设备的内容。

浏览器只有在服务器的持久化快照包含本地新增和删除时才能提示“草稿已保存”。协作者仍可继续编辑。用户点击“保存完整修订”时，服务端再次检查完整修订、持久草稿序号和实际所见状态。落后时拒绝提交，并保留协作稿供核对。评论、光标和在线人数不构成原文。

默认单进程、每房间至多 64 个连接、每次更新和文档检查点上限各 8 MiB。当前示例按连接统计在线人数。同账号的两个标签页是两个客户端。生产环境应按实际人数和文档体量测试持久化延迟、写放大和历史清理。跨进程房间广播、断网期间持续编辑与长期离线副本尚未作为交付承诺。

## 4　适用范围和证据

文本、日期和关联分别校验。`6.1.4+` 与 `7.0` 是两个独立的文本值。比较需要显式选择所属对象、集合、分支和清单修订。无界端点只覆盖该版已登记成员。复核顺序不允许把后来插入的成员指定为新的受支持对象。

适用范围使用 `subject` 和 `values`，检索请求与命中使用 `subject` 和 `conditions`。条件按蓝图实际字段标识传递，例如 `{"region":"华东","channel":"2026 春季版"}`。只指定地区时不会推断发行渠道或产品版本。按问题查询时用 `fact` 指定对象和条件，见[条件建模](meta-schema.md)。

多个对象分别填写条件行。页面标签只对页面筛选起作用。原稿为整个文档明确声明的范围也必须有原件依据。条目、步骤和媒体均按适用的完整组合交付。未知条件不能当成明确不限。

当来源中存在可机器读回的结构化声明时，同一主题的全部同键声明一起判定。不同页面、原文引用、检索排名和模板不能拆开相反的声明。只允许交付完整的一组依据。

### 如何登记可判定的声明

先在内容结构中保存页面类型和问题，再发布蓝图。问题首次生效时确定含义，简称可以变更。在来源编辑器中选「添加结构化声明」，选问题、规范主题、所属对象和条件，填写原文记录的值，勾选共同依据。编辑器会在原稿中插入独立的 `ares-facts` 段落。`$page` 表示该原稿唯一对应的主题，`$topic` 表示这个主题自身。跨原稿声明选择已经登记的稳定主题，无需重新定义问题。

原件中的结构化记录可以由来源系统产生。举例来说，假定蓝图中的问题 ID 是 `print-default`，主条件为精确文本，第一段原文写明该设置。原件可在独立段落内包含以下内容。

````markdown
```ares-facts
[{"topic_id":"$page","question_id":"print-default","owner_id":"$topic","primary":{"kind":"text","text":"6.1.4+"},"axes":[],"value":"开启","requires":["p1"]}]
```
````

`requires` 可以指定本原件的段落，也可引用另一件原文的精确位置。检索时切换到「按问题查询」，选择目标和所有条件。结果同时展示原始问句和完整证据。遇到同一键的新反证，纵使其尚未发布也立即暂停确定答复。移除唯一的旧依据后，后补来的同值新声明需先进入一次成功发布。参见[原文格式](../apps/api/internal/biz/declarations.go)、[所需依据](../apps/api/internal/biz/fact_dependencies.go)和[有序条件](ordered-conditions.md)。

## 5　资料接入与检索

上传原文件上限 12 MiB。支持文本、Markdown、HTML、CSV、TSV、XLSX、DOCX、PPTX、DOC、PPT、PDF、PNG、JPEG、GIF 和 WebP。旧版 Office 转换需要 LibreOffice。PDF 需要 Poppler 的 `pdftotext`、`pdfimages` 和 `pdftoppm`，扫描件需要 Tesseract，`WIKI_OCR_LANG` 默认 `eng`。使用中文扫描件时先安装语言包再配置 `chi_sim+eng`。建议将解析组件置于资源受限的隔离环境中。原文件按原稿修订保留，引用可以定位段落、页码、幻灯片、行和单元格。媒体通过授权链接读取，原文件不会因单张图片公开而公开。

DOC、PPT 转换的 `WIKI_OFFICE_TIMEOUT` 默认 `30s`，整份 PDF 解析的 `WIKI_PDF_TIMEOUT` 默认 `90s`。两者接受不超过 `5m` 的正时长，配置无效时使用默认值。外层时限更短时会先中止。独立服务的 `KRATOS_HTTP_TIMEOUT` 和 `KRATOS_GRPC_TIMEOUT` 默认均为 `5s`，`task dev` 设为 `90s`。同步上传或手动拉取大文件时，服务和客户端超时应覆盖处理全程。后台刷新的单轮预算为 `5m`，连接器单次网络请求为 `20s`。

解析最多输出 10,000 段和 128 张内嵌图片，展开数据上限为 64 MiB。PDF 限 500 页，按页保留 Poppler 提取的版面文本。没有可选文字或单页内嵌位图合计达到 90,000 像素时，会调用 Tesseract。混合页先按可选文字坐标遮盖临时渲染中的对应区域，避免把页眉、页脚重复识别成相似的错误码。OCR 以长边 1,800 像素开始，按文字加权的平均置信度低于 80 时尝试 900 像素。只有置信度提高且保留至少一半字符才采用第二份结果。置信度只用于选择解析结果，不能决定事实是否成立。纯中文扫描件可单独使用 `chi_sim`。细小截图、复杂版面和表格仍可能漏字或错序，应回到原件核对。

XLSX 按工作表与坐标定位。合并区域的引用返回左上角实际储存的值及坐标。没有缓存值的公式只展示表达式，解析时不会执行计算或打开外部链接。旧版 Excel 的 XLS 需先转为 XLSX 或 CSV。Word 页眉、页脚使用独立锚点，保留正文段号。HTML 正文采用 `html-to-markdown/v2` 转换，保留常见表格、列表、代码与安全链接。来源页面的相对链接按原页地址补全，本地上传没有站点地址时保留相对路径文字。来源内嵌图片仍经连接器的授权范围校验。

由部署方设置 `WIKI_CONNECTIONS`。配置只存令牌变量名，值由部署环境提供。下面的域名和空间 ID 需换成实际授权的资源。空间管理员在来源中填写对应的连接名称和已允许的根。

```json
{
  "support": {
    "kind": "confluence",
    "base": "https://docs.example.org/wiki",
    "token_env": "SUPPORT_ACCESS",
    "spaces": ["SPACE_UUID"],
    "roots": ["SUPPORT", "page:42"]
  },
  "team": {
    "kind": "feishu",
    "base": "https://open.feishu.cn/open-apis",
    "web": "https://team.example.org",
    "token_env": "FEISHU_ACCESS",
    "spaces": ["SPACE_UUID"],
    "roots": ["111/node"]
  },
  "help": {
    "kind": "help",
    "base": "https://help.example.org/",
    "spaces": ["SPACE_UUID"],
    "roots": ["/manual/"]
  }
}
```

帮助站点适配静态网页与站点地图，Confluence 使用 REST 内容和附件接口，飞书使用知识空间、文档块和媒体接口。令牌的获取与续期由部署方负责。配置的同步范围不等于每个阅读者在上游系统的个人访问范围。只有可共享给整个目标空间的资料才应接入。同步遍历不完整时保留上一次有效资料。上游明确失权或经完整清单确认删除后，执行撤回。

SQLite 的 FTS5 或 PostgreSQL 的全文索引负责词法召回，图片特征用于本地相似图召回。可选图文向量服务由 `WIKI_EMBED_URL` 和 `WIKI_EMBED_MODEL` 一起启用，`WIKI_EMBED_THRESHOLD` 控制余弦阈值，默认 0.25。模型应为同一空间内文本和图片提供相同维数的联合向量。更换权重或预处理方式时必须变更模型标识。服务将收到原稿片段、图片及用户查询，请只在可信部署中配置。接口接受 HTTP POST 的 `{"model":"model-name","inputs":[{"text":"查询","images":["data:image/png;base64,..."]}]}`，按输入顺序返回 `{"vectors":[[0.1,0.2,0.3]]}`。检索时分批补齐文档向量，当前查询不会作为文档写入。模型不可用或尚未完成补齐时，响应会标明降级。未启用模型时，本地图像相似度无法覆盖任意跨模态语义。

部署时可配置 [全文检索与中文图文模型](retrieval.md)。目录按发布、当前输入和权限绑定分页游标。后台向量刷新不改变目录的阅读顺序。

原件下载在读取前验证身份和资源，返回响应头和每段至多 32 KiB 的数据前重查同一份授权。授权失效会截断响应，不能撤销已经发送的字节。见[分段交付测试](../apps/api/tests/integration/download_delivery_test.go)。

## 6　Agent

从 `examples/wiki` 运行 `go -C apps/api run ./cmd/mcp` 可启动 stdio 服务。配置 `WIKI_ENDPOINT`（站点根地址）、`WIKI_SPACE_ID` 和 `WIKI_AGENT_TOKEN`。回环地址允许 HTTP，其他地址需要 HTTPS。使用有 `wiki:read`、`retrieval:read` 权限的独立凭证。只读工具为 `wiki_search`、`wiki_read_page`、`wiki_list_pages`、`raw_read_source`、`raw_get_file` 和 `raw_get_asset`。工具经过与浏览器相同的 Connect 接口和授权逻辑。

`wiki_list_pages` 不传参数时只返回页面类型计数和至多五个常被引用的实体。按当前不同引用页数统计，排除自引用、归档、待更新和不可见页。同一页面的关系引用和正文链接只算一次。`include_recent` 可按需请求最近页面。`node_type` 为 `*` 时跨类型浏览，`sources` 是未分类目录，指定其他类型时按该类型约束。默认每页 50 项，上限 100。游标绑定查询、空间、调用方和资料状态。目录或授权变化后要从第一页重查，向量索引后台补算不影响原有翻页顺序。

案例写入另外签发仅限指定目录的凭证。`case:create`、`case:append`、`case:update` 分开授权。管理界面为 AI 助手默认附加 `case:review`，提案只有经管理员核实才会写入。既有受托业务凭证只用于外部已核实流程，详见[案例回写](collaboration.md#agent-案例回写)。相同事件标识和内容可以安全重放，修改已有案例必须带最新原稿修订。如果期间发生人工编辑，需要先读取最新内容再进行业务合并。
