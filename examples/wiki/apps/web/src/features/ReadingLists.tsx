import { useState, type ReactNode } from "react";
import { Link } from "react-router";
import {
  createQueryOptions,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useTransport,
} from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import {
  BookOpen,
  Check,
  Circle,
  CircleCheck,
  FileText,
  ListChecks,
  ListPlus,
  LockKeyhole,
  Pencil,
  Plus,
  Trash2,
  X,
} from "lucide-react";
import { pageLink } from "@client/pages/App";
import { ui } from "@client/pages/actions";
import { errorReason } from "@client/sdk";
import {
  ReadingListPageAction as Action,
  type ReadingList,
} from "@client/wiki/v1/reading_list_pb";
import type { WikiPage } from "@client/wiki/v1/wiki_pb";
import {
  changeReadingListPage,
  createReadingList,
  deleteReadingList,
  getReadingList,
  listReadingLists,
  updateReadingList,
} from "@client/wiki/v1/wiki-WikiService_connectquery";
import { message, type WorkspaceProps } from "../app/workspace";
import { useViewDelivery } from "../app/useViewDelivery";
import {
  ConfirmModal,
  InputField,
  PageTurns,
  PaperDialog,
  submitForm,
} from "../components/controls";
import { memberWrite } from "../data/api";
import { activeRead, visibleData } from "../data/queryAccess";
import { useDirectorySearch } from "../data/useDirectorySearch";

type Reader = Pick<WorkspaceProps, "info" | "notify">;

function useLists(spaceId: string) {
  const query = useInfiniteQuery(
    listReadingLists,
    { spaceId, pageToken: "" },
    {
      ...activeRead,
      pageParamKey: "pageToken",
      getNextPageParam: (page) => page.nextPageToken || undefined,
    },
  );
  // Offset pagination can repeat a row if another tab creates a new list.
  const rows = visibleData(query)?.pages.flatMap((p) => p.readingLists);
  const lists = [...new Map(rows?.map((item) => [item.id, item])).values()];
  const more =
    query.hasNextPage &&
    ui.plain("更多清单", () => void query.fetchNextPage(), {
      disabled: query.isFetching,
    });
  const reload = () => void query.refetch();
  const status = query.error ? (
    <Retry error={query.error} reload={reload} />
  ) : (
    query.isPending && <p role="status">加载中…</p>
  );
  return { lists, more, status, reload };
}

function Retry({ error, reload }: { error: unknown; reload: () => void }) {
  return (
    <div role="alert" className="row">
      {message(error)}
      {ui.outline("重试", reload)}
    </div>
  );
}

type NameProps = Reader & {
  original?: ReadingList;
  firstPageId?: string;
  saved(list: ReadingList): void;
  stale(): void;
};

// The name and expected version come from the same edit, even after a poll.
function NameForm({
  info,
  original,
  firstPageId,
  saved,
  stale,
  notify,
}: NameProps) {
  const [title, setTitle] = useState(original?.title || "");
  const { present } = useViewDelivery();
  const options = memberWrite(info.principal.id);
  const create = useMutation(createReadingList, options);
  const update = useMutation(updateReadingList, options);
  const busy = create.isPending || update.isPending;
  const error = create.error || update.error;
  const name = title.trim();
  const tooLong = Array.from(title).length > 80;
  const submit = submitForm(() => {
    if (!name || busy || tooLong) return;
    const request = { spaceId: info.id, title: name };
    const callbacks = {
      onSuccess: present(saved),
      onError: present((error: unknown) => {
        if (
          ["READING_LIST_VERSION_CONFLICT", "READING_LIST_NOT_FOUND"].includes(
            errorReason(error),
          )
        ) {
          notify(message(error));
          stale();
        }
      }),
    };
    if (original) {
      update.mutate(
        { ...request, id: original.id, version: original.version },
        callbacks,
      );
    } else {
      create.mutate({ ...request, firstPageId }, callbacks);
    }
  });
  return (
    <form className="stack" onSubmit={submit}>
      <InputField
        autoFocus
        required
        label="清单名称"
        placeholder="例如，周末阅读"
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        disabled={busy}
      />
      {tooLong && <p role="alert">名称最多 80 个字</p>}
      {error && <p role="alert">{message(error)}</p>}
      <div className="flex justify-end">
        {ui.primary(
          original ? "保存" : firstPageId ? "创建并加入" : "创建清单",
          "submit",
          {
            disabled: busy || !name || tooLong || name === original?.title,
          },
        )}
      </div>
    </form>
  );
}

