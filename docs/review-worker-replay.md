# Review worker 实测记录

在云端 Linux 工作区的干净提交 `d4c18f5782ad61de8b3c80f9955080334657bdaf` 上运行 `task verify:worker`，退出码 0。基线为 `d6a2ba87b2f1decb17b4774c4a9c984fac347c15`。这是本地 CLI 记录，没有运行远程 CI 或部署服务。

[脚本](../scripts/replay-worker.sh) 构建 sf 并新建独立项目。先测试原始审批事件，然后在临时仓库故意制造未跟踪和已暂存文件、变更已有字段号，确认命令失败。恢复后仅新增字段 `string trace_id = 5;`，检查 Go、TS 与字段表，再在发送和接收端使用新字段，提交到临时仓库并重新生成。下方的删除字段和漂移报错是预期的负例。Go 包的 no test files 表示编译成功，实际运行断言在 Node 回放程序中。

## 终端输出

```text
task: [verify:worker] bash scripts/replay-worker.sh
Source d4c18f5782ad61de8b3c80f9955080334657bdaf
go version go1.26.12 linux/amd64
v24.22.3
11.19.1
[review] Created review-worker at /tmp/tmp.i0MAXzzAG8/review. Run npm ci and sf verify there.

added 13 packages in 9s

> lint
> buf lint


> generate
> buf generate && go run ./cmd/docs


> test
> go test ./... && tsc && go run ./cmd/emit && node dist/replay.js

?   	example.org/audit/cmd/docs	[no test files]
?   	example.org/audit/cmd/emit	[no test files]
?   	example.org/audit/gen/go/review/v1	[no test files]
Go -> protobuf -> TS/XState R-42: draft -> pending -> approved
Go -> protobuf -> TS/XState R-42: draft -> pending -> rejected

> lint
> buf lint


> generate
> buf generate && go run ./cmd/docs


[review] Checking zero drift on gen/...

> test
> go test ./... && tsc && go run ./cmd/emit && node dist/replay.js

?   	example.org/audit/cmd/docs	[no test files]
?   	example.org/audit/cmd/emit	[no test files]
?   	example.org/audit/gen/go/review/v1	[no test files]
Go -> protobuf -> TS/XState R-42: draft -> pending -> approved
Go -> protobuf -> TS/XState R-42: draft -> pending -> rejected
?? gen/extra.md
A  gen/extra.md
schema/review/v1/review.proto:6:1:Previously present field "1" with name "review_id" on message "ReviewEvent" was deleted.

> lint
> buf lint


> breaking
> buf breaking --against .git#ref=HEAD


> generate
> buf generate && go run ./cmd/docs

	TraceId  string                 `protobuf:"bytes,5,opt,name=trace_id,json=traceId,proto3" json:"trace_id,omitempty"`
func (x *ReviewEvent) GetTraceId() string {
		return x.TraceId
  traceId: string;
| review.v1.ReviewEvent | trace_id | 5 | string |  |
Error: generated files drifted (run `sf generate` and commit):

> lint
> buf lint


> generate
> buf generate && go run ./cmd/docs


[review] Checking zero drift on gen/...

> test
> go test ./... && tsc && go run ./cmd/emit && node dist/replay.js

?   	example.org/audit/cmd/docs	[no test files]
?   	example.org/audit/cmd/emit	[no test files]
?   	example.org/audit/gen/go/review/v1	[no test files]
Go -> protobuf -> TS/XState R-42: draft -> pending -> approved
Go -> protobuf -> TS/XState R-42: draft -> pending -> rejected
PASS: trace_id=trace-42, Go -> TS, clean regeneration
```
