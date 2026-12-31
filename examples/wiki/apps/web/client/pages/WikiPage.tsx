/** @jsxRuntime automatic */
import { useEffect, useContext, useState, type ReactNode } from "react";
import { AlertDialog, Dialog } from "radix-ui";
import { X } from "lucide-react";
import { create, fromJson, type JsonObject, type MessageInitShape, type MessageShape } from "@bufbuild/protobuf";
import { createConnectQueryKey, useMutation, useQuery, useInfiniteQuery } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { WikiPageSchema as schema } from "../wiki/v1/wiki_pb.js";
import { listWikiPages, getWikiPage, createWikiPage, updateWikiPage, deleteWikiPage } from "../wiki/v1/wiki-WikiService_connectquery.js";
import { mayAccess } from "../sdk.js";
import { Fields, Identity, type PageRoute, assign, changes, display, validate, type Column, type Choice } from "./controls.js";
import { useSources as useOptions_sourceRefs } from "./Source.js";

type Item = MessageShape<typeof schema>;
type Key = never | "pageKey" | "title" | "summary" | "markdownBody" | "sourceRefs" | "schemaId" | "archived" | "identityKey" | "quality" | "topicId";
type Editable = never | "pageKey" | "title" | "markdownBody" | "sourceRefs";
type Mutable = never | "title" | "markdownBody" | "sourceRefs";
type Relations = never | "sourceRefs";
type Scope = { scope: string };
const columns: Column<Key>[] = [
  { key: "pageKey", descriptor: schema.field.pageKey, label: "页面键", kind: "string", required: true, immutable: true },
  { key: "title", descriptor: schema.field.title, label: "标题", kind: "string", required: true },
  { key: "summary", descriptor: schema.field.summary, label: "摘要", kind: "string", output: true },
  { key: "markdownBody", descriptor: schema.field.markdownBody, label: "Markdown 正文", kind: "string", required: true, multiline: true },
  { key: "sourceRefs", descriptor: schema.field.sourceRefs, label: "原稿", kind: "string", required: true, multiple: true },
  { key: "schemaId", descriptor: schema.field.schemaId, label: "schema id", kind: "string", output: true },
  { key: "archived", descriptor: schema.field.archived, label: "archived", kind: "bool", output: true },
  { key: "identityKey", descriptor: schema.field.identityKey, label: "identity key", kind: "string", output: true },
  { key: "quality", descriptor: schema.field.quality, label: "quality", kind: "string", output: true },
  { key: "topicId", descriptor: schema.field.topicId, label: "topic id", kind: "string", output: true },
];
const editable = columns.filter((f): f is Column<Editable> => !f.output);
const mutable = editable.filter((f): f is Column<Mutable> => !f.immutable);
const primary: string = "title";
const title = "页面";

export function useWikiPageAccess(scope?: string) {
  const principal = useContext(Identity);
  return {
    list: mayAccess(listWikiPages, principal, scope),
    get: mayAccess(getWikiPage, principal, scope),
    create: mayAccess(createWikiPage, principal, scope),
    update: mayAccess(updateWikiPage, principal, scope),
    remove: mayAccess(deleteWikiPage, principal, scope),
  };
}

export function useWikiPages(input: MessageInitShape<typeof listWikiPages.input> = {}, enabled = true) {
  const permitted = useWikiPageAccess(input.spaceId).list;
  enabled = enabled && permitted;
  const query = useInfiniteQuery(listWikiPages, { ...input, pageToken: "" }, {
    enabled: enabled && !!input.spaceId, pageParamKey: "pageToken",
    getNextPageParam: page => page.nextPageToken || undefined,
  });
  const { hasNextPage, isFetching, error, fetchNextPage } = query;
  useEffect(() => {
    if (enabled && hasNextPage && !isFetching && !error) void fetchNextPage();
  }, [enabled, hasNextPage, isFetching, error, fetchNextPage]);
  return { ...query, permitted, items: query.data?.pages.flatMap(page => page.wikiPages) ?? [] };
}

export function useWikiPageActions() {
  const client = useQueryClient();
  const onSuccess = () => Promise.all([
    client.invalidateQueries({ queryKey: createConnectQueryKey({ schema: listWikiPages, cardinality: undefined }) }),
    client.invalidateQueries({ queryKey: createConnectQueryKey({ schema: getWikiPage, cardinality: undefined }) }),
  ]);
  return {
    create: useMutation(createWikiPage, { onSuccess }),
    update: useMutation(updateWikiPage, { onSuccess }),
    remove: useMutation(deleteWikiPage, { onSuccess }),
  };
}

export function updateWikiPageInput(value: Item, patch: Partial<Pick<Item, Mutable>>) {
  const resource = create(schema, { id: value.id, version: value.version, spaceId: value.spaceId });
  const paths = assign(resource, mutable, patch);
  return create(updateWikiPage.input, { wikiPage: resource, updateMask: { paths } });
}

