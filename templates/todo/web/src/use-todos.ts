import {
  callUnaryMethod,
  createConnectQueryKey,
  useInfiniteQuery,
  useMutation,
  useTransport,
} from "@connectrpc/connect-query";
import { useQueryClient, useMutation as useQueryMutation } from "@tanstack/react-query";
import { useRef, useState } from "react";
import type { Todo } from "./gen/todo/v1/todo_pb.js";
import {
  createTodo,
  deleteTodo,
  listTodos,
  updateTodo,
} from "./gen/todo/v1/todo-TodoService_connectquery.js";
import type { useSession } from "./session.js";

export const views = { all: "", active: "NOT completed", done: "completed" };
export type View = keyof typeof views;
type Edit = Partial<Pick<Todo, "title" | "content" | "completed">>;

export function useTodos(write: ReturnType<typeof useSession>["write"]) {
  const cache = useQueryClient();
  const transport = useTransport();
  const [view, setView] = useState<View>("all");
  const [status, setStatus] = useState("");
  const pending = useRef<{ title: string; key: string } | undefined>(undefined);
  const list = useInfiniteQuery(
    listTodos,
    {
      filter: views[view],
      pageSize: 50,
      pageToken: "",
      orderBy: "created_at desc",
    },
    {
      pageParamKey: "pageToken",
      getNextPageParam: (page) => page.nextPageToken || undefined,
    },
  );
  const items = list.data?.pages.flatMap((page) => page.todos) ?? [];
  const todos = [...new Map(items.map((todo) => [todo.id, todo])).values()];
  const invalidate = () =>
    cache.invalidateQueries({
      queryKey: createConnectQueryKey({ schema: listTodos, cardinality: "infinite" }),
    });
  const create = useQueryMutation({
    mutationFn: ({ title, key }: { title: string; key: string }) =>
      callUnaryMethod(transport, createTodo, { todo: { title } }, { headers: { "Idempotency-Key": key } }),
    onSuccess: invalidate,
  });
  const update = useMutation(updateTodo, { onSuccess: invalidate });
  const remove = useMutation(deleteTodo, { onSuccess: invalidate });
  const saving = create.isPending || update.isPending || remove.isPending;

  async function add(title: string) {
    // Retain this key across ambiguous network failures and authorization retries.
    if (pending.current?.title !== title) pending.current = { title, key: crypto.randomUUID() };
    const input = pending.current;
    await write(() => create.mutateAsync(input));
    pending.current = undefined;
    if (view === "done") setView("all");
    setStatus("已添加任务");
  }

  async function save(todo: Todo, changes: Edit) {
    const paths = Object.keys(changes);
    if (!paths.length) return;
    await write(() =>
      update.mutateAsync({
        todo: { id: todo.id, ...changes },
        updateMask: { paths },
      }),
    );
    setStatus("已保存修改");
  }

  async function discard(id: string) {
    await write(() => remove.mutateAsync({ id }));
    setStatus("已删除任务");
  }

  return { list, todos, saving, view, setView, status, add, save, discard };
}
