# audit

按接收顺序处理任务创建事件。

在应用的 `RegisterWorkers` 中调用 `audit.Register(rt, app.events, handle)`。处理函数接收上下文和 `*TodoCreatedEvent`。需要从 1 开始的订阅内序号时使用 `RegisterOrdered`，在两个参数之间接收 `uint64`。

每个订阅单独排队。发布成功表示已入队，正常停机时等待处理完成。处理函数须响应取消，日志中不应包含任务标题。进程退出后内存队列和序号会丢失，需要可靠交付时在写入事务里另存待发送记录。

在本包运行 `go test -count=1 .` 检查顺序、事件副本隔离和停机后的行为。业务副作用由注册方单独测试。