type DetailProps = { value: Item; fields?: readonly Key[]; className?: string; onClose?: () => void };
export function WikiPageDetail({ value, fields, className, onClose }: DetailProps) {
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

export function WikiPageDelete({ value, onConfirm, disabled, className, children }: {
  value: Item;
  onConfirm: (input: MessageInitShape<typeof deleteWikiPage.input>) => void;
  disabled?: boolean;
  className?: string;
  children?: ReactNode;
}) {
  if (!useWikiPageAccess(value.spaceId).remove) return null;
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
export function WikiPageList({ items, fields, className, itemClassName, renderItem, actions, empty = "暂无记录" }: ListProps) {
  return <>
    <ul className={className ?? "divide-y divide-neutral-200"}>
      {items.map(item => <li key={item.id} className={itemClassName ?? "flex items-center justify-between gap-4 py-3"}>
        {renderItem ? renderItem(item) : <WikiPageDetail value={item} fields={fields ?? []} />}
        {actions?.(item)}
      </li>)}
    </ul>
    {items.length === 0 && empty}
  </>;
}

export type WikiPageFormProps = Scope & {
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

export function WikiPageForm({ value, fields, defaults, choices, onSaved, scope, ...props }: WikiPageFormProps) {
  const { create: add, update } = useWikiPageActions();
  const access = useWikiPageAccess(scope);
  const allowed = value ? access.update : access.create;
  const validScope = !!scope && (!value || value.spaceId === scope);
  const visible = editable.filter(f => !value || !f.immutable)
    .filter(f => !fields || fields.includes(f.key));
  const load_sourceRefs = allowed && validScope && !choices?.sourceRefs && visible.some(f => f.key === "sourceRefs");
  const options_sourceRefs = useOptions_sourceRefs({ spaceId: scope }, load_sourceRefs);
  if (load_sourceRefs && !options_sourceRefs.permitted) return <p role="alert">无权读取关联资源</p>;
  if (load_sourceRefs && options_sourceRefs.isPending) return <p role="status">加载中…</p>;
  if (load_sourceRefs && options_sourceRefs.error) return <p role="alert">{options_sourceRefs.error.message}</p>;
  if (!validScope) return <p role="alert">请选择对应的所属资源</p>;
  if (!allowed) return null;
  async function save(raw: JsonObject) {
    const draft = fromJson(schema, raw);
    if (value) {
      const patch = changes(mutable, value, draft, raw);
      if (Object.keys(patch).length === 0) return onSaved?.(value);
      const request = updateWikiPageInput(value, patch);
      await validate(updateWikiPage.input, request);
      const saved = await update.mutateAsync(request);
      await onSaved?.(saved);
    } else {
      if (defaults) assign(draft, editable, defaults, raw);
      draft.spaceId = scope;
      const request = create(createWikiPage.input, { wikiPage: draft });
      await validate(createWikiPage.input, request);
      const saved = await add.mutateAsync(request);
      await onSaved?.(saved);
    }
  }
  return <Fields<Editable> {...props} key={value?.id ?? ""} columns={visible} current={value} save={save}
    choices={ {
      ...choices,
      sourceRefs: choices?.sourceRefs ?? options_sourceRefs.items.map(item => ({ value: item.id, label: item.name || item.id })),
    } } />;
}

export function WikiPagePage({ scope, route }: Scope & { route?: PageRoute }) {
  const access = useWikiPageAccess(scope);
  const query = useWikiPages({ spaceId: scope });
  const { remove } = useWikiPageActions();
  const [selected, inspect] = useState<Item>();
  const [editor, edit] = useState<Item | null>();
  const reading = route?.mode === "detail" || route?.mode === "edit";
  const detail = useQuery(getWikiPage, { id: route?.id ?? "" }, {
    enabled: !!route?.id && reading && access.list && access.get,
  });
  const item = route ? detail.data : selected;
  const draft = route ? route.mode === "edit" ? item : route.mode === "create" ? null : undefined : editor;
  const close = () => {
    if (route) route.open("list");
    else { inspect(undefined); edit(undefined); }
  };
  if (!access.list || !scope) return <p role="alert">无访问权限</p>;
  if (reading && detail.error) return <p role="alert">{detail.error.message}</p>;
  if (reading && item && (item.id !== route.id || item.spaceId !== scope)) return <p role="alert">记录不存在</p>;
  return (
    <section className="mx-auto grid max-w-4xl gap-4 p-6">
      <header className="flex items-center justify-between">
        <h1 className="text-xl font-semibold">{title}</h1>
        {access.create && <button className="rounded-md bg-neutral-900 px-4 py-2 text-white"
          onClick={() => route ? route.open("create") : edit(null)}>新建</button>}
      </header>
      {(query.isPending || (reading && detail.isPending)) && <p role="status">加载中…</p>}
      {(query.error || remove.error) && <p role="alert">{(query.error ?? remove.error)?.message}</p>}
      <WikiPageList items={query.items} empty={query.isPending || query.error ? null : "暂无记录"}
        renderItem={row => access.get ? <button className="min-w-0 text-left font-medium wrap-anywhere hover:underline"
          onClick={() => route ? route.open("detail", row.id) : inspect(row)}>{row.title || row.id}</button>
          : <span>{row.title || row.id}</span>}
        actions={row => <div className="flex shrink-0 flex-wrap gap-3">
          {route?.related(row.id)}
          {access.get && access.update && mutable.length > 0 &&
            <button onClick={() => route ? route.open("edit", row.id) : edit(row)}>编辑</button>}
          {access.remove && <WikiPageDelete value={row} disabled={remove.isPending} onConfirm={remove.mutate} />}
        </div>} />
      {item && access.get && (!route || route.mode === "detail") && <WikiPageDetail value={item} onClose={close} />}
      <Dialog.Root open={draft !== undefined} onOpenChange={open => { if (!open) close(); }}>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 bg-black/30" />
          <Dialog.Content aria-describedby={undefined}
            className="fixed left-1/2 top-1/2 grid max-h-[90dvh] w-[92%] max-w-lg -translate-1/2 gap-4 overflow-auto rounded-xl bg-white p-6 shadow-xl">
            <Dialog.Title className="text-lg font-semibold">{draft ? "编辑" : "新建"}{title}</Dialog.Title>
            <WikiPageForm scope={scope} value={draft ?? undefined} onSaved={close} onCancel={close} />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </section>
  );
}
