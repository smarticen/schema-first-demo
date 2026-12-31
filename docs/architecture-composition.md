# 从业务约束选择范式

先问三个问题。哪些操作可以独立读？谁有权改变状态？调用失败时，哪些结果已经对外生效？以履约为例，库存、运费、到达时间可以分别读，确认发货要检查当前状态，扣库存还要处理并发写和重复提交。这三件事可以共用消息类型，各自采用不同的执行方式。

## 按边界选择实现

| 关注点 | 模块中需要明确的事 | 组合位置 |
| --- | --- | --- |
| 服务与模块 | 服务的职责、调用入口和外部依赖 | [API 应用模板](../templates/apps/api/)与[模块模板](../templates/modules/)，链接实际契约 |
| Effect、调用链、并行查询 | 需要的操作、错误和取消语义 | `effect` 与 `composition`，由应用注入函数或 SDK |
| Actor、分片、监督 | 谁拥有状态、队列满时怎么办、失败后谁恢复 | `actor` 或项目的消息库，分片和恢复按实际部署配置 |
| FSM、命令、交付守卫 | 允许的事件、写入条件及失败处理 | `fsm` 计算下一步，调用方控制权限、重试和并发 |
| Pipeline、批次局部性 | 阶段、容量、交接和取消 | `pipeline` 或语言自己的流处理库 |
| SQL、事务与事件 | 查询、提交和对外通知的边界 | `transaction`、已有查询生成器、数据库驱动和事件工具 |
| 页面、策略、身份和部署 | 已公开的能力、鉴权入口与运行环境 | 应用现有框架和部署清单，只在重复出现时提取模板 |

例如，应用先调用 `composition` 读库存和运费，再由 `fsm` 判断发货条件，最后在数据库事务内按版本写入。每一步都可以替换成公司已有的包。涉及远端调用时，由调用方明确哪些操作允许重试，哪些结果已经提交。

```sh
sf add module composition apps/fulfillment/quotes --lang typescript
sf add module fsm apps/fulfillment/state --lang typescript
sf add module transaction apps/fulfillment/write --lang typescript
```

这些命令分别创建模块初稿。应用自己编写连接它们的业务函数。详见[不同语言的实现](development-workflow-plan.md#选择范式)。
