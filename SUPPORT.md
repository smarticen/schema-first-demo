# 获取帮助

- 找不到 `sf` 时，在仓库根目录运行 `go install ./cmd/sf`，确认 Go 的二进制目录在 PATH 中。
- 模板未命中时，从项目根目录运行 `sf template list --kind app --lang <语言>` 或 `sf template list --kind module --lang <语言>`，按[模板格式](docs/development-workflow-plan.md)检查目录和名称。
- 应用工具与启动方式见 [Todo](examples/todo/README.md) 和 [Wiki](examples/wiki/README.md)。两者默认使用同一组端口。
- 反馈问题请提供提交号、工作目录、命令、最小输入和脱敏后的结果。敏感信息按[安全政策](SECURITY.md)处理。
