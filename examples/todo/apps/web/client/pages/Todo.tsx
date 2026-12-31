/** @jsxRuntime automatic */
import { useEffect, useContext, useState, type ReactNode } from "react";
import { AlertDialog, Dialog } from "radix-ui";
import { X } from "lucide-react";
import { create, fromJson, type JsonObject, type MessageInitShape, type MessageShape } from "@bufbuild/protobuf";
import { createConnectQueryKey, useMutation, useQuery, useInfiniteQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { TodoSchema as schema } from "../todo/v1/todo_pb.js";
import { listTodos, getTodo, createTodo, updateTodo, deleteTodo } from "../todo/v1/todo-TodoService_connectquery.js";
import { mayAccess } from "../sdk.js";
import { Fields, Identity, type PageRoute, assign, changes, display, validate, type Column, type Choice } from "./controls.js";

type Item = MessageShape<typeof schema>;
type Key = never | "title" | "content" | "completed";
type Editable = never | "title" | "content" | "completed";
type Mutable = never | "title" | "content" | "completed";
type Relations = never;
type Scope = {  };
const columns: Column<Key>[] = [
  { key: "title", descriptor: schema.field.title, label: "任务标题", kind: "string", required: true, max: 200 },
  { key: "content", descriptor: schema.field.content, label: "备注", kind: "string", multiline: true, max: 4000 },
  { key: "completed", descriptor: schema.field.completed, label: "已完成", kind: "bool" },
];
const editable = columns.filter((f): f is Column<Editable> => !f.output);
const mutable = editable.filter((f): f is Column<Mutable> => !f.immutable);
const primary: string = "title";
const title = "任务";

export function useTodoAccess(scope?: string) {
  const principal = useContext(Identity);
  return {
    list: mayAccess(listTodos, principal, scope),
    get: mayAccess(getTodo, principal, scope),
    create: mayAccess(createTodo, principal, scope),
    update: mayAccess(updateTodo, principal, scope),
    remove: mayAccess(deleteTodo, principal, scope),
  };
}

export function useTodos(input: MessageInitShape<typeof listTodos.input> = {}, enabled = true) {
  const permitted = useTodoAccess().list;
  enabled = enabled && permitted;
  const query = useInfiniteQuery(listTodos, { ...input, pageToken: "" }, {
    enabled, pageParamKey: "pageToken",
    getNextPageParam: page => page.nextPageToken || undefined,
  });
  const { hasNextPage, isFetching, error, fetchNextPage } = query;
  useEffect(() => {
    if (enabled && hasNextPage && !isFetching && !error) void fetchNextPage();
  }, [enabled, hasNextPage, isFetching, error, fetchNextPage]);
  return { ...query, permitted, items: query.data?.pages.flatMap(page => page.todos) ?? [] };
}

export function useTodoActions() {
  const client = useQueryClient();
  const onSuccess = () => Promise.all([
    client.invalidateQueries({ queryKey: createConnectQueryKey({ schema: listTodos, cardinality: undefined }) }),
    client.invalidateQueries({ queryKey: createConnectQueryKey({ schema: getTodo, cardinality: undefined }) }),
  ]);
  return {
    create: useMutation(createTodo, { onSuccess }),
    update: useMutation(updateTodo, { onSuccess }),
    remove: useMutation(deleteTodo, { onSuccess }),
  };
}

export function updateTodoInput(value: Item, patch: Partial<Pick<Item, Mutable>>) {
  const resource = create(schema, { id: value.id });
  const paths = assign(resource, mutable, patch);
  return create(updateTodo.input, { todo: resource, updateMask: { paths } });
}

type DetailProps = { value: Item; fields?: readonly Key[]; className?: string; onClose?: () => void };
export function TodoDetail({ value, fields, className, onClose }: DetailProps) {
  const rest = columns.filter(f => f.key !== primary && (!fields || fields.includes(f.key)));
  const body = <div className={className ?? "grid min-w-0 gap-2 wrap-anywhere"}>
    <h2 className="font-semibold">{value.title || value.id}</h2>
    {rest.length > 0 && <dl className="grid gap-2 text-sm">{rest.map(({ key, label }) =>
      <div key={key}><dt className="text-neutral-500">{label}</dt>
        <dd className="whitespace-pre-wrap">{display(value[key]) || "—"}</dd></div>
    )}</dl>}
  </div>;
  if (!onClose) return body;
  return <Dialog.Root open onOpenChange={open => { if (!open) onClose(); }}>
    <Dialog.Portal>
      <Dialog.Overlay className="fixed inset-0 bg-black/30" />
      <Dialog.Content aria-describedby={undefined}
        className="fixed left-1/2 top-1/2 max-h-[85dvh] w-[90%] max-w-md -translate-1/2 overflow-auto rounded-xl bg-white p-6 shadow-xl">
        <Dialog.Title className="sr-only">{title}详情</Dialog.Title>
        <Dialog.Close className="icon-button absolute right-3 top-3 p-2" aria-label="关闭"><X size={18} /></Dialog.Close>
        {body}
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>;
}

export function TodoDelete({ value, onConfirm, disabled, className, children }: {
  value: Item;
  onConfirm: (input: MessageInitShape<typeof deleteTodo.input>) => void;
  disabled?: boolean;
  className?: string;
  children?: ReactNode;
}) {
  if (!useTodoAccess().remove) return null;
  return <AlertDialog.Root>
    <AlertDialog.Trigger disabled={disabled} className={className ?? "text-red-700"} aria-label="删除" title="删除">
      {children ?? "删除"}
    </AlertDialog.Trigger>
    <AlertDialog.Portal>
      <AlertDialog.Overlay className="fixed inset-0 bg-black/30" />
      <AlertDialog.Content className="fixed left-1/2 top-1/2 w-[90%] max-w-sm -translate-1/2 rounded-xl bg-white p-6 shadow-xl">
        <AlertDialog.Title className="text-lg font-semibold">删除{title}？</AlertDialog.Title>
        <AlertDialog.Description className="mt-2 max-h-[40vh] overflow-auto wrap-anywhere">
          {value.title || value.id}
        </AlertDialog.Description>
        <div className="mt-6 flex justify-end gap-3">
          <AlertDialog.Cancel className="btn btn-outline rounded-md px-4 py-2">取消</AlertDialog.Cancel>
          <AlertDialog.Action className="btn btn-danger rounded-md bg-red-700 px-4 py-2 text-white"
            onClick={() => onConfirm({ id: value.id })}>确认删除</AlertDialog.Action>
        </div>
      </AlertDialog.Content>
    </AlertDialog.Portal>
  </AlertDialog.Root>;
}

type ListProps = Pick<DetailProps, "fields" | "className"> & {
  items: readonly Item[];
  itemClassName?: string;
  empty?: ReactNode;
  renderItem?: (item: Item) => ReactNode;
  actions?: (item: Item) => ReactNode;
};
export function TodoList({ items, fields, className, itemClassName, renderItem, actions, empty = "暂无记录" }: ListProps) {
  return <>
    <ul className={className ?? "divide-y divide-neutral-200"}>
      {items.map(item => <li key={item.id} className={itemClassName ?? "flex items-center justify-between gap-4 py-3"}>
        {renderItem ? renderItem(item) : <TodoDetail value={item} fields={fields ?? []} />}
        {actions?.(item)}
      </li>)}
    </ul>
    {items.length === 0 && empty}
  </>;
}

export type TodoFormProps = Scope & {
  value?: Item;
  fields?: readonly Editable[];
  defaults?: Partial<Pick<Item, Editable>>;
  children?: ReactNode;
  className?: string;
  submitLabel?: ReactNode;
  labels?: Partial<Record<Editable, string>>;
  placeholders?: Partial<Record<Editable, string>>;
  choices?: Partial<Record<Relations, readonly Choice[]>>;
  onCancel?: () => void;
  onSaved?: (item: Item) => void;
};

export function TodoForm({ value, fields, defaults, choices, onSaved, ...props }: TodoFormProps) {
  const { create: add, update } = useTodoActions();
  const access = useTodoAccess();
  const allowed = value ? access.update : access.create;
  const visible = editable.filter(f => !value || !f.immutable)
    .filter(f => !fields || fields.includes(f.key));
  if (!allowed) return null;
  async function save(raw: JsonObject) {
    const draft = fromJson(schema, raw);
    if (value) {
      const patch = changes(mutable, value, draft, raw);
      if (Object.keys(patch).length === 0) return onSaved?.(value);
      const request = updateTodoInput(value, patch);
      await validate(updateTodo.input, request);
      const saved = await update.mutateAsync(request);
      await onSaved?.(saved);
    } else {
      if (defaults) assign(draft, editable, defaults, raw);
      const request = create(createTodo.input, { todo: draft });
      await validate(createTodo.input, request);
      const saved = await add.mutateAsync(request);
      await onSaved?.(saved);
    }
  }
  return <Fields<Editable> {...props} key={value?.id ?? ""} columns={visible} current={value} save={save}
    choices={ {
      ...choices,
    } } />;
}

export function TodoPage({ route }: Scope & { route?: PageRoute } = {}) {
  const access = useTodoAccess();
  const query = useTodos({  });
  const { remove } = useTodoActions();
  const [selected, inspect] = useState<Item>();
  const [editor, edit] = useState<Item | null>();
  const reading = route?.mode === "detail" || route?.mode === "edit";
  const detail = useQuery(getTodo, { id: route?.id ?? "" }, {
    enabled: !!route?.id && reading && access.list && access.get,
  });
  const item = route ? detail.data : selected;
  const draft = route ? route.mode === "edit" ? item : route.mode === "create" ? null : undefined : editor;
  const close = () => {
    if (route) route.open("list");
    else { inspect(undefined); edit(undefined); }
  };
  if (!access.list) return <p role="alert">无访问权限</p>;
  if (reading && detail.error) return <p role="alert">{detail.error.message}</p>;
  if (reading && item && (item.id !== route.id)) return <p role="alert">记录不存在</p>;
  return (
    <section className="mx-auto grid max-w-4xl gap-4 p-6">
      <header className="flex items-center justify-between">
        <h1 className="text-xl font-semibold">{title}</h1>
        {access.create && <button className="rounded-md bg-neutral-900 px-4 py-2 text-white"
          onClick={() => route ? route.open("create") : edit(null)}>新建</button>}
      </header>
      {(query.isPending || (reading && detail.isPending)) && <p role="status">加载中…</p>}
      {(query.error || remove.error) && <p role="alert">{(query.error ?? remove.error)?.message}</p>}
      <TodoList items={query.items} empty={query.isPending || query.error ? null : "暂无记录"}
        renderItem={row => access.get ? <button className="min-w-0 text-left font-medium wrap-anywhere hover:underline"
          onClick={() => route ? route.open("detail", row.id) : inspect(row)}>{row.title || row.id}</button>
          : <span>{row.title || row.id}</span>}
        actions={row => <div className="flex shrink-0 flex-wrap gap-3">
          {route?.related(row.id)}
          {access.get && access.update && mutable.length > 0 &&
            <button onClick={() => route ? route.open("edit", row.id) : edit(row)}>编辑</button>}
          {access.remove && <TodoDelete value={row} disabled={remove.isPending} onConfirm={remove.mutate} />}
        </div>} />
      {item && access.get && (!route || route.mode === "detail") && <TodoDetail value={item} onClose={close} />}
      <Dialog.Root open={draft !== undefined} onOpenChange={open => { if (!open) close(); }}>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 bg-black/30" />
          <Dialog.Content aria-describedby={undefined}
            className="fixed left-1/2 top-1/2 grid max-h-[90dvh] w-[92%] max-w-lg -translate-1/2 gap-4 overflow-auto rounded-xl bg-white p-6 shadow-xl">
            <Dialog.Title className="text-lg font-semibold">{draft ? "编辑" : "新建"}{title}</Dialog.Title>
            <TodoForm value={draft ?? undefined} onSaved={close} onCancel={close} />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </section>
  );
}
