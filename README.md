# sf · 按项目约定扩展应用

`sf` 让开发者和 AI 按项目现有框架新增模块。框架提供运行时和接口，项目模板提供新增实例的标准写法与测试入口。构建、类型检查、测试和协议兼容性检查沿用项目工具。

## 在已有项目中新增模块

先找应用已经提供的扩展入口，核对同类实现如何注册、谁负责生命周期、哪些行为需要测试。以 Wiki 的 Actor 为例，在仓库根目录安装命令后进入项目预览。

```sh
go install ./cmd/sf
cd examples/wiki
sf template list --kind module --lang go
sf add module actor apps/api/internal/domain --lang go --name revision_log --add-missing --dry-run
```

Wiki 中的 `actor` 使用项目的 Proto.Actor 运行时。去掉 `--dry-run` 可创建命令类型、写入者注册函数和契约测试入口。业务字段和实际处理器由应用定义。接入步骤见 [Wiki Actor](examples/wiki/README.md#新增-actor-写入者)。

| 扩展入口 | 模板负责 | 产品验证 |
| --- | --- | --- |
| Wiki [Actor 写入者](examples/wiki/apps/api/internal/workers/writer.go) | 命令、注册、回执与取消测试入口 | [发布审计](examples/wiki/apps/api/tests/integration/workspace_test.go)失败时回滚发布 |
| Wiki [资源用例](examples/wiki/README.md#新增资源用例) | 仓储接口、事务与参数保护 | [阅读清单](examples/wiki/apps/api/tests/integration/reading_list_test.go)验证权限、进度和并发修改 |
| Wiki [来源连接器](examples/wiki/README.md#新增来源连接器) | `Connector` 实现和遍历取消测试 | 来源的授权范围和完整性由各连接器验证 |
| Wiki [文件解析器](examples/wiki/README.md#新增文件解析器) | `Parser` 入口和取消测试，注册表同步上传选项 | 日志按原始行号检索，替换文件后仍可打开历史引用 |
| Wiki [提示区块](examples/wiki/README.md#新增提示区块) | YAML 定义经 `task catalog` 生成编辑器配置和 Go 快照规则 | 警告区块在完整保存和重新打开后保留类型与内容 |
| Todo [创建事件订阅](examples/todo/README.md#复用事件订阅方式) | 订阅入口和共享测试 | 按序处理、消息副本和停机 |

在仓库根运行 `task check:patterns`，用 Go、Task、Atlas 和 sqlc 在临时副本中验证新增实例和真实应用行为。参见[模板选择和演进](docs/development-workflow-plan.md#从现有实现提取范式)。

## 快速体验

用 Go 安装命令行工具。以下命令创建一个包含 TypeScript 店铺、Go 订单服务和 Python 报表任务的仓库骨架。

```sh
go install ./cmd/sf
sf new shop
cd shop
sf add app web apps/storefront --lang typescript --purpose "展示商品和订单"
sf add app api apps/orders --lang go --purpose "接收订单并查询状态"
sf add app worker apps/reports --lang python --purpose "消费订单事件并汇总报表"
sf add lib libs/pricing --purpose "订单与报表共用的计价规则"
sf add module fsm apps/orders/internal/state --lang go
sf add module pipeline apps/reports/batches --lang python
task --dir apps/orders check
```

以 `sf add app api apps/orders --lang go` 为例，`api` 选择模板，`apps/orders` 指定输出目录，`go` 选择语言实现。也可以写成 `sf add app apps/orders --template api --lang go`。查看可用模板用 `sf template list --kind app`。

## 项目布局

`sf new` 创建[默认目录](templates/layout/)、项目 README 和[开发指引](templates/layout/AGENTS.md)。`sf add app` 添加独立应用，`sf add module` 添加内部模块。内置 Go、Python 和 TypeScript 应用都可以在组件目录执行 `task check`。

| 目录 | 放什么 |
| --- | --- |
| `apps/` | 所有可独立运行的组件，按职责命名，例如 `web/`、`api/`、`embedding/` |
| `packages/`、`libs/` | 可选的共享包、库和规则目录。包的位置由项目工作区决定 |
| `contracts/` | 组件之间的接口和事件定义 |
| `deploy/`、`tools/`、`tests/` | 系统部署、跨组件工具和联调测试 |
| `templates/` | 项目自有的组件和模块模板 |

上述示例中，订单 API 拥有自己的 `go.mod`，店铺网页拥有自己的 `tsconfig.json`，报表进程从 `main.py` 启动。模板提供起点，业务逻辑由应用实现。已有项目可以指定其他相对路径，用 `--add-missing` 补齐缺失文件。

[布局设计与真实项目参考](docs/architecture.md)

## 多个服务共用一个包

`sf add package` 在给定路径创建一个包，`--lang` 选择模板。下面是三个独立项目中的用法。

```sh
# Go 的多个服务在 backend/ 内共用一个 go.mod
sf add package backend/internal/money --lang go

# TypeScript 工作区使用 packages/* 发现本地包
sf add package packages/ui --lang typescript

# Python 发行目录和导入名可以不同
sf add package analytics/price-rules --lang python --name price_rules
```

目录由调用方指定。项目选择自己的依赖管理方式，`sf` 不会改动现有工作区或消费方的依赖清单。

## 把做法留在项目里

```sh
# 定制团队的 API 模板，再创建库存应用
sf template init templates/languages/go/apps/internal-api --from api
# 在模板中接入团队的 HTTP 框架
sf add app internal-api apps/inventory --lang go

# 复用单写者范式，在库存应用内添加订阅模块
sf template init templates/languages/go/modules/subscriber --from actor
sf add module subscriber apps/inventory/internal/receipts --lang go
```

| 工作 | 入口 |
| --- | --- |
| 为团队定制基础布局 | `sf template export my-layout`，修改后用 `sf new project -r my-layout`。Git 布局可用 `-b` 指定分支 |
| 记录组件职责、调用方和依赖 | [应用模板](templates/apps/)和[模块模板](templates/modules/)，链接实际使用的 Proto、OpenAPI、AsyncAPI、文档或代码 |
| 选择语言和实现 | [范式目录](templates/languages/) 提供 Actor、Effect、FSM、Pipeline、组合查询和事务示例。应用可添加自己的语言、包与模板 |
| 多种语言复用一份业务规则 | [Wiki 的生成工具](examples/wiki/apps/api/tools/catalog/)读取同一份 YAML，更新 Go、TypeScript 和使用指南 |

## 两个独立项目

| 项目 | 运行组件 | 项目模板 |
| --- | --- | --- |
| [Todo](examples/todo/) | [API](examples/todo/apps/api/)和[网页](examples/todo/apps/web/) | [任务创建事件订阅](examples/todo/templates/languages/go/modules/created-subscriber/) |
| [Wiki](examples/wiki/) | [API](examples/wiki/apps/api/)、[网页](examples/wiki/apps/web/)和可选的[图文向量服务](examples/wiki/apps/embedding/) | [资源用例](examples/wiki/templates/languages/go/modules/resource/)和[来源连接器](examples/wiki/templates/languages/go/modules/connector/) |

进入任一项目运行 `task dev`，也可以在两个终端分别运行 `task dev:api` 和 `task dev:web`。各项目独立管理依赖、契约、任务和迁移历史。日常构建直接使用仓库中的绑定，修改接口或 SQL 时再调用相应工具。

[模板格式与用法](docs/development-workflow-plan.md) · [如何选择范式](docs/architecture-composition.md) · [参与开发](CONTRIBUTING.md)
