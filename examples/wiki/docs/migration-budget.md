# Wiki 迁移估算方法

先核对公开契约能否接入，再定位可替换的生产代码。保持行为、权限和时延要求时，从可删除行数中扣除新适配、声明和模板，得到应用净减量。新增依赖、共享实现、运维和回归测试另记。

## 复算

在仓库根目录用同一份源码重建 Wiki、读取应用计划和完整协议描述符。指标定义与框架成本见[生成率复核](generation-study.md)。

```sh
set -e
task --dir examples/wiki generate
snapshot=$(mktemp -d)
node examples/wiki/docs/generation-count.mjs > "$snapshot/count.json"
buf build --config examples/wiki/buf.app.yaml examples/wiki/proto/api \
  --as-file-descriptor-set -o "$snapshot/wiki.bin"
go run ./cmd/sf plan --dir examples/wiki --format json > "$snapshot/plan.json"
(cd examples/wiki && node docs/migration-budget.mjs "$snapshot/wiki.bin" < "$snapshot/plan.json") \
  > "$snapshot/budget.json"
```

[生产规模脚本](generation-count.mjs)先用清单核验生成结果。生成的表单注册本身引用了全部命令。宿主未挂载 `commandForms` 时，从 G 及调用方扫描文本同时去掉表单专属尾段，保留共享字段控件。10 个命令注册中只有 4 个由 [API](../src/web/src/data/api.ts) 通过 [工作区](../schema/custom_templates/views/workspace.ts.tmpl) 调用。其余 6 个注册在 `web/views.ts`，每个扣 1 行，和表单定义不重叠。

[路由](../src/web/src/app/KnowledgeBase.tsx)覆盖 Source、WikiPage 和 Space 默认视图。`pageReview.afterPages` 只减前两个完整页面。`pageReview.afterFunctions` 再减 Space 的 useSpaces、SpaceDetail、SpaceDelete、SpaceList 和 SpacePage。SpaceForm 及其使用的权限、动作和更新输入仍保留。两个值从同一 G 逐步计算，都是静态上限。共用控件里还可能包含未使用的分支，不能按生成文件的增量计算应用节省。

[迁移脚本](migration-budget.mjs)核对 plan 的完整输入输出类型，在包含内部服务的 Buf 描述符里查只读标记和结果结构。输出 `rows` 列出选中函数或片段的路径、首尾行及非空行，计入段内注释。Go 按 gofmt 的顶格函数边界，TS 按具名声明或显式区间定位。若 Go 函数同名、片段标记不符或行区间重叠，脚本会中止。本文的上限只适用于这些片段。

## 查询组合能替代哪些调用

29 个查询中，8 个已经由 CRUD 生成，3 个已有事务包装，分别为 `DescribeConnector`、`PreviewWithdrawal`、`ListCaseReviews`。对剩余 18 个入口检查[组合约束](../../../internal/archir/composition.go)。68 个方法的描述符中没有一个声明 `NO_SIDE_EFFECTS`。外部 gRPC 方法还须有显式绑定。下列两种估算共享同一批 349 行，不累加。

