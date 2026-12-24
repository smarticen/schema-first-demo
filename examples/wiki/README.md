# Space Wiki — 全栈示例

按[根目录快速体验](../../README.md#快速体验)安装 Go、Task、Node.js 和生成工具后，在本目录运行 `task dev`，打开 [应用](http://localhost:8000/)。Task 自动安装依赖并使用 Vite 构建 React 前端，Go 同端口提供页面与 API。只生成代码时运行 `task generate`。开发前端时可另开终端在 `web/` 执行 `npm run dev`，使用热更新。

注册后自动登录，并会得到可编辑的自然观察手册，包含天空、植物、鸟类、湿地和野外笔记五类共 15 篇文章。每篇配有本地插图、模拟观察表、引用和延伸阅读。点击引用中的「观察原稿」可打开文档库中的协同编辑文档。每个账号都有独立的副本。使用左上角的加号创建可写空间，或切换至已有空间。业务数据保存在本地 SQLite 数据库中。

后端只在 `out/wiki/internal/biz/` 维护业务逻辑。`schema/bindings/app.yaml` 声明应用入口、权限、查询、任务和实时通道。`task dev` 通过 `go run ../../cmd/sf` 使用仓库内的生成器。`service`、`server`、`data` 和 Wire 入口由生成器管理。新增业务文件请在本目录 `.gitignore` 中放行。集成测试在 `out/wiki/integration/`，请保留这些目录。

本示例是一个**Schema 驱动**的多域复杂业务验证样本，用来检验 `sf` 通用框架能力（零 Wiki 专属逻辑内置在脚手架核心中）。

## 邮件配置

本地执行 `task dev`，未设置 SMTP_HOST 时，邮件进入登录页与账号菜单的本地收件箱。开发收件箱仅供单机调试，所有本机用户可查看，服务重启会清空。重置链接有效期 30 分钟，邀请有效期 24 小时。

部署时在环境变量中配置 SMTP_HOST、SMTP_PORT、SMTP_FROM、WIKI_PUBLIC_URL（HTTPS 站点根地址）。需要认证时同时设置 SMTP_USER 和 SMTP_PASSWORD。465 端口使用隐式 TLS，其他端口使用 STARTTLS，默认 587。配置 SMTP 后关闭开发收件箱，不会自动回退。

## 账号与权限

使用 localhost 或 HTTPS 打开应用，注册后创建空间。空间所有者可以转让所有权、管理管理员和删除空间。管理员维护配置、蓝图、数据源及普通成员，编辑者可维护页面与文档，读者只能浏览。邀请需由匹配邮箱的账号使用。登录会话最长七天，改密后所有会话失效。

升级前已有的无主空间不会自动分配。先在可信环境中注册并确认归属账号，再设置环境变量 `WIKI_LEGACY_OWNER` 为其邮箱，重启后重新登录一次。确认空间归属后移除变量并重启。旧邀请码失效，需重新邀请。

## 协同编辑

在可写空间中进入文档库，可新建目录、导入文本或新建文档。复制协作链接，在另一浏览器打开即可同时编辑。`LiveDocument` 使用 Kratos 原生双向流，浏览器通过 `/live` 连接并在首帧发送空间与文档 ID。服务端校验会话和成员权限，实时广播在线状态和光标，Yjs 合并正文、区块和评论，服务端将增量存入 SQLite。等到显示「已保存」再关闭浏览器。在线状态按浏览器会话统计。协作链接不含鉴权信息，仅适用于本机可信环境。

在「空间设置 → 页面蓝图」维护属性和内容区块，编辑已有蓝图时先检查变更。Wiki 总览展示空间图谱，页面顶部可查看局部关系。冲突筛选包含同名页面和失效站内链接。

## 本地体验

创建空间，在「数据源」导入 Markdown、TXT 或 CSV 正文，按需添加版本和配图。在「刷新记录」执行增量刷新，随后在 Wiki 页面查看发布结果。用 `[[页面键]]` 引用其他页面。可选蓝图要求正文含对应标题，必填属性写入来源属性 JSON。刷新失败会回滚本次发布，修复来源后可重试。定时刷新使用本机时区的五段式 Cron，`manual` 表示手动刷新。

示例面向本地可信环境。需要登录并加入空间，邀请发往受邀邮箱。外部客户端使用 Bearer 凭证访问只读 HTTP 接口。来源地址用于溯源，正文和图片由用户导入，未接入外部共享文档、知识库或云端模型。

## 覆盖的通用能力

- **多域拓扑与内部模块**：`SpaceService`、`SourceService`、`MetaSchemaService`、`WikiService`、`RetrievalService`、`RefreshService` + 内部模块 `AuditService`、`CompilerService`。
- **空间隔离与乐观锁**：`scope_field: "space_id"`（列表过滤 + `sfpolicy` 范围校验）、`version_field: "version"`（SQL `version = version + 1` 乐观锁冲突返回 `409 Conflict`）。
- **JSON 与可选字段**：`repeated string`、`map<string, string>`、嵌套 `repeated Message` JSON 列与 `proto3 optional`。
- **事务与领域事件**：`transaction`、`emits_events`、`consumes_events` 驱动 `biz.Transaction` 与 `biz.EventBus` 注入。
- **应用自定义模板（方案 B）**：通过 `.proto` 通用 `meta: { key: "mcp_tool", value: "..." }` 与 `codegen.custom` 自定义模板生成应用自己的 `internal/server/mcp_tools_gen.go`（6 个只读工具目录与 HTTP handler）及 `gen/agent/SKILL.md`，并通过 `ServerOptions.ExtraHTTPRoutes` 挂载。
- **产品 + 工程 + 对外文档一键生成**：`docs/site.yaml` 与 `.proto` / SQL 交叉校验，输出 Mermaid ER 图、权限透视、业务时序图、验收矩阵与离线 Markdown PRD。
- **质量左移**：默认启用 `standard` 预设（复杂度、密钥、规则与重复代码检查）。

## 常用命令

```bash
sf lint --dir examples/wiki
sf verify --dir examples/wiki
sf generate --dir examples/wiki --out ./out/wiki
sf docs export --dir examples/wiki --out ./out/wiki-prd.md
sf docs build --dir examples/wiki --out ./out/wiki-docs
sf docs build --dir examples/wiki --public --out ./out/wiki-public
```

在 `examples/wiki` 下运行 `task docs:build`，然后用 `task docs:serve` 预览[开发文档](http://127.0.0.1:4321/)。公开版使用 `task docs:public` 和 `task docs:serve -- --public`。可用 `sf docs serve --out <构建目录> --port 4322` 指定目录和端口。

### 原稿和页面蓝图

发布时按空行分段，每段必须匹配所选原稿中的完整段落。点击「原文」查看发布时的版本和段落。修改内容请先更新原稿，再发布到 Wiki。

在「空间设置 → 页面蓝图」配置属性、关联目标和多选规则。实体随来源更新，记录按来源版本独立保存。
