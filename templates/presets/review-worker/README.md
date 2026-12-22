# 用 Proto 建模审批工作负载

需要 Go 1.26、Node 22+、npm 和 Git。首次安装需访问 npm 和 Go 模块代理。

```sh
npm ci --ignore-scripts
sf verify
# 独立项目也可脱离 sf 运行
npm run lint && npm run generate && npm test
```

编辑 [review.proto](schema/review/v1/review.proto) 的 `ReviewEvent`。选项 [xstate.v1.xstate](schema/xstate/v1/options.proto) 指定 XState v5。Buf 生成 Go、TS 事件类型，`cmd/xstate` 读取同一份已编译的消息描述符，输出原生 `gen/ts/workloads.ts` 和 `gen/workloads.md`。后者包含 Mermaid 状态图、步骤图和绑定表。`cmd/docs` 输出字段表。只在 `business.ts` 写回调算法。

| 选项 | 生成结果 | 范围 |
|---|---|---|
| machine | setup / createMachine / guard | 平面状态，单事件单目标，显式终态，守卫接收对应 oneof 的载荷 |
| workflow | fromPromise / invoke / onDone / assign | 顺序异步活动，字符串输入输出，失败沿 XState 错误通道传播 |
| actor | enqueueActions / spawnChild / sendTo / fromTransition | 每个非空字符串键一个子 Actor，独立数字状态，串行邮箱，父 Actor 停止时释放 |

例如仅把 `activities` 中两个名称交换，执行 `sf generate && npm run probe`，结果从 `checked:DEMO` 变为 `CHECKED: DEMO`。探针只提供输入并记录输出。`sf verify` 还会验证原有行为断言，若有意改变业务结果，请相应审核 `replay.ts` 的期望值。Buf 每次清理 `gen/go` 和 `gen/ts`，不要手改产物。

- 本模板固定一个 ReviewEvent 和一个 action oneof。事件名使用默认 lowerCamelCase（与 TS case 一致），键字段使用 Proto 字段名。只用简单回调名，不能嵌入表达式。新增消息分支要补齐 Actor 绑定。生成时检查引用，tsc 检查回调存在性与签名。
- 在独立仓库根目录运行 `sf lint --breaking` 比较工作区与 HEAD，已提交的 PR 用 `npm exec -- buf breaking --against .git#ref=<目标分支SHA>`（先替换占位符）。Buf 不保证业务语义兼容。提交 gen/ 后运行 `sf verify --check-drift`。
- 升级时一起审查 go.mod 的 protobuf 工具和库、npm 插件与运行库及两个锁文件。旧项目可在空目录执行 `sf template export review-worker <目录>` 对比模板，迁移业务回调后移除旧 machine.ts。此预设不支持 sf upgrade、add domain、scaffold 或 dev。
- 运行于单 Node 进程。未实现持久化、崩溃恢复、重试补偿、远程投递、背压或空闲子 Actor 回收。不要直接承载无限增长的 ID 集合。Go 负责产生事件，TS 执行工作负载。
