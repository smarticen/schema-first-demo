import type { Todo } from "@client/todo/v1/todo_pb";
import { type TodoFormProps, updateTodoInput } from "@client/pages/Todo";
import { useInfiniteQuery, useMutation } from "@connectrpc/connect-query";
import type { createBrowserClients } from "@client/sdk";
import { listTodos, updateTodo } from "@client/todo/v1/todo-TodoService_connectquery";

// Compile-only checks. Widening the generated client or hooks to any must fail tsc.
export async function checkContract(
  todos: ReturnType<typeof createBrowserClients>["todo.v1.TodoService"],
) {
  // @ts-expect-error completed is a protobuf bool.
  await todos.updateTodo({ todo: { completed: "yes" } });
  // @ts-expect-error FieldMask accepts paths, not a query string.
  await todos.updateTodo({ updateMask: "title" });
  const result = await todos.listTodos({});
  // @ts-expect-error Protobuf-ES exposes nextPageToken.
  return result.next_page_token;
}

export function useCheckQueryContract() {
  const list = useInfiniteQuery(
    listTodos,
    { pageToken: "" },
    {
      pageParamKey: "pageToken",
      getNextPageParam: (page) => page.nextPageToken || undefined,
    },
  );
  const update = useMutation(updateTodo);
  // @ts-expect-error The generated mutation requires a boolean, including for false updates.
  update.mutate({ todo: { completed: 0 } });
  // @ts-expect-error Connect-Query returns Todo messages with a string title.
  const title: number | undefined = list.data?.pages[0]?.todos[0]?.title;
  return title;
}

// The generated form, resource, and patch must stay tied to the same fields.
export function checkTodoPage(todo: Todo) {
  type Fields = NonNullable<TodoFormProps["fields"]>;
  const quickAdd: Fields = ["title"];
  // @ts-expect-error Server-owned timestamps cannot be added to an editor.
  const forbidden: Fields = ["createdAt"];
  updateTodoInput(todo, { content: "", completed: false });
  // @ts-expect-error Only writable properties of the resource may be patched.
  updateTodoInput(todo, { id: "other" });
  // @ts-expect-error The boolean field is not a string from FormData.
  updateTodoInput(todo, { completed: "on" });
  return { quickAdd, forbidden };
}

// Resource keys and modes must follow the generated route contract.
export function checkRoutes() {
  type Options = NonNullable<Parameters<typeof import("@client/pages/App").mountApp>[0]>;
  const views: Options["views"] = {
    Todo: (route) => {
      // @ts-expect-error Only generated CRUD actions are valid.
      route.open("publish");
      return route.mode;
    },
    // @ts-expect-error A removed or renamed resource cannot keep its old view.
    Obsolete: () => null,
  };
  return views;
}
