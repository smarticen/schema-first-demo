# 参与开发

修改 CLI 时，从 [internal/cli](internal/cli/) 和 [internal/scaffold](internal/scaffold/) 开始。应用类型由 `templates/apps/<模板>/` 定义，模块范式由 `templates/modules/<模板>/` 定义。语言实现放在 `templates/languages/<语言>/` 下的对应目录。新增应用类型、范式或语言时，只需提交模板、使用说明和相应的测试，无需增加 CLI 子命令。业务特有的做法先留在应用中。

## 工具

工具版本见 [mise.toml](mise.toml)。根模块只需 Go，任务入口使用 Task。两个应用还使用 Node.js、npm、Buf、sqlc 和 Atlas。将 Go 的二进制目录加入 PATH。在任一应用目录运行 `task tools` 安装两个应用共用的 Go 插件和 Wire。Wiki 的浏览器测试需要 Playwright Chromium。

## 本地检查

推送或创建 PR 前在仓库根目录执行完整流程。检查后再修改代码，需要重新执行。

```sh
task verify:all
go test -race ./...
cd examples/wiki
go -C apps/api test -race -timeout 30m ./tests/integration -run TestLiveDocument
(cd apps/web && npx --no-install playwright install chromium)
task test:browser
```

检查工作区，确保生成文件与输入一致，所有新增的源码、模板、绑定和锁文件都纳入提交。排除数据库、服务二进制、构建缓存和本地凭证。记录实际执行的命令和结果。任何失败、跳过、超时或缺项都需在推送前解决。

模板改动需说明输入、输出、首次创建和再次添加文件时的行为。变更服务接口时，同步更新相应应用的边界说明和调用方。安全问题请参阅[安全政策](SECURITY.md)。
