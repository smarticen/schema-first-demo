import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { CalendarDays, Plus, RefreshCw } from "lucide-react";
import { Progress } from "radix-ui";
import { StrictMode, useState } from "react";
import { createRoot } from "react-dom/client";
import { Button } from "@/components/ui/button.js";
import { TaskField } from "./components/task-field.js";
import { TaskRow } from "./components/task-row.js";
import { failure, useSession } from "./session.js";
import { useTodos, type View } from "./use-todos.js";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: 1, staleTime: 15_000 },
    mutations: { retry: false },
  },
});
const dateFormat = new Intl.DateTimeFormat("zh-CN", { month: "long", day: "numeric", weekday: "long" });
const labels = { all: "全部", active: "待办", done: "已完成" };
const empty = { all: "暂无任务", active: "没有待办任务", done: "还没有完成的任务" };

function Header({ view, todos, list }: ReturnType<typeof useTodos>) {
  const total = todos.length;
  const completed = todos.filter((t) => t.completed).length;
  const progress = view === "all" && !list.hasNextPage;
  return (
    <header
      className="flex min-h-40 flex-col items-start justify-center gap-2 rounded-t-[inherit] bg-sky-paper
      bg-[url(/ridge.svg)] bg-size-[65%_auto] bg-right-bottom bg-no-repeat px-5 py-5
      @lg:min-h-48 @lg:bg-size-[69%_auto] @lg:px-11"
    >
      <time className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
        <CalendarDays aria-hidden className="size-4" />
        {dateFormat.format(new Date())}
      </time>
      <h1 className="text-[clamp(1.85rem,1.15rem+3cqi,2.65rem)] leading-tight font-bold tracking-wide">
        任务清单
      </h1>
      {total > 0 && (
        <div className="flex flex-col items-start gap-1 text-sm text-primary tabular-nums @lg:flex-row @lg:items-center @lg:gap-3">
          {progress && (
            <Progress.Root
              aria-label="完成进度"
              className="h-1.5 w-24 overflow-clip rounded-full bg-primary/15"
              value={completed}
              max={total}
            >
              <Progress.Indicator
                className="h-full rounded-full bg-primary"
                style={{ width: `${(100 * completed) / total}%` }}
              />
            </Progress.Root>
          )}
          {progress
            ? `已完成 ${completed} / ${total}`
            : `${(list.hasNextPage ? "已加载 " : "共 ") + total} 项`}
        </div>
      )}
    </header>
  );
}

function QuickAdd({ add, saving }: Pick<ReturnType<typeof useTodos>, "add" | "saving">) {
  const [error, setError] = useState("");
  return (
    <form
      id="create"
      method="post"
      aria-label="新任务"
      className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-3"
      onSubmit={async (event) => {
        event.preventDefault();
        const form = event.currentTarget;
        const field = form.elements.namedItem("title") as HTMLInputElement;
        const title = field.value.trim();
        setError("");
        try {
          await add(title);
          if (field.value.trim() === title) form.reset();
          field.focus();
        } catch (reason) {
          setError(failure(reason));
        }
      }}
    >
      <TaskField name="title" id="new-title" label="新任务" compact />
      <Button type="submit" className="min-h-14 px-4 @sm:px-5" disabled={saving}>
        <Plus aria-hidden className="hidden @sm:block" />
        添加
      </Button>
      <p role="alert" className="col-span-full text-sm text-destructive empty:hidden">
        {error}
      </p>
    </form>
  );
}

function TodoApp({ session }: { session: ReturnType<typeof useSession> }) {
  const tasks = useTodos(session.write);
  const { list, todos, view, setView, saving } = tasks;
  return (
    <main className="@container mx-auto max-w-3xl bg-card sm:rounded-[1.75rem] sm:shadow-[0_1rem_3.5rem_#1e383010]">
      <Header {...tasks} />
      <section className="px-5 py-7 @lg:px-11 @lg:py-8">
        <QuickAdd add={tasks.add} saving={saving} />
        <search className="mt-5 flex flex-wrap items-center border-b border-border">
          <fieldset id="filters" className="me-auto flex min-w-0 flex-wrap gap-3 @sm:gap-6">
            <legend className="sr-only">筛选任务</legend>
            {(Object.keys(labels) as View[]).map((key) => (
              <label
                key={key}
                htmlFor={key}
                className="grid min-h-14 min-w-12 cursor-pointer place-items-center
                border-b-3 border-transparent px-1 text-muted-foreground has-checked:border-current
                has-checked:font-semibold has-checked:text-primary has-focus-visible:outline-3 has-focus-visible:outline-ring"
              >
                <input
                  type="radio"
                  className="sr-only"
                  id={key}
                  name="view"
                  value={key}
                  checked={key === view}
                  onChange={() => setView(key)}
                />
                {labels[key]}
              </label>
            ))}
          </fieldset>
          {session.signedIn && (
            <Button variant="ghost" onClick={session.signOut}>
              退出
            </Button>
          )}
          <Button
            variant="ghost"
            size="icon"
            id="refresh"
            aria-label="刷新清单"
            disabled={list.isFetching || saving}
            onClick={() => void list.refetch()}
          >
            <RefreshCw aria-hidden className={list.isFetching ? "motion-safe:animate-spin" : ""} />
          </Button>
        </search>
        <p role="alert" className="mt-3 text-sm text-destructive empty:hidden">
          {list.error && failure(list.error)}
        </p>
        <p role="status" className="sr-only">
          {tasks.status}
        </p>
        <ul
          id="todos"
          // biome-ignore lint/a11y/noRedundantRoles: Tailwind removes list semantics in Safari.
          role="list"
          aria-label="任务"
          aria-busy={list.isFetching || saving}
          className="divide-y divide-border"
        >
          {todos.map((todo) => (
            <TaskRow key={todo.id} todo={todo} save={tasks.save} discard={tasks.discard} saving={saving} />
          ))}
        </ul>
        {list.hasNextPage && (
          <Button
            variant="ghost"
            id="more"
            className="mx-auto mt-4 flex"
            disabled={list.isFetching || saving}
            onClick={() => void list.fetchNextPage()}
          >
            加载更多
          </Button>
        )}
        {list.isSuccess && todos.length === 0 && (
          <div id="empty" className="grid justify-items-center gap-4 pt-12 pb-10 text-muted-foreground">
            <img src="/plane.svg" width="128" height="88" alt="" />
            <p>{empty[view]}</p>
          </div>
        )}
      </section>
    </main>
  );
}

function App() {
  const session = useSession();
  return (
    <TransportProvider transport={session.transport}>
      <TodoApp session={session} />
      {session.prompt}
    </TransportProvider>
  );
}

const root = document.getElementById("root");
if (!root) throw new Error("missing root");
createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
);
