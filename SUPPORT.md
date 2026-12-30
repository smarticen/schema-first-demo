# 获取帮助

先查看 [快速体验](README.md#快速体验)、[使用指南](docs/guide.md) 和对应的 [Todo](examples/todo/README.md) 或 [Wiki](examples/wiki/README.md) 文档。

| 现象 | 先检查 |
| --- | --- |
| 找不到 `sf` | 在根目录运行 `task install`，确认 `go env GOBIN` 或默认的 GOPATH/bin 已加入 PATH |
| 生成工具缺失 | 运行 `sf doctor` 和 `sf tools install`，已存在的工具需自行核对版本 |
| macOS 构建提示缺少标准 C 头文件 | 检查 `xcode-select -p` 和 `xcrun --show-sdk-path`，确认本机开发工具与 SDK 可用 |
| 8000 或 9000 端口被占用 | 先停止另一个正在运行的示例 |
| 直接打开文档 HTML 没有样式 | 用示例里的文档服务预览，参阅[文档构建](docs/guide.md#可选的独立文档服务) |
| Wiki 无法实时同步 | 确认已登录同一空间，代理允许 `/live/` 下标准 y-websocket 连接升级，透传 Host、Origin 和登录 Cookie，再检查成员角色和 DocumentStatus 响应 |

仍无法解决时，请在 [Issues](https://github.com/smarticen/schema-first-demo/issues) 搜索相同症状，再提供最小复现、版本和脱敏日志。安全相关问题请参阅 [SECURITY.md](SECURITY.md)。
