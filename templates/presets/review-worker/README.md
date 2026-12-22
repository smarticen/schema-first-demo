# 审批事件与单个 XState actor

在独立目录运行，使用 Go 1.26、Node 22+ 和 npm。首次安装需要访问 npm 与 Go 模块代理。

```sh
npm ci --ignore-scripts
sf verify
# 或完全脱离 sf
npm run lint && npm run generate && npm test
```

- 在 `schema/review/v1/review.proto` 定义事件，`action` 采用 oneof。Buf 调用本地 Go 与 ES 插件，`cmd/docs` 读取同一文件的 Go descriptor 输出顶层消息字段表。不要手改 `gen/go`、`gen/ts`，Buf 每次清理这两个目录。提交整个 `gen/`。
- 在 `machine.ts` 维护 XState 的状态、转换和业务守卫。事件类型从生成的 oneof 推导，新增分支时 TypeScript 会要求补齐转换。无 action 时抛错，提前批准和空理由驳回不改变状态。
- `cmd/emit` 生成 Go 二进制事件到 `dist/`。运行 `npm test` 会编译双方，在 `replay.ts` 读取文件，校验 ID、中文理由、非法输入和两个终态。测试只模拟单条审批流。业务接入需自行按 review_id 分流，并决定持久化、重试与幂等策略。
- 以独立 Git 仓库根目录为工作目录，改契约后先运行 `sf lint --breaking` 比较工作区与 HEAD，再运行 `sf generate` 和 `sf verify`。提交后用 `sf verify --check-drift` 检查重新生成的结果。已提交的 PR 比较基线时请把 `npm run breaking` 对应的 Buf 命令中的 HEAD 换为已拉取的目标分支 SHA。
- 升级时一起更新 Go protobuf 模块和工具、npm 中 protobuf 与 protoc-gen-es 的版本，更新并审查 go.sum 与 package-lock.json，然后重复上述验证。使用 `sf template export review-worker <新目录>` 对比新版模板。此预设不使用 sf upgrade、add domain、scaffold、dev、HTTP、数据库、门户或部署目标，也没有消息队列或持久化工作流。
