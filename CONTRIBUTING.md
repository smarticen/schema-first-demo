# 参与开发

修改 CLI 时，从 [internal/cli](internal/cli/) 和 [internal/scaffold](internal/scaffold/) 开始。应用类型由 `templates/apps/<模板>/` 定义，模块范式由 `templates/modules/<模板>/` 定义。语言实现放在 `templates/languages/<语言>/` 下的对应目录。新增应用类型、范式或语言时，只需提交模板、使用说明和相应的测试，无需增加 CLI 子命令。业务特有的做法先留在应用中。

## 工具

工具版本见 [mise.toml](mise.toml)。根模块只需 Go，任务入口使用 Task。验证新建应用时需将 `python`、`node` 和 `tsc` 加入 PATH。示例还用到 npm、Buf、sqlc 和 Atlas。将 Go 的二进制目录加入 PATH。在任一应用目录运行 `task tools` 安装两个应用共用的 Go 插件和 Wire。Wiki 的浏览器测试需要 Playwright Chromium。

## 开发时选择检查

| 改动 | 从仓库根运行 | 检查范围 |
| --- | --- | --- |
| CLI 和通用模板 | `task check` | Go vet、CLI 测试、实际创建的 Go 应用和模块 |
| 内置应用 | `task check:starters` | 新项目中五种语言与应用组合各自的 `task check` |
| 应用提取的范式 | `task check:patterns` | 在临时副本中创建新实例，用 Atlas、sqlc 和 Go 验证新旧实例的行为 |
| 日常业务 | `task --dir examples/todo check` 或 `task --dir examples/wiki check` | 复用当前绑定，运行 Go 内部包、前端类型和行为检查 |
| 服务协议 | `task --dir examples/todo check:proto BASE=origin/main` | [Buf 兼容性](https://buf.build/docs/breaking/usage/)检查，比较本地可解析的 Git 提交，默认 HEAD |
| 迁移与查询 | `task --dir examples/wiki check:sql` | [Atlas 迁移校验](https://atlasgo.io/cli-reference#atlas-migrate-validate)及 [sqlc 编译](https://docs.sqlc.dev/en/latest/reference/cli.html)，无需修改开发库 |

需要定位失败时，用 `task --dir examples/wiki check:go -- ./internal/domain -run ResourceGuards -count=1 -v` 缩小范围。程序可通过 [Task 的任务清单](https://taskfile.dev/docs/reference/cli) `task --list --json --no-status` 和 [Go 测试事件](https://pkg.go.dev/cmd/go) `go test -json` 获取结构化结果。单独的检查不替代下列完整流程。

## 本地检查

推送或创建 PR 前在仓库根目录执行完整流程。检查后再修改代码，需要重新执行。

```sh
task verify:all
go test -race ./...
cd examples/wiki
go -C apps/api test -race -timeout 30m ./tests/integration -run 'TestLiveDocument|TestReadingList'
(cd apps/web && npx --no-install playwright install chromium)
task test:browser
```

检查工作区，确保生成文件与输入一致，所有新增的源码、模板、绑定和锁文件都纳入提交。排除数据库、服务二进制、构建缓存和本地凭证。记录实际执行的命令和结果。任何失败、跳过、超时或缺项都需在推送前解决。

Wiki 的文件预览测试需要 Poppler。原生图文检索测试需按[向量服务说明](examples/wiki/apps/embedding/README.md)启动本机服务，将 `WIKI_TEST_LITERT_URL` 设为对应的 `/v1/embeddings` 地址。检查有条件的用例时用 `go test -v -count=1` 查看具体结果。

模板改动需说明输入、输出、首次创建和再次添加文件时的行为。变更服务接口时，同步更新相应应用的边界说明和调用方。安全问题请参阅[安全政策](SECURITY.md)。
