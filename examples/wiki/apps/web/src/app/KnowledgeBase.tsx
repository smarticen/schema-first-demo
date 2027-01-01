import { ui } from "@client/pages/actions";
import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { PaperDialog } from "../components/controls";
import type { Account } from "@client/space/v1/space_pb";
import { Navigate, useLocation, useNavigate } from "react-router";
import { Application, useAppRoute, pageLink } from "@client/pages/App";
import Home from "../features/Home";
import type { PageRoute } from "@client/pages/controls";
import { can } from "@client/sdk";
import { createSpace } from "@client/space/v1/space-SpaceService_connectquery";
import { listLibrary } from "@client/wiki/v1/wiki-WikiService_connectquery";
import { extensions } from "@client/pages/views/workspace";
import { accountAccess, readPage } from "../data/api";
import { activeRead, visibleData } from "../data/queryAccess";
import { useWorkspaceAccess } from "./useWorkspaceAccess";
import {
  directoryGroups,
  libraryIndex,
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
const loadLists = () => import("../features/ReadingLists");
const ReadingLists = lazy(loadLists);
const SavePage = lazy(async () => ({ default: (await loadLists()).SavePage }));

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
  const { id: selected, mode } = route;
  const editing = mode === "create" || mode === "edit";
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
  const access = useWorkspaceAccess(user, id, section);
  const { data, changed, blocked, error, refreshInventory, visit } = access;
  const items = section === "library" ? data?.libraryDocs : undefined;
  const library = useMemo(() => libraryIndex(items), [items]);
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
    !library.byId.has(selected);
  useEffect(() => {
    if (missingDoc) void refreshInventory();
  }, [id, selected, missingDoc, refreshInventory]);

  const readingPage =
    !!data?.id && !!selected && view === "WikiPage" && !editing;
  const reading = useQuery({
    ...activeRead,
    queryKey: [...visit, "page", selected, access.retired],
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
        {ui.outline("重试", () => void access.refetch(), {
          disabled: access.isFetching,
        })}
        <a href="/">我的空间</a>
      </div>
    );
  if (!data) return <div className="empty-box">加载中…</div>;
  const scopedLink = (scope: string) =>
    pageLink(view, selected, scope, editing ? mode : undefined);
  const space = data.spaces.find((item) => item.id === id);
  if (!data.id || !space) {
    const first = data.spaces[0];
    if (first && route.scope)
      return (
        <div role="alert" className="empty-box">
          无法访问此空间
          <button onClick={() => switchSpace(first.id)}>返回</button>
        </div>
      );
    if (first) return <Navigate replace to={scopedLink(first.id)} />;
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
  const props: WorkspaceProps = {
    user,
    space,
    spaces,
    info: {
      ...data,
      library,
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
    groups: directoryGroups(data.directory),
    view,
  };
  function modal(dialog: WorkspaceDialog) {
    if (dialog.kind === "加入阅读清单") {
      return page && !page.archived ? (
        <Suspense fallback={null}>
          <SavePage {...props} page={page} close={() => open(null)} />
        </Suspense>
      ) : null;
    }
    if (dialog.kind === "管理文档") {
      return (
        <Suspense fallback={null}>
          <EditItem {...props} item={dialog.item} close={() => open(null)} />
        </Suspense>
      );
    }
    return (
      <PaperDialog
        open
        onClose={() => open(null)}
        title={dialog.kind === "新建空间" ? "新建知识空间" : dialog.kind}
        contentClassName={
          "paper-dialog flush " + (dialog.kind === "来源" ? "drawer" : "")
        }
        headerClassName="flex items-center justify-between gap-3 border-b border-solid border-(--border) px-5 py-4"
        titleClassName="text-lg font-semibold"
      >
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
      </PaperDialog>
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
  function resource(create: WorkspaceDialog, update?: WorkspaceDialog) {
    return ({ mode }: PageRoute) => {
      if ((mode === "edit" || mode === "detail") && !update) return missing;
      const form =
        mode === "create" ? create : mode === "edit" ? update : undefined;
      return (
        <>
          {settings}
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
          { kind: "新建空间" },
          selected === id ? { kind: "编辑空间", item: space } : undefined,
        ),
        Source: resource(
          { kind: "添加数据源" },
          source && { kind: "编辑来源", item: source },
        ),
      }}
      extensions={extensions({
        overview,
        settings,
        library: (
          <Library
            key={selected}
            {...props}
            fetching={access.fetchingLibrary}
          />
        ),
        reading: <ReadingLists {...props} />,
        graph: <Graph key={selected} {...props} />,
        ask: <Ask key={id + "/" + selected} {...props} />,
      })}
      layout={({ content }) => (
        <Shell {...props}>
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
