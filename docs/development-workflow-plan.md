# 项目布局、应用与范式模板

`sf` 按目录创建项目、应用和模块。应用选择建模方式、语言和依赖。通用部分只读取文件、渲染文本和添加文件。语言名取自目录，无需向框架注册编译器、运行时、包管理器或协议。

## 创建项目和组件

```sh
sf new shop
cd shop
sf add app web apps/storefront --lang typescript --purpose "展示订单"
sf add app api apps/orders --lang go --purpose "接收订单并提供进度查询"
sf add app worker apps/reports --lang python --purpose "汇总订单"
sf add lib libs/pricing --purpose "计价规则"
sf add module fsm apps/orders/internal/state --lang go
sf add module effect apps/storefront/src/labels --lang typescript
sf add module pipeline apps/reports/batches --lang python
```

`sf new` 展开一份[项目布局](architecture.md#默认布局)，创建项目 README 与顶层目录。默认布局将独立运行的组件放在 `apps/` 下，组件内部的模块随组件维护。自定义布局可通过 `-r` 提供。已有仓库直接运行 `sf add`，也可以用 `-d <项目根>` 指定仓库。路径始终相对项目根，命令不会自动拼接目录前缀。

## 选择应用模板

`sf add app <模板> <目录>` 和 `sf add module <模板> <目录>` 使用相同的选择规则。模板名也可以通过 `--template` 或 `-t` 指定，例如 `sf add app apps/orders -t api --lang go`。每次指定一次模板名。目录名可以和模板名不同。

| 应用模板 | 通用模板记录的边界 | 内置语言实现 |
| --- | --- | --- |
| [api](../templates/apps/api/) | 调用方、接口契约、外部依赖与失败处理 | [Go](../templates/languages/go/apps/api/) 提供独立模块和 HTTP 入口，[TypeScript](../templates/languages/typescript/apps/api/) 提供可接入 Fetch 运行时的请求处理函数 |
| [web](../templates/apps/web/) | 使用者、页面入口、所依赖的接口 | [TypeScript](../templates/languages/typescript/apps/web/) 提供页面入口和编译配置 |
| [worker](../templates/apps/worker/) | 触发方式、交付语义、重试与停机 | [Go](../templates/languages/go/apps/worker/) 和 [Python](../templates/languages/python/apps/worker/) 提供从标准输入逐行处理 JSON 的示例 |
| [blank](../templates/apps/blank/) | 启动、配置、停止方式和依赖 | 通用说明，可从这里定义新的应用类型 |

不指定语言或找不到对应语言实现时，若有同名通用模板，就只写入通用模板中的文件。内置通用应用模板仅提供 README。用 `sf template list --kind app --lang go` 可以提前看出哪些应用有 Go 实现。

Go 应用默认使用 `example.com/<应用名>` 作为模块路径。要指定其他路径，在项目内创建 `orders.yaml`，写入 `module: company.example/orders`，再给添加命令传入 `--data orders.yaml`。这个字段只由相应模板读取。

## 创建共享包

`sf add package <目录>` 和 `sf add lib <目录>` 分别选用 [package](../templates/modules/package/) 和 [lib](../templates/modules/lib/) 模块模板。前者按语言创建包，后者记录共享库边界。目标目录按仓库的工作区或模块边界选择。以下命令互相独立。

| 命令 | 写入范围 |
| --- | --- |
| `sf add package backend/internal/money --lang go` | 包声明 `doc.go` 和 README，沿用现有 Go 模块，不创建嵌套 `go.mod` |
| `sf add package packages/ui --lang typescript` | 私有包的 `package.json`、`src/index.ts` 和 README。由消费方工具链编译源码 |
| `sf add package analytics/price-rules --lang python --name price_rules` | [Python 打包配置](https://packaging.python.org/en/latest/guides/writing-pyproject-toml/)、`src/price_rules/__init__.py` 和 README |

名称默认取路径末段。Go 包名和 Python 导入名需要有效的标识符，可用 `--name` 单独指定。TypeScript 包名也可以由 `--data` 提供的 `name` 字段指定，例如 `@shop/ui`。工作区成员、消费方依赖、发布方式和版本由项目维护。

团队可以用 `sf template init templates/languages/python/modules/package --from package` 导出 Python 包模板，再改为项目自己的包结构。也可以直接在本地定义其他模板名，用 `sf add module <模板名> <路径> --lang python` 创建。

## 选择范式

内置实现都可以单独取用。将模块连接起来时，直接写本语言的函数调用、依赖注入或库配置。

| 范式 | [Go](../templates/languages/go/modules/) | [TypeScript](../templates/languages/typescript/modules/) | [Python](../templates/languages/python/modules/) |
| --- | --- | --- | --- |
| `actor` 单写者 | channel 与取消上下文 | 异步生成器按需消费消息 | 单协程消费 asyncio 队列 |
| `effect` 依赖调用 | 函数类型 | Promise 查询函数 | 异步 Callable |
| `fsm` 状态机 | 显式状态转移 | 联合类型与转移表 | Enum 与转移表 |
| `pipeline` 分阶段处理 | 两个有界队列 | 异步迭代，按需拉取 | 同步迭代，单批处理 |
| `composition` 独立读组合 | 并发读取，失败时取消同组操作 | Promise.all | asyncio.TaskGroup |
| `transaction` 事务边界 | database/sql，回调内可绑定 sqlc | 注入现有驱动的事务函数 | 注入事务上下文管理器 |

这些实现由语言生态决定。示例中 Promise.all 拒绝时另一个读取可能仍在进行，Python 的 TaskGroup 会尝试取消同组任务。队列容量、内存所有权、异常与重试策略写在相应模块的 README 和实现中。需要公司内的 Actor 系统、事件总线或数据库库时，把接线放进团队模板，依赖版本由项目的清单与锁文件管理。

## 把项目里的做法变成模板

先确定哪些文件随整个应用创建，哪些文件在同一个应用内会反复添加。下面用团队的队列消费者和单写者模块演示。

```sh
sf template init templates/languages/python/apps/consumer --from worker
# 在应用模板中接入团队的队列客户端和配置
sf add app consumer apps/invoices --lang python --purpose "消费开票请求"

sf template init templates/languages/python/modules/processor --from actor
# 在模块模板中定义状态更新和取消语义
sf add module processor apps/invoices/billing --lang python --purpose "按顺序处理开票请求"
```

| 模板范围 | 通用模板 | 语言实现 |
| --- | --- | --- |
| 独立应用 | `templates/apps/<名称>/` | `templates/languages/<语言>/apps/<名称>/` |
| 内部模块与包 | `templates/modules/<名称>/` | `templates/languages/<语言>/modules/<名称>/` |

`sf template init` 从上表中的目标路径识别种类和语言，复制内置模板到新目录。也可显式指定 `--kind app` 或 `--kind module` 和 `--lang`。省略 `--from` 时，应用从 `blank` 开始，模块从 `module` 开始。已有模板可直接修改。

判断模板来源时先限定种类和名称，再依次查找项目语言版、项目通用版、内置语言版、内置通用版。命中后使用整个目录。省略 `--lang` 只选择通用模板。找不到匹配时，命令会列出该模板可用的语言。

`sf template list` 按种类、名称、语言、来源列出模板，`*` 表示通用。可以用 `--kind app` 或 `--kind module` 筛选。加上 `--lang` 后，每个名称只显示实际会用到的版本。

## 模板格式

目录层次与输出一致。普通文件原样复制。文件名以 `.tmpl` 结尾时，按 Go 的 `text/template` 语法处理内容，去掉末尾的 `.tmpl`，并用 `.Name` 替换相对路径里的 `__name__`。例如 `__name__.java.tmpl` 配合 `--name Review` 输出 `Review.java`。调用方负责让名称符合目标语言规则。

| 可用数据 | 来源 |
| --- | --- |
| `.Name` | 项目、应用或模块的目录名，可用 `--name` 指定 |
| `.Kind`、`.Pattern` | 模板种类（`app` 或 `module`）与选中的模板名 |
| `.Path`、`.Purpose`、`.Language` | 目标相对路径、`--purpose` 和 `--lang` |
| `.Data` | 应用通过 `--data` 提供的 YAML 或 JSON，可选 `--data-schema` 指向 JSON Schema |

项目布局只接收 `.Name` 和 `.Data`，输入路径相对当前工作目录。添加组件或模块时输入路径相对项目根。除模板内置函数外，可用[文本和 JSON 函数](../internal/scaffold/render.go)。面向目标语言的转义和格式化由模板与项目工具处理。可以直接把现有工具的结构化输出交给模板，不需要把数据转换成架构协议。

## 分发布局

导出默认目录、项目 README 和内置模板，按团队需要裁剪语言和组件。再用定制后的目录创建项目。

```sh
sf template export my-layout
# 修改 my-layout 中的目录和模板
sf new knowledge -r my-layout
cd knowledge
sf add app api apps/api --lang go --purpose "提供知识检索接口"
sf add app web apps/web --lang typescript --purpose "编辑与检索知识"
sf add app blank apps/embedding --purpose "通过 HTTP 提供图文向量"
```

这里给推理应用创建一份边界说明。团队可以把模型准备与启动脚本放进 `templates/apps/embedding/`，以后通过 `sf add app embedding <目录>` 一起创建。实际的运行入口见 [Wiki 的组件分工](../examples/wiki/README.md#运行组件)。

`-r` 支持本地目录和 Git 仓库，Git 布局可用 `-b` 选择分支或标签。布局根目录中的项目文件按路径展开，随布局分发的 `templates/apps/`、`templates/modules/` 和 `templates/languages/` 原样保留，等到添加组件或模块时再取用。

## 增量添加文件

```sh
sf add app consumer apps/invoices --lang python --add-missing
sf add module processor apps/invoices/billing --lang python --add-missing
```

默认只创建新目录。显式补齐只写缺失文件，包括仍在模板中、已由开发者删除的文件。已存在的文件保持原样，删除模板文件不会删除应用源码。修改输入后需要更新已有实现时，在另一目录生成并审阅差异。长期由 sqlc、Buf 等工具维护的文件继续按原工具的规则刷新。
