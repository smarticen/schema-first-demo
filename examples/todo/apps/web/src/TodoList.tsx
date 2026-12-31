import { useState } from "react";
import { Checkbox, Progress } from "radix-ui";
import {
  Check,
  Inbox,
  ListChecks,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
} from "lucide-react";
import type { PageRoute } from "@client/pages/App";
import { TodoSchema, type Todo } from "@client/todo/v1/todo_pb";
import {
  TodoList as Tasks,
  TodoDetail,
  TodoDelete,
  TodoForm,
  updateTodoInput,
  useTodoAccess,
  useTodoActions,
  useTodos,
} from "@client/pages/Todo";

const filters = [
  { label: "全部", completed: undefined, empty: "还没有任务" },
  { label: "待完成", completed: false, empty: "没有待完成的任务" },
  { label: "已完成", completed: true, empty: "还没有已完成的任务" },
] as const;

export function TodoList({ route }: { route: PageRoute }) {
  const { id, open } = route;
  const access = useTodoAccess();
  const [filter, setFilter] = useState<(typeof filters)[number]>(filters[0]);
  // Diff against the version the editor opened, even if the list refetches.
  const [editing, setEditing] = useState<Todo>();
  const {
    items: todos,
    error,
    isFetching,
    refetch,
  } = useTodos({
    pageSize: 100,
    orderBy: TodoSchema.field.createdAt.name + " desc",
  });
  const { update, remove } = useTodoActions();
  const busy = isFetching || update.isPending || remove.isPending;
  const failure = (error ?? update.error ?? remove.error)?.message;
  const done = todos.filter((todo) => todo.completed).length;
  const visible = todos.filter(
    (todo) =>
      filter.completed === undefined || todo.completed === filter.completed,
  );
  const selected = todos.find((todo) => todo.id === id);
  const stopEditing = () => setEditing(undefined);
  function refresh() {
    update.reset();
    remove.reset();
    void refetch();
  }

  if (id && !selected && !busy && !failure) {
    return (
      <main className="mx-auto grid max-w-3xl gap-3 p-8">
        <p role="alert">任务不存在</p>
        <button onClick={() => open("list")}>返回清单</button>
      </main>
    );
  }
  return (
    <main
      className="mx-auto max-w-3xl px-5 py-10 sm:px-10 sm:py-[10vh]"
      aria-busy={busy}
      inert={busy}
    >
      <header className="flex items-center justify-between gap-3">
        <h1 className="flex items-center gap-3 text-2xl font-bold tracking-tight sm:text-4xl">
          <ListChecks className="size-7 text-accent sm:size-9" /> 我的清单
        </h1>
        <output className="text-sm font-medium text-muted tabular-nums">
          已完成 {done} / {todos.length}
        </output>
      </header>
      <Progress.Root
        value={done}
        max={todos.length || 1}
        aria-label="完成进度"
        className="mt-5 h-1.5 overflow-hidden rounded-full bg-rule"
      >
        <Progress.Indicator
          className="h-full rounded-full bg-accent motion-safe:transition-transform"
          style={{
            transform: `translateX(${(100 * done) / (todos.length || 1) - 100}%)`,
          }}
        />
      </Progress.Root>

      <TodoForm
        className="todo-add"
        fields={["title"]}
        placeholders={{ title: "添加一项任务…" }}
        submitLabel={
          <>
            <Plus size={18} />
            添加
          </>
        }
        onSaved={() => setFilter(filters[0])}
      />

      <nav
        className="flex items-center gap-0.5 text-sm sm:gap-1"
        aria-label="筛选任务"
      >
        {filters.map((option) => (
          <button
            key={option.label}
            aria-pressed={filter === option}
            onClick={() => setFilter(option)}
            className="rounded-lg px-3 py-2 font-medium text-muted hover:bg-emerald-900/5 aria-pressed:bg-ink aria-pressed:text-white sm:px-4"
          >
            {option.label}
          </button>
        ))}
        <button
          className="icon-button ml-auto"
          aria-label="刷新"
          title="刷新"
          onClick={refresh}
        >
          <RefreshCw
            size={17}
            className={isFetching ? "motion-safe:animate-spin" : ""}
          />
        </button>
      </nav>
      <p
        id="error"
        role="alert"
        className="mt-4 text-sm text-red-700 empty:hidden"
      >
        {failure}
      </p>
      <Tasks
        items={visible}
        className="mt-4 divide-y divide-rule border-y border-rule empty:hidden"
        itemClassName="flex min-h-16 items-center gap-1 py-2"
        empty={
          !failure &&
          !busy && (
            <p className="flex flex-col items-center gap-3 py-14 text-sm text-muted">
              <Inbox size={36} strokeWidth={1.4} />
              {filter.empty}
            </p>
          )
        }
        renderItem={(todo) =>
          editing?.id === todo.id ? (
            <TodoForm
              value={editing}
              className="todo-edit"
              labels={{ title: "编辑任务标题" }}
              onSaved={stopEditing}
              onCancel={stopEditing}
            />
          ) : (
            <>
              <Checkbox.Root
                aria-label={todo.title}
                disabled={!access.update}
                checked={todo.completed}
                onCheckedChange={(checked) =>
                  update.mutate(
                    updateTodoInput(todo, { completed: checked === true }),
                  )
                }
                className="ml-1 grid size-5 shrink-0 place-items-center rounded-md border border-muted bg-white text-white data-[state=checked]:border-accent data-[state=checked]:bg-accent"
              >
                <Checkbox.Indicator>
                  <Check size={14} strokeWidth={3} />
                </Checkbox.Indicator>
              </Checkbox.Root>
              <button
                className="min-w-0 flex-1 p-2 text-left wrap-anywhere hover:underline data-[done=true]:text-muted data-[done=true]:line-through"
                disabled={!access.get}
                onClick={() => open("detail", todo.id)}
                data-done={todo.completed}
              >
                {todo.title}
              </button>
              {access.update && (
                <button
                  className="icon-button"
                  aria-label="编辑"
                  title="编辑"
                  onClick={() => setEditing(todo)}
                >
                  <Pencil size={17} />
                </button>
              )}
              <TodoDelete
                value={todo}
                className="icon-button hover:bg-red-50 hover:text-red-700"
                onConfirm={remove.mutate}
              >
                <Trash2 size={17} />
              </TodoDelete>
            </>
          )
        }
      />
      {selected && (
        <TodoDetail
          value={selected}
          className="todo-detail"
          onClose={() => open("list")}
        />
      )}
    </main>
  );
}
