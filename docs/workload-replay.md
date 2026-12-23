# 一份 Proto，三次单变量实验

基线 `e372ec11d3d0c33d98e28ace69af112e601b4369`，工作负载代码 [d5a80d6](https://github.com/smarticen/schema-first-demo/commit/d5a80d660651880292e0d677cabe853caeab8214)。在 Linux 云工作区运行，未使用远程 CI、消息代理或集群。

在仓库根目录运行 `task verify:worker` 或 `bash scripts/replay-worker.sh`。脚本从零构建 sf，创建独立项目并锁定安装。每轮都从同一份 [review.proto](../templates/modules/review-contract/schema/review/v1/review.proto) 出发，只修改一个选项，执行 `sf lint --breaking`、`sf generate` 和 `npm run probe`。检查生成的 TS 与 Markdown 差异，并用 Git 核对业务函数和探针没有变化。

| 单次编辑 | 编辑前 | 编辑后 |
|---|---|---|
| 将 approve 的目标改为 rejected | approved | rejected |
| 交换 normalize 和 stamp | checked:DEMO | CHECKED: DEMO |
| approve 从 double 改绑到 clear | A 为 1、2、3，B 为 1 | A 为 1、0、1，B 为 1 |

[探针](../templates/presets/review-worker/probe.ts) 在真实 XState 5.33.5 上运行。工作流接收带空格的 `" demo "`，等待两个 Promise 完成。Actor 输入顺序是 A 提交、B 提交、A 批准、A 再提交，记录 A 子 Actor 的快照，断言 A 复用同一个实例且 B 的状态不变。该实验验证串行派发与隔离，未测吞吐、重启恢复或跨节点投递。

这些结构变更均可通过 Buf 的线协议兼容检查，行为却会改变。发布时还需评审生成差异和回放断言。脚本另测无效引用、字段改号、暂存和未跟踪文件、恢复后的零漂移，以及 Go 发送、TS 解码新增的 trace_id。

## 生成产物快照

下面两份内容直接摘自这次回放中初始独立项目的生成目录。请改 Proto 后重新生成，无需维护本页中的副本。

## ReviewEvent · XState v5

Generated from the Protobuf message option. Arrows show declared behavior, not test results.

### State machine

```mermaid
stateDiagram-v2
  [*] --> draft
  draft --> pending : submit
  pending --> approved : approve
  pending --> rejected : reject (hasReason)
  approved --> [*]
  rejected --> [*]
```

### Workflow

```mermaid
flowchart LR
  step0([Input])
  step0 --> step1[normalize]
  step1 --> step2[stamp]
  step2 --> result([Output])
```

### Child actor per `review_id`

| Action | Callback |
|---|---|
| submit | increment |
| approve | double |
| reject | clear |

<details>
<summary>查看 gen/ts/workloads.ts</summary>

```ts
// Generated from ReviewEvent (xstate.v1.xstate). DO NOT EDIT.
import { assign, enqueueActions, fromPromise, fromTransition, setup } from "xstate";
import type { ReviewEvent } from "./review/v1/review_pb.js";
import * as hooks from "../../business.js";

type Action = Exclude<ReviewEvent["action"], { case: undefined }>;
type Event = { [K in Action["case"]]: {
  type: K;
  payload: Extract<Action, { case: K }>["value"];
}}[Action["case"]];

export function toEvent({ action }: ReviewEvent): Event {
  switch (action.case) {
    case "submit": return { type: action.case, payload: action.value };
    case "approve": return { type: action.case, payload: action.value };
    case "reject": return { type: action.case, payload: action.value };
    case undefined: throw new Error("missing or unknown review action");
    default: return action satisfies never;
  }
}

export const review = setup({
  types: { events: {} as Event },
}).createMachine({
  initial: "draft",
  states: {
    draft: { on: {
      submit: { target: "pending" },
    } },
    pending: { on: {
      approve: { target: "approved" },
      reject: { target: "rejected", guard: ({ event }) => hooks.hasReason(event.payload) },
    } },
    approved: { type: "final" },
    rejected: { type: "final" },
  },
});

// Each invoke receives the preceding activity's output.
export const workflow = setup({
  actors: {
    activity0: fromPromise<string, string>(({ input }) => hooks.normalize(input)),
    activity1: fromPromise<string, string>(({ input }) => hooks.stamp(input)),
  },
  types: {} as { input: string; context: { value: string }; output: string },
}).createMachine({
  context: ({ input }) => ({ value: input }),
  output: ({ context }) => context.value,
  initial: "step0",
  states: {
    step0: {
      invoke: {
        src: "activity0",
        input: ({ context }) => context.value,
        onDone: {
          target: "step1",
          actions: assign({ value: ({ event }) => event.output }),
        },
      },
    },
    step1: {
      invoke: {
        src: "activity1",
        input: ({ context }) => context.value,
        onDone: {
          target: "step2",
          actions: assign({ value: ({ event }) => event.output }),
        },
      },
    },
    step2: { type: "final" },
  },
});

const counter = fromTransition((count: number, event: Event): number => {
  switch (event.type) {
    case "submit": return hooks.increment(count, event.payload);
    case "approve": return hooks.double(count, event.payload);
    case "reject": return hooks.clear(count, event.payload);
  }
}, 0);

// XState owns the child registry, lifetimes and mailboxes.
export const inbox = setup({
  types: { events: {} as { type: "deliver"; message: ReviewEvent } },
  actors: { counter },
}).createMachine({
  on: {
    deliver: {
      actions: enqueueActions(({ self, event, enqueue }) => {
        const key = event.message.reviewId;
        if (!key) throw new Error("empty actor key");
        const id = "review:" + key;
        const action = toEvent(event.message);
        if (!self.getSnapshot().children[id]) enqueue.spawnChild("counter", { id });
        enqueue.sendTo(id, action);
      }),
    },
  },
});
```

</details>

## 本地终端记录

`task verify:worker` 退出码 0。脚本内预期失败的检查只打印首条匹配信息。Go 测试报告中的 no test files 表示编译包，断言在 Node 程序和 Bash 脚本内执行。

<details>
<summary>展开完整回放，包括各次 Proto、生成 TS 与 Mermaid 的 diff</summary>

```text
task: [verify:worker] bash scripts/replay-worker.sh
Source d5a80d660651880292e0d677cabe853caeab8214
go version go1.26.12 linux/amd64
v24.22.3
11.19.1
[review] Created review-worker at /tmp/tmp.qidCHwKlIK/review. Run npm ci and sf verify there.

added 13 packages in 5s

> lint
> buf lint


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs


> test
> go test ./... && tsc && go run ./cmd/emit && node dist/replay.js

?   	example.org/audit/cmd/docs	[no test files]
?   	example.org/audit/cmd/emit	[no test files]
?   	example.org/audit/cmd/xstate	[no test files]
?   	example.org/audit/gen/go/review/v1	[no test files]
?   	example.org/audit/gen/go/xstate/v1	[no test files]
Go -> protobuf -> TS/XState R-42: draft -> pending -> approved
Go -> protobuf -> TS/XState R-42: draft -> pending -> rejected
machine approved
workflow checked:DEMO
actors A=1,2,3 B=1

> lint
> buf lint


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs


[review] Checking zero drift on gen/...

> test
> go test ./... && tsc && go run ./cmd/emit && node dist/replay.js

?   	example.org/audit/cmd/docs	[no test files]
?   	example.org/audit/cmd/emit	[no test files]
?   	example.org/audit/cmd/xstate	[no test files]
?   	example.org/audit/gen/go/review/v1	[no test files]
?   	example.org/audit/gen/go/xstate/v1	[no test files]
Go -> protobuf -> TS/XState R-42: draft -> pending -> approved
Go -> protobuf -> TS/XState R-42: draft -> pending -> rejected
machine approved
workflow checked:DEMO
actors A=1,2,3 B=1
?? gen/extra.md
A  gen/extra.md
schema/review/v1/review.proto:8:1:Previously present field "1" with name "review_id" on message "ReviewEvent" was deleted.
=== transition ===
diff --git a/schema/review/v1/review.proto b/schema/review/v1/review.proto
index 60a39bb..3684e3f 100644
--- a/schema/review/v1/review.proto
+++ b/schema/review/v1/review.proto
@@ -15 +15 @@ message ReviewEvent {
-        on: { event: "approve" target: "approved" }
+        on: { event: "approve" target: "rejected" }

> lint
> buf lint


> breaking
> buf breaking --against .git#ref=HEAD


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs

diff --git a/gen/ts/workloads.ts b/gen/ts/workloads.ts
index 5000d3e..549fba3 100644
--- a/gen/ts/workloads.ts
+++ b/gen/ts/workloads.ts
@@ -31 +31 @@ export const review = setup({
-      approve: { target: "approved" },
+      approve: { target: "rejected" },
diff --git a/gen/workloads.md b/gen/workloads.md
index 9811401..76ad367 100644
--- a/gen/workloads.md
+++ b/gen/workloads.md
@@ -11 +11 @@ stateDiagram-v2
-  pending --> approved : approve
+  pending --> rejected : approve

> probe
> tsc && go run ./cmd/emit && node dist/probe.js

machine rejected
workflow checked:DEMO
actors A=1,2,3 B=1
=== steps ===
diff --git a/schema/review/v1/review.proto b/schema/review/v1/review.proto
index 60a39bb..2d9745e 100644
--- a/schema/review/v1/review.proto
+++ b/schema/review/v1/review.proto
@@ -21 +21 @@ message ReviewEvent {
-    workflow: { activities: ["normalize", "stamp"] }
+    workflow: { activities: ["stamp", "normalize"] }

> lint
> buf lint


> breaking
> buf breaking --against .git#ref=HEAD


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs

diff --git a/gen/ts/workloads.ts b/gen/ts/workloads.ts
index 5000d3e..776d740 100644
--- a/gen/ts/workloads.ts
+++ b/gen/ts/workloads.ts
@@ -42,2 +42,2 @@ export const workflow = setup({
-    activity0: fromPromise<string, string>(({ input }) => hooks.normalize(input)),
-    activity1: fromPromise<string, string>(({ input }) => hooks.stamp(input)),
+    activity0: fromPromise<string, string>(({ input }) => hooks.stamp(input)),
+    activity1: fromPromise<string, string>(({ input }) => hooks.normalize(input)),
diff --git a/gen/workloads.md b/gen/workloads.md
index 9811401..4108669 100644
--- a/gen/workloads.md
+++ b/gen/workloads.md
@@ -22,2 +22,2 @@ flowchart LR
-  step0 --> step1[normalize]
-  step1 --> step2[stamp]
+  step0 --> step1[stamp]
+  step1 --> step2[normalize]

> probe
> tsc && go run ./cmd/emit && node dist/probe.js

machine approved
workflow CHECKED: DEMO
actors A=1,2,3 B=1
=== binding ===
diff --git a/schema/review/v1/review.proto b/schema/review/v1/review.proto
index 60a39bb..96cd3c1 100644
--- a/schema/review/v1/review.proto
+++ b/schema/review/v1/review.proto
@@ -25 +25 @@ message ReviewEvent {
-      handlers: { event: "approve" callback: "double" }
+      handlers: { event: "approve" callback: "clear" }

> lint
> buf lint


> breaking
> buf breaking --against .git#ref=HEAD


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs

diff --git a/gen/ts/workloads.ts b/gen/ts/workloads.ts
index 5000d3e..2c7c48b 100644
--- a/gen/ts/workloads.ts
+++ b/gen/ts/workloads.ts
@@ -78 +78 @@ const counter = fromTransition((count: number, event: Event): number => {
-    case "approve": return hooks.double(count, event.payload);
+    case "approve": return hooks.clear(count, event.payload);
diff --git a/gen/workloads.md b/gen/workloads.md
index 9811401..4dc4c62 100644
--- a/gen/workloads.md
+++ b/gen/workloads.md
@@ -32 +32 @@ flowchart LR
-| approve | double |
+| approve | clear |

> probe
> tsc && go run ./cmd/emit && node dist/probe.js

machine approved
workflow checked:DEMO
actors A=1,0,1 B=1
2026/12/22 16:40:19 invalid transition draft / submit -> missing (guard "")
2026/12/22 16:40:25 invalid transition draft / missing -> pending (guard "")
2026/12/22 16:40:31 invalid actor key "missing": expected a singular string
2026/12/22 16:40:36 unknown, duplicate or invalid actor binding "submit" -> "bad.name"

> lint
> buf lint


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs


[review] Checking zero drift on gen/...

> test
> go test ./... && tsc && go run ./cmd/emit && node dist/replay.js

?   	example.org/audit/cmd/docs	[no test files]
?   	example.org/audit/cmd/emit	[no test files]
?   	example.org/audit/cmd/xstate	[no test files]
?   	example.org/audit/gen/go/review/v1	[no test files]
?   	example.org/audit/gen/go/xstate/v1	[no test files]
Go -> protobuf -> TS/XState R-42: draft -> pending -> approved
Go -> protobuf -> TS/XState R-42: draft -> pending -> rejected
machine approved
workflow checked:DEMO
actors A=1,2,3 B=1
PASS: schema-only transition, steps and binding; restored clean baseline

> lint
> buf lint


> breaking
> buf breaking --against .git#ref=HEAD


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs

	TraceId  string                 `protobuf:"bytes,5,opt,name=trace_id,json=traceId,proto3" json:"trace_id,omitempty"`
func (x *ReviewEvent) GetTraceId() string {
		return x.TraceId
  traceId: string;
| review.v1.ReviewEvent | trace_id | 5 | string |  |
Error: generated files drifted (run `sf generate` and commit):

> lint
> buf lint


> generate
> buf generate && go run ./cmd/xstate && go run ./cmd/docs


[review] Checking zero drift on gen/...

> test
> go test ./... && tsc && go run ./cmd/emit && node dist/replay.js

?   	example.org/audit/cmd/docs	[no test files]
?   	example.org/audit/cmd/emit	[no test files]
?   	example.org/audit/cmd/xstate	[no test files]
?   	example.org/audit/gen/go/review/v1	[no test files]
?   	example.org/audit/gen/go/xstate/v1	[no test files]
Go -> protobuf -> TS/XState R-42: draft -> pending -> approved
Go -> protobuf -> TS/XState R-42: draft -> pending -> rejected
machine approved
workflow checked:DEMO
actors A=1,2,3 B=1
PASS: trace_id=trace-42, Go -> TS, clean regeneration
```

</details>

另在独立目录把 guard 从 hasReason 改为 missingGuard，再运行 `sf verify`。名称合法，生成通过，TypeScript 编译按预期拒绝未实现的函数。

```text
gen/ts/workloads.ts(32,65): error TS2339: Property 'missingGuard' does not exist on type 'typeof import("/workspace/bad-hook/business", { with: { "resolution-mode": "import" } })'.
```
