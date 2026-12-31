# 多组件仓库怎么分目录

项目按组件职责组织。先找负责这件事的应用或服务，再进入它自己的语言、构建工具和模块。比如订单服务切换实现语言时，调用方仍可沿 `contracts/orders/` 找到它的接口。

## 实际项目的取舍

| 项目 | 仓库里能看到什么 | 在 sf 中采用的做法 |
| --- | --- | --- |
| [Google Online Boutique](https://github.com/GoogleCloudPlatform/microservices-demo#architecture) | 多语言服务集中在 `src/`，共享协议在 `protos/`，部署清单独立存放 | 同一职责的代码留在一个组件目录，跨组件契约与部署单独组织 |
| [Immich](https://github.com/immich-app/immich) | Web、移动端、服务端和机器学习组件并列，还有 `open-api/`、`packages/` 和 `e2e/` | 客户端和后台组件有各自的入口，跨组件资源可从顶层找到 |
| [Mattermost](https://github.com/mattermost/mattermost) | 分开维护 `webapp/`、`server/`、`api/`、`tools/` 和 `e2e-tests/` | 仓库级工具和联调测试独立于具体服务 |
| [Nx 的目录组织建议](https://nx.dev/docs/concepts/decisions/folder-structure) | 分组布局把应用和可复用库分开，并允许按业务范围继续分组 | 在多个组件确实需要共享时再提取库，按能力命名 |

这些项目采用不同的目录名。下面的分组是 sf 的默认选择，已有项目可沿用自己的目录和工作区工具。

## 命令和模板的边界

| 开发时要做的事 | 入口 | 改动范围 |
| --- | --- | --- |
| 初始化仓库 | `sf new shop` | 布局、项目说明和随布局分发的模板 |
| 增加独立进程 | `sf add app worker apps/reports --lang python` | 一个应用的入口、依赖和运行说明 |
| 增加内部能力 | `sf add module pipeline apps/reports/batches --lang python` | 一个模块的实现、边界和示例 |
| 在组件间共享实现 | `sf add package packages/ui --lang typescript` | 项目选定位置的包，引用关系由工具链管理 |

应用类型由模板定义。例如向量推理服务可以使用团队的 `embedding` 模板，同一项目中的 API 也可以有一个名为 `embedding` 的客户端模块。两者分别从 `templates/apps/` 和 `templates/modules/` 查找。新应用类型只需新增模板目录。语言变体放在 `templates/languages/<语言>/` 下，生成文件的位置由命令中的目标路径决定。

## 默认布局

`sf new shop` 创建[顶层目录和 README](../templates/layout/)。以下缩进的组件展示添加应用、服务和库后，代码与配置分别放在哪里。

```text
shop/
├── apps/                     可独立运行的组件
│   ├── storefront/           TypeScript，含 tsconfig.json 和 src/
│   ├── orders/               Go，含 go.mod、私有模块和本服务的 SQL
│   └── reports/              Python，消费订单事件并汇总报表
├── packages/                 可选的工作区包目录
│   └── ui/                   前端应用共用的组件包
├── libs/                     跨组件复用的库或规则
│   └── pricing/              订单和报表共用的计价规则
├── contracts/                按提供方或业务域组织
│   └── orders/               HTTP 接口与订单事件的定义
├── deploy/                   整个系统的编排和部署
├── tools/                    跨组件开发脚本和生成工具
├── tests/                    跨组件集成和端到端测试
└── templates/                团队维护的组件和模块模板
```

### 什么时候放在组件内

- 订单处理函数、数据库迁移和单元测试随订单服务维护。随 API 进程启动的任务放在该组件内。独立启动的报表任务放在 `apps/reports/`，与 `apps/orders/` 并列。
- 一份接口只维护一处定义。多个组件共同消费的协议可以放进 `contracts/<提供方>/`，也可以保留在已有的提供方仓库，由调用方链接原文件。Proto、OpenAPI、AsyncAPI 和 JSON Schema 按需选择。
- 只有一个组件使用的库先放在组件内部。多个组件需要导入同一份代码时，按现有语言工具链提取共享包。跨语言复用还可以共享规则数据，各语言自行选择实现。
- 根目录可以有工作区配置和统一任务入口。组件保留自己的依赖、测试和启动方式。单服务项目可以只保留用得上的目录。

### 共享包放在哪里

`packages/` 和 `libs/` 是可裁剪的布局示例。团队可以保留其中一个，也可以在已有源码树中组织公共包。服务使用本语言的导入机制，包的源文件在仓库中只维护一份。

| 仓库已有的边界 | 一个可行的组织方式 |
| --- | --- |
| 多个 Go 服务位于同一个 `backend/` 模块中 | 两个入口 `backend/cmd/orders/` 和 `backend/cmd/billing/` 都能导入 `backend/internal/money/`，共用 `backend/go.mod` |
| Go 服务各有自己的模块 | 共享库可以独立建模块，用现有工作区联调或按版本引入 |
| 前端已有 JavaScript 工作区 | 组件库位于工作区已覆盖的目录，例如 `packages/ui/`，使用方按包名声明依赖 |
| Python 服务分别部署 | 共用一个有 `pyproject.toml` 的发行包，各服务在自己的虚拟环境中安装 |

这些组织方式可以共存。模板的语言查找目录只用于发现模板，生成路径由调用方选择。

## 从代码找到边界

[Todo](../examples/todo/) 和 [Wiki](../examples/wiki/) 是两个独立项目。各项目的 `apps/api/` 管理 Go 模块和 SQL，`apps/web/` 管理网页和 npm 依赖。Wiki 还在 `apps/embedding/` 中维护可选的图文向量服务。

- [Todo 的事件订阅模板](../examples/todo/templates/languages/go/modules/created-subscriber/)调用[任务服务内的订阅接口](../examples/todo/apps/api/internal/domain/workers.go)。该接口和任务队列都在 Go 模块内复用。
- [Wiki 网页](../examples/wiki/apps/web/)通过[服务契约](../examples/wiki/contracts/api/)调用 [API](../examples/wiki/apps/api/)。API 决定访问权限、检索范围和索引更新时机。
- [向量服务](../examples/wiki/apps/embedding/)独立加载模型。API 通过 [HTTP 客户端](../examples/wiki/apps/api/internal/domain/embedding_effect.go)请求图文向量。未配置推理端点时，全文检索和图片相似度仍可使用。

[模板查找与增量添加](development-workflow-plan.md)介绍了如何指定组件类型和目标目录。