export function SavePage({
  info,
  notify,
  page,
  close,
}: Reader & { page: WikiPage; close: () => void }) {
  const { lists, more, status, reload } = useLists(info.id);
  const [creating, setCreating] = useState(false);
  const { present } = useViewDelivery();
  const change = useMutation(
    changeReadingListPage,
    memberWrite(info.principal.id),
  );
  const saved = (list: ReadingList) => {
    notify("已加入「" + list.title + "」");
    close();
  };
  function add({ id, version }: ReadingList) {
    change.mutate(
      { spaceId: info.id, id, version, pageId: page.id, action: Action.ADD },
      { onSuccess: present(saved), onError: present(reload) },
    );
  }
  return (
    <PaperDialog open title="加入阅读清单" onClose={close}>
      <div className="stack">
        <p className="row text-subtitle">
          <FileText size={16} />
          {page.title}
        </p>
        {status ||
          (creating || !lists.length ? (
            <NameForm
              {...{ info, notify, saved }}
              firstPageId={page.id}
              stale={reload}
            />
          ) : (
            <>
              <div className="reading-choices">
                {lists.map((list) => (
                  <button
                    key={list.id}
                    onClick={() => add(list)}
                    disabled={change.isPending}
                  >
                    <ListChecks size={17} />
                    <span className="truncate">{list.title}</span>
                    <Plus size={15} />
                  </button>
                ))}
                {more}
              </div>
              {change.error && <p role="alert">{message(change.error)}</p>}
              {ui.outline("新建清单", () => setCreating(true), {
                icon: Plus,
                disabled: change.isPending,
              })}
            </>
          ))}
      </div>
    </PaperDialog>
  );
}

function PagePicker({
  list,
  busy,
  add,
  close,
}: {
  list: ReadingList;
  busy: boolean;
  add(id: string): void;
  close(): void;
}) {
  const search = useDirectorySearch(list.spaceId, { limit: 12 });
  const pages = search.data?.items.filter((item) => !item.archived);
  const existing = new Set(list.pages.map((p) => p.pageId));
  return (
    <PaperDialog open onClose={close} title="添加页面">
      <div className="stack">
        <input
          className="input"
          type="search"
          aria-label="搜索页面"
          autoFocus
          placeholder="按标题或摘要搜索"
          value={search.term}
          onChange={(e) => search.change(e.target.value)}
        />
        {search.pending && <p role="status">查找中…</p>}
        {search.error && <Retry error={search.error} reload={search.retry} />}
        {pages && !pages.length && <p className="muted">没有匹配的页面</p>}
        <div className="reading-choices" key={search.page}>
          {pages?.map((p) => {
            const added = existing.has(p.id);
            return (
              <button
                key={p.id}
                onClick={() => add(p.id)}
                disabled={busy || added}
              >
                <FileText size={16} />
                <span className="truncate">{p.title}</span>
                {added ? (
                  <span className="row">
                    <Check size={14} />
                    已加入
                  </span>
                ) : (
                  <Plus size={15} />
                )}
              </button>
            );
          })}
        </div>
        {pages && (search.previous || search.next) && (
          <div className="row justify-end">
            <PageTurns previous={search.previous} next={search.next}>
              第 {search.page} 页
            </PageTurns>
          </div>
        )}
      </div>
    </PaperDialog>
  );
}

type Dialog =
  { kind: "rename" | "delete"; original: ReadingList } | { kind: "add" };

