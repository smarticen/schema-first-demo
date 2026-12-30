# Schema-First · sf

`sf` 是用 Protobuf 建模、用标准 `protoc` 插件生成代码的开发脚手架。应用定义资源、关系、服务和策略。插件生成 Go 或 TypeScript 服务、类型安全的客户端，以及带导航、路由和权限检查的 [React 资源应用](docs/buf.md#导航路由和权限)。应用维护业务逻辑、专用交互和样式。

在 Proto 中[声明角色和继承](docs/buf.md#角色授权)后，插件同时生成 Go 的 Casbin 策略和 TypeScript 的 CASL 规则。应用只需绑定当前用户、角色和作用域。

还可以为 Cell [声明状态与事件](docs/architecture-v2-design.md#行为契约)，在应用测试中核对真实请求、状态变化和持久化结果。

## 快速体验

准备 Go、[Task](https://taskfile.dev/)、`protoc`、Node.js 和 npm。[版本要求](docs/ecosystem.md#版本基线)见工具清单。

在仓库根目录安装生成工具，然后选择一个示例启动。

```sh
export PATH="$(go env GOPATH)/bin:$PATH"
go run ./cmd/sf tools install
```

| 应用 | 从哪里看模型 | 如何启动 |
| --- | --- | --- |
| [Todo](examples/todo/README.md) | [任务服务与审计事件](examples/todo/proto/api/todo/v1/todo.proto) | `task --dir examples/todo dev` |
| [Wiki](examples/wiki/README.md) | [多域服务](examples/wiki/proto/api/)和[业务绑定](examples/wiki/schema/bindings/app.yaml) | `task --dir examples/wiki dev` |

两个应用都使用 Go 服务，默认使用本地 SQLite。Wiki 也可以[选用 PostgreSQL](examples/wiki/README.md#选择数据库)保存全部业务数据。默认地址为 [127.0.0.1:8000](http://127.0.0.1:8000/)。一次启动一个，按 Ctrl+C 停止。Todo 可以直接添加任务，Wiki 首次注册后会打开自然观察手册。

两个示例都在 `proto/` 定义协议，在 `schema/` 维护 SQL 和绑定。应用入口在 `src/cmd/server/main.go`，业务和测试在 `src/`，页面在 `src/web/`。开发库默认在各应用的 `data/<应用名>.db`。

在仓库根目录执行以下命令。两个示例都使用 `fullstack` 目标，自动安装前端依赖，调用 [Buf 和独立插件](docs/buf.md#从源码重建-todo-和-wiki)重建 Go 模块和 TypeScript SDK，再检查类型并用 Vite 构建页面。两个前端都使用 React、严格 TypeScript、Tailwind CSS 和 Radix UI，直接通过生成的 Connect-Query 方法调用服务。

```sh
task --dir examples/todo generate
task --dir examples/wiki generate
```

`src/go.mod` 引用 `out/<应用名>/` 下的 Go 模块。前端通过 `@gen/pages/App` 启动应用，按需用 `@gen/sdk` 和 `@gen/pages/<资源名>` 扩展[资源页面](docs/buf.md#资源页面)。在各应用目录执行 `task build` 可将 `src/web/dist/` 嵌入服务并编译到 `bin/`。请在 `src/` 修改代码，禁止手改 `out/`。

## 应用开发与交付

在应用目录定义契约和数据结构，运行 `task generate` 生成服务与客户端，再编写业务逻辑和测试。只改页面或业务逻辑时可以直接使用 `task dev` 和相关测试。

在仓库根目录运行 `task verify:all`，脚手架与示例并行检查，共用十分钟上限。只检查两个示例用 `task verify`，单个应用用 `task --dir examples/wiki verify` 或 `task --dir examples/todo verify`。工具与范围见[本地检查](CONTRIBUTING.md#本地检查)。

`task verify:ci` 在 CI 中为每个示例执行一次完整生成、严格质量检查、应用测试和编译。数据库实例回放与全浏览器回归有独立入口。

## 开发自己的应用

- 在 `proto/api/` 中定义服务和消息。需要自动生成 CRUD 时，在 `proto/model/` 中声明资源和关联。
- 用 [Buf 和独立插件](docs/buf.md) 生成代码。应用可以在同一份 Buf 计划中添加自己的插件。
- 也可以用 [CLI](docs/guide.md) 管理空白项目、生成、迁移和本地开发。目标可选 `go`、`fullstack` 或 `typescript`。

[框架边界](docs/architecture.md) · [建模协议](proto/sf/arch/v2/arch.proto) · [插件实现](internal/plugin/) · [维护说明](docs/HANDOFF.md) · [贡献指南](CONTRIBUTING.md)
