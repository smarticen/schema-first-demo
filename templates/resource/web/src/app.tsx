import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, type Transport } from "@connectrpc/connect";
import { QueryClient, QueryClientProvider, useMutation, useQueryClient } from "@tanstack/react-query";
import { LogOut, Pencil, Plus, RefreshCw, Trash2, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { createPath, HashRouter, Link, useLocation, useNavigate } from "react-router";
import { Button } from "@/components/ui/button.js";
import { type Change, Editor, type Panel } from "./editor.js";
import { type Field, first, type Model, models, nameFor, referenced, textFor } from "./fields.js";
import type { ResourceRecord } from "./gen/resource.js";
import type { Principal } from "./gen/sdk.js";
import { Directory, ReferenceName, remember, useClient, usePage, useRecord } from "./records.js";
import { accessFor, filterFor, href, type Route, routeFor } from "./routes.js";
import { failure, useSession } from "./session.js";

const updated = new Intl.DateTimeFormat("zh-CN", {
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
});

function Value({ item, field }: { item: ResourceRecord; field: Field }) {
  const value = textFor(item, field);
  if (!value) return "—";
  if (field.reference) return <ReferenceName model={referenced(field)} id={value} link />;
  if (field.kind !== "bool") return value;
  return (
    <span
      className={`inline-flex rounded-full px-3 py-1 text-sm font-medium ${value === "是" ? "bg-secondary text-primary" : "bg-muted text-muted-foreground"}`}
    >
      {value}
    </span>
  );
}

type Open = (panel: Panel, trigger: HTMLElement) => void;

function Records({ model, items, open }: { model: Model; items: ResourceRecord[]; open: Open }) {
  const { granted } = useClient(model);
  const actions = granted.edit || granted.remove;
  return (
    <table className="block w-full table-fixed text-left @3xl:table">
      <caption className="sr-only">{model.title}</caption>
      <thead className="sticky top-0 z-10 hidden bg-card text-sm text-muted-foreground @3xl:table-header-group">
        <tr className="border-b border-border">
          <th scope="col" className="w-[26%] py-4 pe-3 font-medium wrap-anywhere">
            {model.primary?.label ?? model.title}
          </th>
          {model.columns.map((field) => (
            <th
              scope="col"
              key={field.name}
              className={`pe-3 font-medium wrap-anywhere ${field.kind === "bool" ? "w-20" : ""}`}
            >
              {field.label}
            </th>
          ))}
          <th scope="col" className="hidden w-40 font-medium @4xl:table-cell">
            更新时间
          </th>
          {actions && (
            <th scope="col" className="w-24 pe-3 text-end font-medium">
              操作
            </th>
          )}
        </tr>
      </thead>
      <tbody className="block divide-y divide-border @3xl:table-row-group">
        {items.map((item) => {
          const name = nameFor(item, model);
          return (
            <tr
              key={item.id}
              className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-y-1 py-3 hover:bg-muted/60 @3xl:table-row"
            >
              <th scope="row" className="pe-3 font-normal wrap-anywhere @3xl:py-2">
                {granted.detail ? (
                  <button
                    type="button"
                    className="min-h-12 max-w-full cursor-pointer text-left font-semibold text-primary underline-offset-4 hover:underline"
                    onClick={(event) => open({ kind: "detail", id: item.id }, event.currentTarget)}
                  >
                    <span className="line-clamp-2">{name}</span>
                  </button>
                ) : (
                  <span className="line-clamp-2">{name}</span>
                )}
              </th>
              {model.columns.map((field) => (
                <td
                  key={field.name}
                  className="col-span-2 flex min-w-0 items-baseline gap-3 pe-3 text-sm @3xl:table-cell @3xl:text-base"
                >
                  <span className="w-16 max-w-1/3 shrink-0 text-muted-foreground wrap-anywhere @3xl:hidden">
                    {field.label}
                  </span>
                  <span className="line-clamp-2 tabular-nums wrap-anywhere">
                    <Value field={field} item={item} />
                  </span>
                </td>
              ))}
              <td className="hidden pe-3 text-sm text-muted-foreground tabular-nums @4xl:table-cell">
                {item.updatedAt && updated.format(timestampDate(item.updatedAt))}
              </td>
              {actions && (
                <td className="col-start-2 row-start-1">
                  <div className="flex justify-end">
                    {granted.edit && (
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`编辑“${name}”`}
                        onClick={(event) => open({ kind: "edit", id: item.id }, event.currentTarget)}
                      >
                        <Pencil aria-hidden />
                      </Button>
                    )}
                    {granted.remove && (
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`删除“${name}”`}
                        className="hover:bg-red-50 hover:text-destructive"
                        onClick={(event) => open({ kind: "delete", record: item }, event.currentTarget)}
                      >
                        <Trash2 aria-hidden />
                      </Button>
                    )}
                  </div>
                </td>
              )}
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

function errorMessage(error: unknown) {
  switch (ConnectError.from(error).metadata.get("X-Error-Reason")) {
    case "REFERENCE_MISSING":
      return "关联记录已不存在，请重新选择。";
    case "REFERENCE_IN_USE":
      return "仍有关联记录，暂时无法删除。";
    case "REFERENCE_DUPLICATE":
      return "该关联已存在。";
    default:
      return failure(error) || "请求已取消。";
  }
}

function Workspace({ route, signOut }: { route: Route; signOut: () => void }) {
  const { model, scope } = route;
  const { session, client, granted } = useClient(model);
  const here = createPath(useLocation());
  const navigate = useNavigate();
  const cache = useQueryClient();
  const [deleting, setDeleting] = useState<ResourceRecord>();
  const [notice, setNotice] = useState("");
  const trigger = useRef<HTMLElement | null>(null);
  const opened = useRef("");
  const title = useRef<HTMLHeadingElement>(null);
  const panel: Panel | undefined = route.panel ?? (deleting && { kind: "delete", record: deleting });
  const id = panel?.kind === "edit" || panel?.kind === "detail" ? panel.id : "";
  const { list, items, pager, reset, previous } = usePage(model, {
    filter: filterFor(scope),
    enabled: granted.list && !panel,
  });
  const detail = useRecord(model, id);

  function close() {
    if (panel?.kind === "delete") setDeleting(undefined);
    else if (opened.current === here) void navigate(-1);
    else void navigate(href(model, undefined, scope), { replace: true });
  }

  const save = useMutation({
    mutationFn: async (change: Change) => {
      const hash = location.hash;
      if (change.kind === "delete") {
        await session.write(() => client.remove(change.id));
        return { hash, id: change.id };
      }
      const item =
        change.kind === "create"
          ? await session.write(() =>
              client.create(change.value, { headers: { "Idempotency-Key": change.key } }),
            )
          : await session.write(() => client.update(change.value, change.paths));
      return { hash, id: item.id, item };
    },
    onSuccess: (result, change) => {
      const { item, id } = result;
      if (item) remember(cache, model, item);
      else cache.removeQueries({ queryKey: [model.name, "name", id] });
      void cache.invalidateQueries({ queryKey: [model.name, "record", id], refetchType: "none" });
      void cache.invalidateQueries({ queryKey: [model.name, "list"] });
      if (location.hash !== result.hash) return;
      if (change.kind === "delete") {
        trigger.current = title.current;
        if (items.length === 1) previous();
      }
      if (change.kind === "create") reset();
      setNotice({ create: "已创建记录", update: "已保存修改", delete: "已删除记录" }[change.kind]);
      if (scope && item) {
        const parent = textFor(item, scope.field);
        if (parent !== scope.id) {
          void navigate(href(model, undefined, parent ? { field: scope.field, id: parent } : undefined), {
            replace: true,
          });
          return;
        }
      }
      close();
    },
  });

  const open: Open = (value, element) => {
    trigger.current = element;
    setNotice("");
    save.reset();
    if (value.kind === "delete") setDeleting(value.record);
    else {
      opened.current = href(model, value, scope);
      void navigate(opened.current);
    }
  };
  const busy = list.isFetching || save.isPending;
  const error = detail.error || save.error;

  return (
    <>
      <header
        className="flex min-h-36 flex-col items-start justify-center gap-4 rounded-t-[inherit]
        bg-sky-paper bg-[url(/ridge.svg)] bg-size-[60%_auto] bg-right-bottom bg-no-repeat px-5 py-5
        @lg:min-h-44 @lg:px-10 @3xl:bg-size-[auto_100%]"
      >
        <h1
          ref={title}
          tabIndex={-1}
          className="max-w-[62%] text-[clamp(1.9rem,1rem+4cqi,2.75rem)] leading-tight font-bold tracking-tight wrap-anywhere"
        >
          {model.title}
        </h1>
        {granted.create && !scope?.field.outputOnly && (
          <Button
            disabled={busy || !list.isSuccess}
            onClick={(event) => open({ kind: "create" }, event.currentTarget)}
          >
            <Plus aria-hidden />
            新增
          </Button>
        )}
      </header>
      <section className="px-5 pb-6 @lg:px-10">
        <div className="flex min-h-18 flex-wrap items-center gap-2 border-b border-border py-2">
          {scope && list.isSuccess && (
            <div className="flex w-full max-w-full items-center gap-2 rounded-xl bg-secondary ps-3 text-sm @lg:w-auto">
              <span className="shrink-0 text-muted-foreground">{scope.field.label}</span>
              <span className="wrap-anywhere font-semibold">
                <ReferenceName model={referenced(scope.field)} id={scope.id} link />
              </span>
              <Link
                className="ms-auto grid size-11 shrink-0 place-items-center rounded-xl text-primary hover:bg-primary/10"
                aria-label="清除筛选"
                to={href(model)}
              >
                <X aria-hidden className="size-4" />
              </Link>
            </div>
          )}
          <div className="flex min-w-max flex-1 items-center gap-2">
            <p role="status" className="me-auto text-sm text-muted-foreground">
              {list.isFetching
                ? "加载中…"
                : list.isSuccess && `${pager ? "本页 " : ""}${items.length} 条记录`}
            </p>
            {session.signedIn && (
              <Button variant="ghost" disabled={busy} onClick={signOut}>
                <LogOut aria-hidden />
                退出
              </Button>
            )}
            <Button
              variant="ghost"
              size="icon"
              aria-label="刷新"
              disabled={busy}
              onClick={() => {
                void list.refetch();
                void cache.invalidateQueries({
                  predicate: ({ queryKey }) => queryKey[1] === "name" || queryKey[1] === "record",
                });
              }}
            >
              <RefreshCw aria-hidden className={list.isFetching ? "motion-safe:animate-spin" : ""} />
            </Button>
          </div>
        </div>
        <p className="sr-only" role="status">
          {notice}
        </p>
        {list.isError ? (
          <div className="flex flex-wrap items-center justify-between gap-2 py-5">
            <p role="alert" className="text-destructive">
              {errorMessage(list.error)}
            </p>
            <Button variant="secondary" onClick={() => void list.refetch()}>
              重试
            </Button>
          </div>
        ) : items.length > 0 ? (
          <fieldset disabled={busy} className="min-w-0">
            <Records model={model} items={items} open={open} />
          </fieldset>
        ) : (
          list.isSuccess && (
            <div className="grid justify-items-center gap-4 py-14 text-muted-foreground">
              <img src="/plane.svg" width="128" height="88" alt="" />
              <p>暂无记录</p>
            </div>
          )
        )}
        {pager}
      </section>
      {panel && (
        <Editor
          model={model}
          scope={scope}
          panel={panel}
          record={id && !detail.isFetching && !detail.isError ? detail.data : undefined}
          pending={save.isPending}
          error={error ? errorMessage(error) : ""}
          close={close}
          edit={() => {
            const url = href(model, { kind: "edit", id }, scope);
            if (opened.current === here) opened.current = url;
            void navigate(url, { replace: true });
          }}
          submit={save.mutate}
          restoreFocus={(event) => {
            event.preventDefault();
            const previous = trigger.current;
            if (previous?.isConnected && !previous.matches(":disabled")) previous.focus();
            else title.current?.focus();
          }}
        />
      )}
    </>
  );
}

type AppProps = { principal?: Principal | null; transport?: Transport };

function App({ principal, transport }: AppProps) {
  const location = useLocation();
  const navigate = useNavigate();
  const session = useSession();
  const access = useMemo(
    () => new Map(models.map((model) => [model, accessFor(model, principal)])),
    [principal],
  );
  const navigation = models.filter((model) => access.get(model)?.list);
  const start = navigation[0] ?? first;
  const route = routeFor(location, start);
  const active = route?.model ?? start;
  const allowed = access.get(active)?.[route?.panel?.kind ?? "list"];
  const [locked, setLocked] = useState(false);
  const generation = useRef(0);
  useEffect(
    () => () => {
      // A response belonging to an unmounted identity cannot navigate the next user's router.
      generation.current += 1;
    },
    [],
  );
  const clients = useMemo(
    () => new Map(models.map((model) => [model, model.client(transport ?? session.transport)])),
    [transport, session.transport],
  );
  const cache = useQueryClient();
  useEffect(() => {
    if (models.length === 1) document.title = active.title;
  }, [active]);
  function signOut() {
    generation.current += 1;
    session.signOut();
    cache.clear();
    setLocked(true);
    void navigate(href(active), { replace: true });
  }
  // Never retry a previous user's write with a different credential.
  async function write<T>(call: () => Promise<T>) {
    const current = generation.current;
    try {
      const result = await (transport || session.signedIn ? call() : session.write(call));
      if (current !== generation.current) throw new ConnectError("signed out", Code.Canceled);
      return result;
    } catch (error) {
      if (
        session.signedIn &&
        current === generation.current &&
        ConnectError.from(error).code === Code.Unauthenticated
      )
        signOut();
      throw error;
    }
  }
  return (
    <main className={`@container mx-auto ${models.length > 1 ? "max-w-6xl" : "max-w-4xl"}`}>
      {!locked && models.length > 1 && navigation.length > 0 && (
        <nav aria-label="资源" className="flex flex-wrap gap-1 px-3 py-3 @lg:gap-2 @lg:px-0">
          {navigation.map((model) => (
            <Link
              key={model.name}
              to={href(model)}
              aria-current={model === active ? "page" : undefined}
              className="inline-flex min-h-11 min-w-0 items-center justify-center rounded-xl px-2 font-semibold text-muted-foreground wrap-anywhere hover:bg-secondary aria-[current=page]:bg-primary aria-[current=page]:text-primary-foreground @min-[22rem]:px-3 @lg:px-6"
            >
              {model.title}
            </Link>
          ))}
        </nav>
      )}
      <div className="bg-card sm:rounded-[1.75rem] sm:shadow-[0_1rem_3.5rem_#1e383010]">
        {locked ? (
          <div className="grid justify-items-center gap-5 px-5 py-16">
            <h1 className="text-3xl font-bold wrap-anywhere">{active.title}</h1>
            <Button onClick={() => setLocked(false)}>登录</Button>
          </div>
        ) : route && allowed ? (
          <Directory value={{ session: { ...session, write }, clients, access }}>
            <Workspace key={href(active, undefined, route.scope)} route={route} signOut={signOut} />
          </Directory>
        ) : (
          <div className="grid justify-items-center gap-5 px-5 py-16">
            <h1 className="text-2xl font-bold">{route ? "无访问权限" : "页面不存在"}</h1>
            {navigation.length > 0 && (
              <Link className="text-primary underline underline-offset-4" to={href(start)}>
                返回{start.title}
              </Link>
            )}
          </div>
        )}
        {session.prompt}
      </div>
    </main>
  );
}

// A different principal must never reuse the preceding user's query cache or editor.
function WorkspaceSession(props: AppProps) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            retry: false,
            staleTime: 15_000,
            gcTime: 120_000,
            refetchOnWindowFocus: false,
            refetchOnReconnect: false,
          },
          mutations: { retry: false, gcTime: 0 },
        },
      }),
  );
  return (
    <QueryClientProvider client={queryClient}>
      <App {...props} />
    </QueryClientProvider>
  );
}

export function ResourceApp(props: AppProps) {
  const { principal } = props;
  const key = principal
    ? JSON.stringify([principal.id, principal.roles, principal.permissions, principal.scopes])
    : String(principal);
  return (
    <HashRouter>
      <WorkspaceSession key={key} {...props} />
    </HashRouter>
  );
}