function useListDetail(spaceId: string, id?: string) {
  return useQuery(
    getReadingList,
    { spaceId, id },
    { ...activeRead, enabled: !!id },
  );
}

function Detail({
  id,
  info,
  notify,
  go,
  detail,
  refresh,
}: Reader &
  Pick<WorkspaceProps, "go"> & {
    id: string;
    detail: ReturnType<typeof useListDetail>;
    refresh(): void;
  }) {
  const [dialog, open] = useState<Dialog>();
  const [filter, select] = useState("全部");
  const { present } = useViewDelivery();
  const spaceId = info.id;
  const transport = useTransport();
  const cache = useQueryClient();
  const options = memberWrite(info.principal.id);
  const change = useMutation(changeReadingListPage, options);
  const remove = useMutation(deleteReadingList, options);
  const list = visibleData(detail);
  const close = () => open(undefined);
  function reload() {
    close();
    refresh();
    void detail.refetch();
  }
  function accept(updated: ReadingList) {
    close();
    // Keep the server-confirmed projection only in the exact active visit.
    // Never replace a later denial, a newer response or an in-flight read.
    const { queryKey } = createQueryOptions(
      getReadingList,
      { spaceId, id },
      { transport },
    );
    const current = cache.getQueryState(queryKey);
    if (current?.status !== "success") return;
    if (current.fetchStatus !== "idle" || current.data !== list) {
      void detail.refetch();
      return;
    }
    cache.setQueryData(queryKey, updated);
  }
  function failed(error: unknown) {
    notify(message(error));
    reload();
  }
  if (detail.error)
    return (
      <div className="stack">
        <Retry error={detail.error} reload={reload} />
        {ui.link("返回我的清单", () => go("reading-lists"))}
      </div>
    );
  if (!list) return <p role="status">加载中…</p>;
  const { title, pages, version } = list;
  const read = pages.filter((p) => p.read).length;
  const visible = pages.filter(
    (p) => filter === "全部" || p.read === (filter === "已读"),
  );
  const busy = detail.isFetching || change.isPending || remove.isPending;
  function modify(pageId: string, action: Action) {
    change.mutate(
      { spaceId, id, version, pageId, action },
      {
        onSuccess: present((updated) => {
          if (action === Action.ADD) select("全部");
          accept(updated);
        }),
        onError: present(failed),
      },
    );
  }
  function deleteList(original: ReadingList) {
    remove.mutate(
      { spaceId, id, version: original.version },
      {
        onSuccess: present(() => {
          refresh();
          go("reading-lists");
        }),
        onError: present(failed),
      },
    );
  }
  return (
    <section className="reading-detail" aria-label="清单内容">
      <div className="reading-heading">
        <h2 className="min-w-0 wrap-anywhere">{title}</h2>
        {ui.icon(null, () => open({ kind: "rename", original: list }), {
          icon: Pencil,
          title: "重命名",
          "aria-label": "重命名清单",
          disabled: busy,
        })}
        {ui.icon(null, () => open({ kind: "delete", original: list }), {
          icon: Trash2,
          title: "删除清单",
          "aria-label": "删除清单",
          disabled: busy,
        })}
      </div>
      {pages.length > 0 && (
        <div className="reading-progress">
          <progress value={read} max={pages.length} aria-label="阅读进度" />
          <span>
            已读 {read} / {pages.length}
          </span>
        </div>
      )}
      <div className="bar reading-tools">
        <div className="row gap-xs" role="group" aria-label="阅读状态">
          {["全部", "未读", "已读"].map((state) => (
            <button
              key={state}
              aria-pressed={state === filter}
              onClick={() => select(state)}
            >
              {state}
            </button>
          ))}
        </div>
        {ui.outline("添加页面", () => open({ kind: "add" }), {
          icon: ListPlus,
          disabled: busy,
        })}
      </div>
      {!visible.length && (
        <div className="reading-empty">
          <BookOpen size={32} strokeWidth={1.4} />
          <p>
            {!pages.length
              ? "还没有页面"
              : filter === "未读"
                ? "全部读完了"
                : "还没有已读页面"}
          </p>
        </div>
      )}
      <ul>
        {visible.map((p) => (
          <li key={p.pageId} className="reading-row" data-read={p.read}>
            <button
              role="checkbox"
              aria-checked={p.read}
              disabled={busy}
              aria-label={p.title}
              title={p.read ? "标为未读" : "标为已读"}
              onClick={() =>
                modify(p.pageId, p.read ? Action.MARK_UNREAD : Action.MARK_READ)
              }
            >
              {p.read ? <CircleCheck size={19} /> : <Circle size={19} />}
            </button>
            <Link to={pageLink("WikiPage", p.pageKey, spaceId)}>{p.title}</Link>
            {ui.icon(null, () => modify(p.pageId, Action.REMOVE), {
              icon: X,
              title: "移出清单",
              "aria-label": "移出清单：" + p.title,
              disabled: busy,
            })}
          </li>
        ))}
      </ul>
      {dialog?.kind === "add" && (
        <PagePicker
          list={list}
          busy={busy}
          add={(id) => modify(id, Action.ADD)}
          close={close}
        />
      )}
      {dialog?.kind === "rename" && (
        <PaperDialog open title="重命名清单" onClose={close}>
          <NameForm
            {...{ info, notify }}
            original={dialog.original}
            stale={reload}
            saved={(list) => {
              accept(list);
              refresh();
            }}
          />
        </PaperDialog>
      )}
      {dialog?.kind === "delete" && (
        <ConfirmModal
          open
          title="删除清单？"
          onClose={close}
          name={
            <>
              「{dialog.original.title}」和阅读进度将被删除。知识库页面会保留。
            </>
          }
          action="删除"
          onConfirm={() => deleteList(dialog.original)}
        />
      )}
    </section>
  );
}

