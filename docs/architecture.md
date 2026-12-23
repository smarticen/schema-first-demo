# sf 可以建模哪些软件结构？

本轮新增能力见[执行覆盖图与实测](execution.md)。以下保留先前版本的 Commerce 审查基线。

以合并后的 `e372ec11d3d0c33d98e28ace69af112e601b4369` 为基线，对照 `d5a80d660651880292e0d677cabe853caeab8214`。左侧是一套可在单进程内运行的应用，中央是独立工作负载，右侧是横向能力。按场景选择，CLI 工具不必引入 Web，内部模块不必拆成微服务。

![软件建模覆盖图](coverage.svg)

这是人工核对仓库得到的**覆盖图**，不是生产拓扑或运行截图。[Graphviz 原图](coverage.dot)可用 `dot -Tsvg docs/coverage.dot -o docs/coverage.svg` 重绘。绿色仅表示表中指定的本地检查通过。独立模块生成的状态图、运行日志和负例见[回放](workload-replay.md)。

## 从输入追到运行边界

表中应用路径以 [examples/commerce](../examples/commerce) 为根。两条路径分别以 `task verify:all` 和 `task verify:worker` 验收。独立模块尚未连入 commerce 的总线。

| 领域 | 真实输入与生成路径 | 验收范围和缺口 |
|---|---|---|
| 客户端、UI、CLI | [Cobra 命令](../internal/cli/root.go) 驱动脚手架。Proto 经 ES、Connect Query 和 [sfts](../internal/plugin/sfts/gen.go) 生成 gen/ts，供 apps/web/src/App.tsx 使用 | sf 可运行，SDK 类型检查和 React 构建通过。页面交互与 CLI 命令仍手写，未测浏览器交互 |
| 同步服务、内部调用 | schema/proto/{user,order} 经 [sfgo](../internal/plugin/sfgo/gen.go) 和 Connect 插件生成 Usecase、内部客户端、适配器。OpenAPI 插件输出 gen/openapi/openapi.yaml | [后端测试](../examples/commerce/backend/server_test.go) 执行 REST、Connect 和进程内调用。注册依赖及 backend/internal/biz 的业务规则手写 |
| 异步事件 | [元数据](../proto/meta/v1/options.proto) 和方法注解生成发布接口与 gen/docs/specs/event-catalog.md | 端到端测试检查进程内总线主题。缺少外部订阅、投递保障和重放边界 |
| 状态机、工作流、Actor | [review.proto](../templates/modules/review-contract/schema/review/v1/review.proto) 经 Buf 与 [cmd/xstate](../templates/presets/review-worker/cmd/xstate) 生成 TS 和 Mermaid | Node 运行 XState v5，验证真实异步调用与按键创建的子 Actor。算法在 business.ts。无分布式调度、持久化或吞吐量承诺 |
| 数据 | [schema/db](../examples/commerce/schema/db) 中 SQL、查询及 sqlc.yaml 经 sqlc 生成 gen/go/db，Atlas 管理迁移，tbls 生成字典 | 实测 SQLite 和事务路径。没有验证 PostgreSQL 迁移、备份或回滚 |
| 配置、身份、可观测 | schema/proto/config 生成配置类型，gen/go/sf/runtime.go 注册 OTel，gen/docs/specs 提供权限、PII 和配置清单 | Demo 角色、幂等和缓存有测试。[服务入口](../examples/commerce/backend/cmd/server/main.go) 直接读环境变量。未验证 OIDC、配置加载一致性或追踪导出 |
| 架构、外部依赖 | [sfdocs](../internal/plugin/sfdocs/gen.go) 输出 gen/arch/generated.c4、proto-ir.json，结合 schema/arch/*.c4 生成 LikeC4，Astro 构建文档 | 可看内部依赖。缺少第三方提供方、凭据引用、超时降级的统一实例和集成测试 |
| 部署、交付 | sf.yaml 与 Schema IR 经 [deploygen](../internal/deploygen) 生成 Dockerfile、Compose、Kustomize 和部署说明 | [校验器](../internal/deploygen/validate.go) 检查结构。模板有 [CI 示例](../templates/modules/base/.github/workflows/ci.yml.tmpl)，仓库根目录没有对应的工作流。未构建镜像、部署或回滚 |

## 接下来优先补什么

1. **先让配置与启动一致。** 目前 AppConfig 中的超时字段与服务入口分开维护。优先用现有 Protobuf 类型和 Protovalidate 验证启动配置，测试无效值拒绝启动、合法值实际生效。敏感值只保存外部引用。
2. **有跨进程需求时再补可靠交付。** 复用现有事件 Proto，主题、订阅者和绑定交给 [AsyncAPI](https://www.asyncapi.com/docs/reference/specification/v3.0.0)，可用 [JetStream](https://docs.nats.io/nats-concepts/jetstream) 做首个适配。先测提交后中断、重投和消费去重，再决定事务发件箱与保留策略。
3. **上线前验证外部边界。** 沿用提供方的 OpenAPI 或 Proto 契约。接入真实身份提供方和 [OTel Collector](https://opentelemetry.io/docs/collector/)，用临时环境验证拒绝访问、依赖超时和追踪。再用现有 Compose 与 [Kustomize](https://kubernetes.io/docs/tasks/manage-kubernetes-objects/kustomization/) 校验镜像启动、健康检查和回滚。

这三项为后续建议。现有 SQL、LikeC4、部署 YAML 各自保留其领域契约，无需复制到 Proto。

## 为什么增加一层生成代码

复用已有 Buf 插件生成消息。[protoc-gen-go-temporal 的选项](https://github.com/cludden/protoc-gen-go-temporal/blob/main/proto/temporal/v1/temporal.proto) 描述工作流、活动、信号和运行参数，无法直接从活动声明推断本例步骤顺序。[Dapr Actors](https://docs.dapr.io/developing-applications/building-blocks/actors/actors-overview/) 适合需要分布式身份和生命周期管理的场景，本轮不引入额外服务。

因此在已有 review-worker 内使用一个私有 MessageOptions 扩展和构建期描述符投影。它将结构映射到 [XState invoke](https://stately.ai/docs/invoke)、[Actor 邮箱](https://stately.ai/docs/actors)和 [fromTransition](https://stately.ai/docs/transition-actors)。业务项目直接引用 XState。没有 sf 调度器、表达式解释器或新的网络协议。
