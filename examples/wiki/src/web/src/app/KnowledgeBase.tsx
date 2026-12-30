import { lazy, Suspense, useEffect, useState, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Dialog } from "radix-ui";
import { X } from "lucide-react";
import type { Account } from "@gen/space/v1/space_pb";
import { Navigate, useLocation, useNavigate } from "react-router";
import { Application, useAppRoute, pageLink } from "@gen/pages/App";
import Home from "../features/Home";
import type { PageRoute } from "@gen/pages/controls";
import { can } from "@gen/sdk";
import {
  createSpace,
  issueAgentToken,
  listMembers,
} from "@gen/space/v1/space-SpaceService_connectquery";
import {
  listLibrary,
  listWikiPages,
  spaceGraph,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { searchKnowledge } from "@gen/retrieval/v1/retrieval-RetrievalService_connectquery";
import { triggerRefresh } from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import { createMetaSchema } from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import { accountAccess, directoryPage, readPage } from "../data/api";
import { activeRead, visibleData } from "../data/queryAccess";
import { useWorkspaceAccess } from "./useWorkspaceAccess";
import {
  message,
  type WorkspaceDialog,
  type WorkspaceProps,
} from "./workspace";
import { ChangeSecret } from "../features/Accounts";
import Shell from "./Shell";
import { useRunProgress } from "./useRunProgress";
import { useViewDelivery } from "./useViewDelivery";
import NewSpace from "../features/NewSpace";

const Reader = lazy(async () => ({
  default: (await import("../features/Reader")).Reader,
}));
const Overview = lazy(async () => ({
  default: (await import("../features/Directory")).Overview,
}));
const Ask = lazy(async () => ({
  default: (await import("../features/Search")).Ask,
}));
const Preferences = lazy(async () => ({
  default: (await import("../features/Manage")).Preferences,
}));
const Editor = lazy(async () => ({
  default: (await import("../features/Manage")).Editor,
}));
const loadLibrary = () => import("../features/Library");
const EditItem = lazy(async () => ({
  default: (await loadLibrary()).EditItem,
}));
const Library = lazy(loadLibrary);
const Graph = lazy(() => import("../features/Graph"));

export function Workspace({ user }: { user: Account }) {
  const { pathname, hash } = useLocation();
  const route = useAppRoute();
  if (pathname === "/" && !hash) return <Home user={user} />;
  const legacy = new URLSearchParams(location.hash.slice(1));
  const id =
    route.scope ||
    legacy.get("space") ||
    localStorage.getItem("spaceWikiID") ||
    "";
  // Account changes already remount Workspace. Give every new space a
  // clean set of notices, dialogs and callbacks, including history visits.
  return <OpenSpace key={id} {...{ user, id, route, legacy }} />;
}

function OpenSpace({
  user,
  id,
  route,
  legacy,
}: {
  user: Account;
  id: string;
  route: ReturnType<typeof useAppRoute>;
  legacy: URLSearchParams;
}) {
  const navigate = useNavigate();
  const { state } = useLocation();
  const view = route.name || "WikiPage";
  const selected = route.id;
  const editing = route.mode === "create" || route.mode === "edit";
  const [extra, show] = useState<WorkspaceDialog | null>(null);
  const [notice, setNotice] = useState("");
  const { present } = useViewDelivery(extra);
  const notify = present((text: string) => setNotice(text));
  const cache = useQueryClient();
  const section = ["Source", "ask", "graph", "governance", "library"].includes(
    view,
  )
    ? view
    : "WikiPage";
  const {
    data,
    changed,
    blocked,
    retired,
    error,
    refetch,
    isFetching,
    refreshInventory,
    fetchingLibrary,
    visit,
  } = useWorkspaceAccess(user, id, section);
  useEffect(() => {
    // A direct document link needs Yjs and the editor. Fetch the module
    // alongside the workspace, leaving all data access behind the role check.
    // React.lazy owns error handling when this route actually renders.
    if (section === "library") void loadLibrary().catch(() => undefined);
  }, [section]);
  useEffect(() => {
    if (changed || blocked) show(null);
  }, [changed, blocked]);
  const progress = useRunProgress(data, visit, view === "refresh");

  // A teammate can paste a link to a just-created document while this tab
  // already has a directory. Consult the server once for a missing selection.
  const missingDoc =
    !!data?.id &&
    section === "library" &&
    can(listLibrary, data.principal, id) &&
    !!selected &&
    !data.libraryDocs.some((i) => i.id === selected);
  useEffect(() => {
    if (missingDoc) void refreshInventory();
  }, [id, selected, missingDoc, refreshInventory]);

  const readingPage =
    !!data?.id && !!selected && view === "WikiPage" && !editing;
  const reading = useQuery({
    ...activeRead,
    queryKey: [...visit, "page", selected, retired],
    queryFn: ({ signal }) => readPage(id, selected, signal),
    enabled: readingPage,
  });
  const refresh = present(() => {
    progress.reload();
    void cache.invalidateQueries({ queryKey: ["workspace", user.email, id] });
  });
  const go = present((next: string, item: string = "") => {
    route.go(next, item, id, editing);
    show(null);
  });
  const edit = present<Parameters<WorkspaceProps["edit"]>>((name, item) => {
    void navigate(pageLink(name, item, id, item ? "edit" : "create"), {
      state: { fromWorkspace: true },
    });
  });
  const open = present((dialog: WorkspaceDialog | null) => {
    if (!dialog && editing && !extra) {
      if (state?.fromWorkspace) void navigate(-1);
      else route.go(view, view === "WikiPage" ? selected : "", id, true);
    }
    show(dialog);
  });
  const switchSpace = present((key: string, next: string = "WikiPage") => {
    if (!key) {
      void navigate("/");
      return;
    }
    route.go(next, "", key, editing);
    show(null);
  });
  useEffect(() => {
    // Persist a switch only after any unsaved-blueprint prompt is accepted.
    if (data?.id) localStorage.setItem("spaceWikiID", data.id);
    show(null);
    window.scrollTo(0, 0);
  }, [view, selected, id, route.mode, data?.id]);
  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(""), 4200);
    return () => window.clearTimeout(timer);
  }, [notice]);
  if (blocked || (error && !data))
    return (
      <div role="alert" className="empty-box">
        {error ? message(error) : "权限已变化，正在核对当前空间…"}
        <button
          className="btn btn-outline"
          disabled={isFetching}
          onClick={() => void refetch()}
        >
          重试
        </button>
        <a href="/">我的空间</a>
      </div>
    );
  if (!data) return <div className="empty-box">加载中…</div>;
  function scopedLink(scope: string) {
    return pageLink(
      view,
      selected,
      scope,
      route.mode === "edit" || route.mode === "create" ? route.mode : undefined,
    );
  }
  const space = data.spaces.find((item) => item.id === id);
  if (!data.id || !space) {
    if (data.spaces.length && route.scope)
      return (
        <div role="alert" className="empty-box">
          无法访问此空间
          <button onClick={() => switchSpace(data.spaces[0]!.id)}>返回</button>
        </div>
      );
    if (data.spaces.length)
      return <Navigate replace to={scopedLink(data.spaces[0]!.id)} />;
    return (
      <div className="empty-box">
        {can(createSpace, accountAccess(user)) ? (
          <NewSpace {...{ switchSpace, refresh, open, notify }} />
        ) : (
          "暂无空间"
        )}
      </div>
    );
  }
  if (legacy.has("doc"))
    return (
      <Navigate replace to={pageLink("library", legacy.get("doc") ?? "", id)} />
    );
  if (!route.scope && route.valid)
    return <Navigate replace to={scopedLink(id)} />;

  const { spaces, principal } = data;
  const page = visibleData(reading, readingPage);
  const groups = data.directory.groups
    .map((g) => ({
      id: g.schemaId || "sources",
      key: g.schemaKey,
      name: g.title,
      count: g.count,
      items: g.recent.map(directoryPage),
    }))
    .sort((a, b) => a.name.localeCompare(b.name, "zh-CN"));
  const props: WorkspaceProps = {
    user,
    space,
    spaces,
    info: {
      ...data,
      runs: progress.runs ?? data.runs,
      progressError: progress.error,
      user,
      can: (method) => can(method, principal, id),
    },
    page,
    go,
    edit,
    open,
    refresh,
    switchSpace,
    notify,
    selected,
    groups,
    view,
  };
  function modal(dialog: WorkspaceDialog) {
    if (dialog.kind === "管理文档") {
      return (
        <Suspense fallback={null}>
          <EditItem {...props} item={dialog.item} close={() => open(null)} />
        </Suspense>
      );
    }
    return (
      <Dialog.Root
        open
        onOpenChange={(next) => {
          if (!next) open(null);
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="scrim" />
          <Dialog.Content
            aria-describedby={undefined}
            className={
              "paper-dialog flush " + (dialog.kind === "来源" ? "drawer" : "")
            }
          >
            <div className="flex items-center justify-between gap-3 border-b border-solid border-(--border) px-5 py-4">
              <Dialog.Title className="text-lg font-semibold">
                {dialog.kind === "新建空间" ? "新建知识空间" : dialog.kind}
              </Dialog.Title>
              <Dialog.Close aria-label="关闭" className="icon-btn">
                <X size={16} />
              </Dialog.Close>
            </div>
            <div className="dialog-inner">
              {dialog.kind === "新建空间" ? (
                <NewSpace {...props} />
              ) : dialog.kind === "修改密码" ? (
                <ChangeSecret />
              ) : (
                <Suspense fallback={<p role="status">加载中…</p>}>
                  <Editor {...props} dialog={dialog} />
                </Suspense>
              )}
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    );
  }
  const settings = <Preferences {...props} />;
  const overview = <Overview {...props} />;
  const reader = page ? (
    <Reader key={page.id} {...props} page={page} />
  ) : selected ? (
    <div className="empty-box">
      {reading.isPending ? "正在读取页面…" : message(reading.error)}
      <button onClick={() => go("WikiPage")}>返回目录</button>
    </div>
  ) : (
    overview
  );

  const source = data.sources.find((item) => item.id === selected);
  const missing = <p role="alert">记录不存在</p>;
  function resource(
    base: ReactNode,
    create: WorkspaceDialog,
    update?: WorkspaceDialog,
  ) {
    return ({ mode }: PageRoute) => {
      if (mode === "edit" && !update) return missing;
      const form =
        mode === "create" ? create : mode === "edit" ? update : undefined;
      return (
        <>
          {base}
          {form && modal(form)}
        </>
      );
    };
  }

  return (
    <Application
      principal={principal}
      scope={id}
      home="WikiPage"
      views={{
        WikiPage: reader,
        Space: resource(
          selected && selected !== id ? missing : settings,
          { kind: "新建空间" },
          selected === id ? { kind: "编辑空间", item: space } : undefined,
        ),
        Source: resource(
          route.mode === "detail" ? (source ? settings : missing) : settings,
          { kind: "添加数据源" },
          source && { kind: "编辑来源", item: source },
        ),
      }}
      extensions={[
        {
          name: "overview",
          title: "Wiki 总览",
          method: listWikiPages,
          element: overview,
        },
        {
          name: "library",
          title: "文档库",
          method: listLibrary,
          element: (
            <Library key={selected} {...props} fetching={fetchingLibrary} />
          ),
        },
        {
          name: "graph",
          title: "关系图",
          method: spaceGraph,
          element: <Graph key={selected} {...props} />,
        },
        {
          name: "ask",
          title: "搜索",
          method: searchKnowledge,
          element: <Ask key={id + "/" + selected} {...props} />,
        },
        {
          name: "blueprints",
          title: "页面蓝图",
          method: createMetaSchema,
          element: settings,
        },
        {
          name: "governance",
          title: "知识治理",
          method: createMetaSchema,
          element: settings,
        },
        {
          name: "refresh",
          title: "自动更新",
          method: triggerRefresh,
          element: settings,
        },
        {
          name: "tokens",
          title: "Agent 接入",
          method: issueAgentToken,
          element: settings,
        },
        {
          name: "members",
          title: "空间成员",
          method: listMembers,
          element: settings,
        },
      ]}
      layout={({ navigation, content }) => (
        <Shell key={id} {...props} navigation={navigation}>
          {content}
          {extra && modal(extra)}
          {(notice || error) && (
            <div role="alert" className="message">
              {notice || message(error)}
            </div>
          )}
        </Shell>
      )}
    />
  );
}
