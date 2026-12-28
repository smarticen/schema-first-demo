import { Code, ConnectError } from "@connectrpc/connect";
import { type QueryClient, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { createContext, use, useState } from "react";
import { Link } from "react-router";
import { Button } from "@/components/ui/button.js";
import { type Model, nameFor, recordId, referenced, textFor } from "./fields.js";
import type { ResourceClient, ResourceRecord } from "./gen/resource.js";
import { type accessFor, href } from "./routes.js";
import { failure, type useSession } from "./session.js";

export type Session = ReturnType<typeof useSession>;
type Access = Map<Model, ReturnType<typeof accessFor>>;
export const Directory = createContext<{
  session: Session;
  clients: Map<Model, ResourceClient>;
  access: Access;
} | null>(null);

export function useClient(model: Model) {
  const context = use(Directory);
  const client = context?.clients.get(model);
  const granted = context?.access.get(model);
  if (!context || !client || !granted) throw new Error(`Missing client for ${model.name}`);
  return { client, clients: context.clients, session: context.session, access: context.access, granted };
}

// A list can supply display names, never a substitute for an authorized Get.
export function remember(cache: QueryClient, model: Model, item: ResourceRecord) {
  cache.setQueryData([model.name, "name", item.id], nameFor(item, model));
}

const nameTTL = 60_000;

// A page with 20 different clients needs one filtered List, not 20 Gets.
// Keep only labels in this cache. Details always fetch the record explicitly.
async function rememberReferences(
  cache: QueryClient,
  clients: Map<Model, ResourceClient>,
  access: Access,
  model: Model,
  rows: ResourceRecord[],
  signal: AbortSignal,
) {
  const groups = new Map<Model, Set<string>>();
  const cutoff = Date.now() - nameTTL;
  for (const field of model.columns) {
    if (!field.reference) continue;
    const target = referenced(field);
    if (!access.get(target)?.list) continue;
    const ids = groups.get(target) ?? new Set<string>();
    for (const item of rows) {
      const id = textFor(item, field);
      if (!recordId.test(id)) continue;
      const cached = cache.getQueryState([target.name, "name", id]);
      if (!cached || cached.isInvalidated || cached.dataUpdatedAt < cutoff) ids.add(id);
    }
    if (ids.size) groups.set(target, ids);
  }
  const batches: Promise<void>[] = [];
  for (const [target, ids] of groups) {
    const client = clients.get(target);
    if (!client || ids.size < 2) continue;
    const unique = Array.from(ids);
    for (let i = 0; i < unique.length; i += 20) {
      const keys = unique.slice(i, i + 20);
      const filter = keys.map((id) => `id = "${id}"`).join(" OR ");
      batches.push(
        client.list("", { signal }, filter).then(({ items }) => {
          signal.throwIfAborted();
          for (const item of items) {
            if (keys.includes(item.id)) remember(cache, target, item);
          }
        }),
      );
    }
  }
  // Custom List implementations may deny filtering. Unresolved names
  // retain their ordinary Get, including its own authorization and errors.
  await Promise.allSettled(batches);
  signal.throwIfAborted();
}

type PageOptions = { filter: string; enabled: boolean };

export function usePage(model: Model, options?: PageOptions) {
  const { filter = "", enabled = true } = options ?? {};
  const [pages, setPages] = useState([""]);
  const cursor = pages.at(-1) ?? "";
  const { client, clients, session, access, granted } = useClient(model);
  const cache = useQueryClient();
  const list = useQuery({
    queryKey: [model.name, "list", filter, cursor],
    enabled: enabled && granted.list,
    queryFn: async ({ signal }) => {
      await Promise.resolve();
      signal.throwIfAborted();
      const page = await session.write(() => client.list(cursor, { signal }, filter, "created_at desc"));
      signal.throwIfAborted();
      for (const item of page.items) remember(cache, model, item);
      if (options) await rememberReferences(cache, clients, access, model, page.items, signal);
      return page;
    },
  });
  const next = list.data?.nextPageToken;
  const previous = () => setPages((current) => (current.length > 1 ? current.slice(0, -1) : current));
  const paginated = Boolean(cursor || next);
  const pager = paginated && (
    <nav className="flex items-center justify-between gap-2 border-t border-border pt-2" aria-label="分页">
      <Button variant="ghost" className="px-2" disabled={!cursor || list.isFetching} onClick={previous}>
        <ChevronLeft aria-hidden />
        上一页
      </Button>
      <span className="text-sm text-muted-foreground tabular-nums">第 {pages.length} 页</span>
      <Button
        variant="ghost"
        className="px-2"
        disabled={!next || list.isFetching}
        onClick={() => next && setPages([...pages, next])}
      >
        下一页
        <ChevronRight aria-hidden />
      </Button>
    </nav>
  );
  return { list, items: list.data?.items ?? [], pager, previous, reset: () => setPages([""]) };
}

export function useRecord(model: Model, id: string) {
  const { client, session, granted } = useClient(model);
  const cache = useQueryClient();
  return useQuery({
    queryKey: [model.name, "record", id],
    enabled: granted.detail && Boolean(id),
    queryFn: async ({ signal }) => {
      await Promise.resolve();
      signal.throwIfAborted();
      const item = await session.write(() => client.get(id, { signal }));
      signal.throwIfAborted();
      remember(cache, model, item);
      return item;
    },
  });
}

// Use the same query for a referenced record across rows, forms and links.
// Only a prefilled create link may require sign-in before the first List or Get.
type NameProps = { model: Model; id: string; link?: boolean; prefilled?: boolean };
export function ReferenceName({ model, id, link = false, prefilled }: NameProps) {
  const { client, session, granted } = useClient(model);
  const name = useQuery({
    queryKey: [model.name, "name", id],
    enabled: granted.detail,
    staleTime: nameTTL,
    retryOnMount: false,
    queryFn: async ({ signal }) => {
      await Promise.resolve();
      signal.throwIfAborted();
      const get = () => client.get(id, { signal });
      return nameFor(await (prefilled || session.signedIn ? session.write(get) : get()), model);
    },
  });
  if (!granted.detail)
    return (
      <span className="text-muted-foreground">{granted.list && name.data ? name.data : "无查看权限"}</span>
    );
  if (name.isError) {
    const code = ConnectError.from(name.error).code;
    return (
      <span className="text-muted-foreground">
        {code === Code.NotFound
          ? "记录已不存在"
          : code === Code.PermissionDenied || code === Code.Unauthenticated
            ? "无查看权限"
            : failure(name.error) || "加载失败"}
      </span>
    );
  }
  if (name.isPending) return <span className="text-muted-foreground">加载中…</span>;
  if (!link) return <>{name.data}</>;
  return (
    <Link
      className="text-primary underline decoration-primary/35 underline-offset-4 hover:decoration-current"
      to={href(model, { kind: "detail", id })}
    >
      {name.data}
    </Link>
  );
}