export default function ReadingLists({
  info,
  notify,
  selected,
  go,
}: WorkspaceProps) {
  const [creating, create] = useState(false);
  const { lists, more, status, reload } = useLists(info.id);
  const id = status ? undefined : selected || lists[0]?.id;
  const detail = useListDetail(info.id, id);
  const current = visibleData(detail);
  // A bookmarked list might be outside the loaded pages. Show it once,
  // without requesting the intervening pages just to locate its title.
  const index =
    current && !lists.some((list) => list.id === current.id)
      ? [current, ...lists]
      : lists;
  function created(list: ReadingList) {
    create(false);
    reload();
    go("reading-lists", list.id);
  }
  const content: ReactNode = id ? (
    <div className="reading-layout">
      <nav aria-label="我的清单" className="reading-index">
        {index.map((list) => (
          <Link
            key={list.id}
            title={list.title}
            to={pageLink("reading-lists", list.id, info.id)}
            aria-current={list.id === id ? "page" : undefined}
          >
            <ListChecks size={17} />
            <span className="truncate">{list.title}</span>
          </Link>
        ))}
        {more}
      </nav>
      <Detail key={id} {...{ id, info, notify, go, detail }} refresh={reload} />
    </div>
  ) : (
    <div className="reading-empty reading-start">
      <ListChecks size={36} strokeWidth={1.5} />
      <h2>创建第一份阅读清单</h2>
      <p>收集想读的页面，随时标记阅读进度。</p>
      {ui.primary("新建清单", () => create(true), { icon: Plus })}
    </div>
  );
  return (
    <div className="wide-container reading-lists">
      <div className="bar reading-header">
        <div className="row">
          <h1>阅读清单</h1>
          <span className="row text-quiet text-detail gap-tight">
            <LockKeyhole size={13} />
            仅自己可见
          </span>
        </div>
        {!status &&
          id &&
          ui.primary("新建清单", () => create(true), { icon: Plus })}
      </div>
      {status || content}
      {creating && !status && (
        <PaperDialog open title="新建清单" onClose={() => create(false)}>
          <NameForm {...{ info, notify }} saved={created} stale={reload} />
        </PaperDialog>
      )}
    </div>
  );
}