- **并列取值 join** 要求所有输出字段各自为单个消息，不在 oneof 中。17 个入口含标量、重复字段或映射。`MySpaces` 的空间和邀请是两个列表，且同一次读取还绑定交付授权。唯一符合条件的 [CurrentAccount](../src/internal/biz/actions_accounts.go#L30) 只包一个账户，没有并行分支。它现在共 3 行。
- **顺序调用 chain** 要求相邻方法传递完全相同的 Protobuf 消息。以 [ComputeSchemaDiff](../src/internal/biz/actions_meta_schema.go#L10) 的 19 行为例，保留读取、解码、合入提案的第 11–19 行以及判定影响的第 24–27 行。若准备提案、预览、归纳影响三个原生方法已满足类型约束，组合器能替代第 20–23 行的一次调用和错误传播。算上入口签名和结束括号，最多涉及 6 行。现有 [preview](../src/internal/biz/meta_schema.go#L94) 用领域契约。改走公开的 PreviewEvolution 还会改变权限及事务边界。新设三个内部方法要补协议、方法接线、参数转换和只读验证，不能预扣这 6 行。

### 单字段 join 的接线算例

[CurrentAccount](../src/internal/biz/actions_accounts.go#L30)直接从上下文构造响应，整个函数只有 3 行。若新增一个内部只读方法，用 `compose.join` 填充 `account` 字段，按下列最小范围估算接线。

| 新增内容 | 非空行 |
| --- | ---: |
| 内部服务、`sf.arch.v2.cell`、标注 `NO_SIDE_EFFECTS` 的方法和服务结束括号 | 4 |
| 入口 `operation` 中的 `compose.join` 声明 | 1 |
| 导入消息类型、嵌入生成的效果类型和绑定函数 | 3 |
| 读取当前身份、转换为协议消息并返回的函数 | 4 |

这个草案假设可复用现有构造器与权限守卫。去掉 3 行，新增 7 行 Go 和 5 行协议，净增 9 行。这里没有实际改写 Wiki。即使类型匹配，仍需验证只读承诺、请求复制、校验和取消传播。

## 哪些提交能换成标准表单

10 个 command 中，4 个是 Source 与 MetaSchema 创建和更新，已有资源写入、字段掩码与刷新流程。其余 6 个逐项核对。

| 操作 | 可交给表单的工作 | 宿主仍需承担 |
| --- | --- | --- |
| AcceptInvitation | 固定邀请 ID 或令牌，提交、忙碌、错误提示 | 当前身份、成功跳转及邀请列表刷新策略 |
| IssueAgentToken | 简单名称输入 | 授权模式、目录、权限集合、一次展示及撤权复查 |
| ReviewCase | 固定参数的确认提交 | 证据核实、拒绝分支、过期标记、列表互斥和重读 |
| SaveCompleteDocument、SyncDocument | 未找到独立的标准提交步骤 | 点击时的快照、增量、重连、冲突和授权版本 |
| WriteCase | 未找到可替换的浏览器表单 | 外部主体、原件、事件去重和提案处理 |

[邀请码弹窗](../src/web/src/features/Manage.tsx#L573)由[账号视图模板](../schema/custom_templates/views/accounts.tsx.tmpl)读取[表单声明](../schema/wiki/views.yaml)生成。另两个入口在 `forms` 中给出接线片段，用 Wiki 锁定的 Prettier 格式化后统计，完整计入改动的导入、组件选择、身份、传输和成功回调。该命令未声明失效目标，所以示例的 `invalidate` 为空。登录身份由 `accountAccess(user)` 提供，固定值不放到可编辑字段里。

| 入口 | 现有片段 | 接线后 | 应用净减 | 行为差异 |
| --- | ---: | ---: | ---: | --- |
| [邮件链接](../src/web/src/features/Accounts.tsx#L179) | 14 | 16 | −2 | 保留写入空间 ID 和跳转，提交错误与退出错误分开展示 |
| [首页列表](../src/web/src/features/Home.tsx#L132) | 25 | 14 | 11 | 每行单独忙碌，失败就地提示，丢失原有跨行互斥和失败后立即重读 |

两个片段合计净减 9 行，仅改首页净减 11 行。脚本只核对区间和格式化后的代码量，不验证浏览器行为。要保留现行体验，仍须补齐互斥和失败后重读，当前按 0 行计算。验收时应重放连续接受两份邀请、过期邀请、切换账号和离开页面后返回的请求。

## 还需要什么通用组件

只圈定可用独立输入输出做对照的函数，未计入整套编辑器、接入服务、UI 或第三方库。所选函数内也有应用规则。即便全部由维护成熟的外部组件承担，最多触及下表 1,409 行。

| 组件边界 | 范围 | 上限 | 保留给应用的决定和验收 |
| --- | ---: | ---: | --- |
| 账户会话、重置和邮件投递 | 19 个 Go 函数 | 188 | 个人空间初始化和成员权限保留。重放[旧凭证与会话](../src/integration/accounts_test.go)、[重置令牌一次消费](../src/integration/mail_test.go)及事务失败 |
| Office、表格、PDF、OCR 和预览 | 40 个 Go 函数 | 838 | 保留证据锚点、图文对应和来源权限。对比[原件与预览](../src/integration/attachment_parity_test.go)、[取消和超时](../src/internal/ingest/parser_timeout_test.go)、峰值内存与处理时延 |
| 房间接入、快照、光标与草稿 | 18 个 Go 函数，12 个 TS 函数或类 | 383 | 保留授权代次、持久化顺序和发布决定。重放[同角色退群重入](../src/integration/live_grant_test.go)、[跨标签草稿和删除集](../src/web/test/collaboration.test.ts)，比较并发、队列和重连 |

先试文档处理，固定一组原件，对同一页、单元格和图片比较证据定位与预览，再扣回兼容转换、资源限制和部署配置。协作已经使用 ygo、Yjs 和 IndexedDB，文档处理也复用了现成解析器。把这些适配迁入自有共享包仍需维护其实现和测试。没有实际第二个消费者及前后差值时，共享层不计收益。
