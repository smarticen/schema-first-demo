/** @jsxRuntime automatic */
import { useEffect, useContext, useState, type ReactNode } from "react";
import { AlertDialog, Dialog } from "radix-ui";
import { X } from "lucide-react";
import { create, fromJson, type JsonObject, type MessageInitShape, type MessageShape } from "@bufbuild/protobuf";
import { createConnectQueryKey, useMutation, useQuery, useInfiniteQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { SpaceSchema as schema } from "../space/v1/space_pb.js";
import { listSpaces, getSpace, createSpace, updateSpace, deleteSpace } from "../space/v1/space-SpaceService_connectquery.js";
import { mayAccess } from "../sdk.js";
import { Fields, Identity, type PageRoute, assign, changes, display, validate, type Column, type Choice } from "./controls.js";

type Item = MessageShape<typeof schema>;
type Key = never | "slug" | "name" | "description" | "refreshSchedule";
type Editable = never | "slug" | "name" | "description" | "refreshSchedule";
type Mutable = never | "name" | "description" | "refreshSchedule";
type Relations = never;
type Scope = {  };
const columns: Column<Key>[] = [
  { key: "slug", descriptor: schema.field.slug, label: "空间标识", kind: "string", required: true, immutable: true },
  { key: "name", descriptor: schema.field.name, label: "名称", kind: "string", required: true },
  { key: "description", descriptor: schema.field.description, label: "描述", kind: "string", multiline: true },
  { key: "refreshSchedule", descriptor: schema.field.refreshSchedule, label: "更新周期 (Cron / manual)", kind: "string" },
];
const editable = columns.filter((f): f is Column<Editable> => !f.output);
const mutable = editable.filter((f): f is Column<Mutable> => !f.immutable);
const primary: string = "name";
const title = "空间";

export function useSpaceAccess(scope?: string) {
  const principal = useContext(Identity);
  return {
    list: mayAccess(listSpaces, principal, scope),
    get: mayAccess(getSpace, principal, scope),
    create: mayAccess(createSpace, principal, scope),
    update: mayAccess(updateSpace, principal, scope),
    remove: mayAccess(deleteSpace, principal, scope),
  };
}

export function useSpaces(input: MessageInitShape<typeof listSpaces.input> = {}, enabled = true) {
  const permitted = useSpaceAccess().list;
  enabled = enabled && permitted;
  const query = useInfiniteQuery(listSpaces, { ...input, pageToken: "" }, {
    enabled, pageParamKey: "pageToken",
    getNextPageParam: page => page.nextPageToken || undefined,
  });
  const { hasNextPage, isFetching, error, fetchNextPage } = query;
  useEffect(() => {
    if (enabled && hasNextPage && !isFetching && !error) void fetchNextPage();
  }, [enabled, hasNextPage, isFetching, error, fetchNextPage]);
  return { ...query, permitted, items: query.data?.pages.flatMap(page => page.spaces) ?? [] };
}

export function useSpaceActions() {
  const client = useQueryClient();
  const onSuccess = () => Promise.all([
    client.invalidateQueries({ queryKey: createConnectQueryKey({ schema: listSpaces, cardinality: undefined }) }),
    client.invalidateQueries({ queryKey: createConnectQueryKey({ schema: getSpace, cardinality: undefined }) }),
  ]);
  return {
    create: useMutation(createSpace, { onSuccess }),
    update: useMutation(updateSpace, { onSuccess }),
    remove: useMutation(deleteSpace, { onSuccess }),
  };
}

export function updateSpaceInput(value: Item, patch: Partial<Pick<Item, Mutable>>) {
  const resource = create(schema, { id: value.id, version: value.version });
  const paths = assign(resource, mutable, patch);
  return create(updateSpace.input, { space: resource, updateMask: { paths } });
}

type DetailProps = { value: Item; fields?: readonly Key[]; className?: string; onClose?: () => void };
export function SpaceDetail({ value, fields, className, onClose }: DetailProps) {
  const rest = columns.filter(f => f.key !== primary && (!fields || fields.includes(f.key)));
  const body = <div className={className ?? "grid min-w-0 gap-2 wrap-anywhere"}>
    <h2 className="font-semibold">{value.name || value.id}</h2>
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

export function SpaceDelete({ value, onConfirm, disabled, className, children }: {
  value: Item;
  onConfirm: (input: MessageInitShape<typeof deleteSpace.input>) => void;
  disabled?: boolean;
  className?: string;
  children?: ReactNode;
}) {
  if (!useSpaceAccess().remove) return null;
  return <AlertDialog.Root>
    <AlertDialog.Trigger disabled={disabled} className={className ?? "text-red-700"} aria-label="删除" title="删除">
      {children ?? "删除"}
    </AlertDialog.Trigger>
    <AlertDialog.Portal>
      <AlertDialog.Overlay className="fixed inset-0 bg-black/30" />
      <AlertDialog.Content className="fixed left-1/2 top-1/2 w-[90%] max-w-sm -translate-1/2 rounded-xl bg-white p-6 shadow-xl">
        <AlertDialog.Title className="text-lg font-semibold">删除{title}？</AlertDialog.Title>
        <AlertDialog.Description className="mt-2 max-h-[40vh] overflow-auto wrap-anywhere">
          {value.name || value.id}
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
export function SpaceList({ items, fields, className, itemClassName, renderItem, actions, empty = "暂无记录" }: ListProps) {
  return <>
    <ul className={className ?? "divide-y divide-neutral-200"}>
      {items.map(item => <li key={item.id} className={itemClassName ?? "flex items-center justify-between gap-4 py-3"}>
        {renderItem ? renderItem(item) : <SpaceDetail value={item} fields={fields ?? []} />}
        {actions?.(item)}
      </li>)}
    </ul>
    {items.length === 0 && empty}
  </>;
}

export type SpaceFormProps = Scope & {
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

export function SpaceForm({ value, fields, defaults, choices, onSaved, ...props }: SpaceFormProps) {
  const { create: add, update } = useSpaceActions();
  const access = useSpaceAccess();
  const allowed = value ? access.update : access.create;
  const visible = editable.filter(f => !value || !f.immutable)
    .filter(f => !fields || fields.includes(f.key));
  if (!allowed) return null;
  async function save(raw: JsonObject) {
    const draft = fromJson(schema, raw);
    if (value) {
      const patch = changes(mutable, value, draft, raw);
      if (Object.keys(patch).length === 0) return onSaved?.(value);
      const request = updateSpaceInput(value, patch);
      await validate(updateSpace.input, request);
      const saved = await update.mutateAsync(request);
      await onSaved?.(saved);
    } else {
      if (defaults) assign(draft, editable, defaults, raw);
      const request = create(createSpace.input, { space: draft });
      await validate(createSpace.input, request);
      const saved = await add.mutateAsync(request);
      await onSaved?.(saved);
    }
  }
  return <Fields<Editable> {...props} key={value?.id ?? ""} columns={visible} current={value} save={save}
    choices={ {
      ...choices,
    } } />;
}

export function SpacePage({ route }: Scope & { route?: PageRoute } = {}) {
  const access = useSpaceAccess();
  const query = useSpaces({  });
  const { remove } = useSpaceActions();
  const [selected, inspect] = useState<Item>();
  const [editor, edit] = useState<Item | null>();
  const reading = route?.mode === "detail" || route?.mode === "edit";
  const detail = useQuery(getSpace, { id: route?.id ?? "" }, {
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
      <SpaceList items={query.items} empty={query.isPending || query.error ? null : "暂无记录"}
        renderItem={row => access.get ? <button className="min-w-0 text-left font-medium wrap-anywhere hover:underline"
          onClick={() => route ? route.open("detail", row.id) : inspect(row)}>{row.name || row.id}</button>
          : <span>{row.name || row.id}</span>}
        actions={row => <div className="flex shrink-0 flex-wrap gap-3">
          {route?.related(row.id)}
          {access.get && access.update && mutable.length > 0 &&
            <button onClick={() => route ? route.open("edit", row.id) : edit(row)}>编辑</button>}
          {access.remove && <SpaceDelete value={row} disabled={remove.isPending} onConfirm={remove.mutate} />}
        </div>} />
      {item && access.get && (!route || route.mode === "detail") && <SpaceDetail value={item} onClose={close} />}
      <Dialog.Root open={draft !== undefined} onOpenChange={open => { if (!open) close(); }}>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 bg-black/30" />
          <Dialog.Content aria-describedby={undefined}
            className="fixed left-1/2 top-1/2 grid max-h-[90dvh] w-[92%] max-w-lg -translate-1/2 gap-4 overflow-auto rounded-xl bg-white p-6 shadow-xl">
            <Dialog.Title className="text-lg font-semibold">{draft ? "编辑" : "新建"}{title}</Dialog.Title>
            <SpaceForm value={draft ?? undefined} onSaved={close} onCancel={close} />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </section>
  );
}
