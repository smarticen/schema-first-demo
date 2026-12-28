import { lazy, useEffect, useState, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Code, ConnectError } from "@connectrpc/connect";
import { Dialog } from "radix-ui";
import { X } from "lucide-react";
import type { Account } from "@gen/space/v1/space_pb";
import { Navigate, useLocation, useNavigate } from "react-router";
import { Application, useAppRoute, pageLink } from "@gen/pages/App";
import { SourceDetail } from "@gen/pages/Source";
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
import { accountAccess, load } from "../data/api";
import {
  message,
  type WorkspaceDialog,
  type WorkspaceProps,
} from "./workspace";
import { ChangeSecret } from "../features/Accounts";
import { Reader, Overview, Ask } from "../features/Reader";
import { Preferences, Editor } from "../features/Manage";
import Shell from "./Shell";
import NewSpace from "../features/NewSpace";

const Library = lazy(() => import("../features/Library"));
const Graph = lazy(() => import("../features/Graph"));

export function Workspace({ user }: { user: Account }) {
  const route = useAppRoute();
  const navigate = useNavigate();
  const { state } = useLocation();
  const legacy = new URLSearchParams(location.hash.slice(1));
  const id =
    route.scope ||
    legacy.get("space") ||
    localStorage.getItem("spaceWikiID") ||
    "";
  const view = route.name || "WikiPage";
  const selected = route.id;
  const editing = route.mode === "create" || route.mode === "edit";
  const [extra, show] = useState<WorkspaceDialog | null>(null);
  const [notice, notify] = useState("");
  const cache = useQueryClient();
  const { data, error, refetch } = useQuery({
    queryKey: ["workspace", user.email, id],
    queryFn: ({ signal }) => load(user, id, signal),
    gcTime: 0,
    retry: false,
  });

  function refresh() {
    void cache.invalidateQueries({ queryKey: ["workspace", user.email] });
  }
  function go(next: string, item = "") {
    route.go(next, item, id, editing);
    show(null);
  }
  const edit: WorkspaceProps["edit"] = (name, item) => {
    void navigate(pageLink(name, item, id, item ? "edit" : "create"), {
      state: { fromWorkspace: true },
    });
  };
  function open(dialog: WorkspaceDialog | null) {
    if (!dialog && editing && !extra) {
      if (state?.fromWorkspace) void navigate(-1);
      else route.go(view, view === "WikiPage" ? selected : "", id, true);
    }
    show(dialog);
  }
  function switchSpace(key: string) {
    localStorage.setItem("spaceWikiID", key);
    route.go("WikiPage", "", key, editing);
    show(null);
  }
  useEffect(() => {
    if (data?.id) localStorage.setItem("spaceWikiID", data.id);
    show(null);
    window.scrollTo(0, 0);
  }, [view, selected, id, route.mode, data?.id]);
  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => notify(""), 4200);
    return () => window.clearTimeout(timer);
  }, [notice]);
  if (
    error &&
    (!data || ConnectError.from(error).code === Code.PermissionDenied)
  )
    return (
      <div role="alert" className="empty-box">
        {message(error)}
        <button className="btn btn-outline" onClick={() => void refetch()}>
          重试
        </button>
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

  const { spaces, pages, schemas, principal } = data;
  const page =
    view === "WikiPage" && selected
      ? pages.find((item) => item.id === selected)
      : pages.at(0);
  const groups = [...schemas, { title: "其他页面", id: "pages" }]
    .map(({ title, id }) => ({
      name: title,
      id,
      items: pages.filter((item) => item.typeId === id),
    }))
    .filter((group) => group.items.length);
  const props: WorkspaceProps = {
    user,
    space,
    spaces,
    info: { ...data, user, can: (method) => can(method, principal, id) },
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
    return (
      <Dialog.Root
        open
        onOpenChange={(next) => {
          if (!next) open(null);
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-60 bg-black/40 backdrop-blur-xs" />
          <Dialog.Content
            aria-describedby={undefined}
            className="fixed top-1/2 left-1/2 z-70 max-h-[90dvh] w-[min(600px,94vw)] -translate-1/2 overflow-auto overscroll-contain rounded-2xl bg-(--bg-card) shadow-(--shadow-modal)"
          >
            <div className="flex items-center justify-between gap-3 border-b border-solid border-(--border) px-5 py-4">
              <Dialog.Title className="text-lg font-semibold">
                {dialog.kind === "新建空间" ? "新建知识空间" : dialog.kind}
              </Dialog.Title>
              <Dialog.Close aria-label="关闭" className="icon-btn">
                <X size={16} />
              </Dialog.Close>
            </div>
            <div className="flex max-h-[70dvh] flex-col gap-4 overflow-auto p-5">
              {dialog.kind === "新建空间" ? (
                <NewSpace {...props} />
              ) : dialog.kind === "修改密码" ? (
                <ChangeSecret />
              ) : (
                <Editor {...props} dialog={dialog} />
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
    <div className="empty-box">页面不存在</div>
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
        WikiPage: resource(
          reader,
          { kind: "新建页面" },
          page && { kind: "编辑页面", item: page },
        ),
        Space: resource(
          selected && selected !== id ? missing : settings,
          { kind: "新建空间" },
          selected === id ? { kind: "编辑空间", item: space } : undefined,
        ),
        Source: resource(
          route.mode === "detail" ? (
            source ? (
              <SourceDetail value={source} />
            ) : (
              missing
            )
          ) : (
            settings
          ),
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
          element: <Library key={selected} {...props} />,
        },
        {
          name: "graph",
          title: "关系图",
          method: spaceGraph,
          element: <Graph key={selected} {...props} />,
        },
        {
          name: "ask",
          title: "搜索或提问",
          method: searchKnowledge,
          element: <Ask {...props} />,
        },
        {
          name: "blueprints",
          title: "页面蓝图",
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
        <Shell {...props} navigation={navigation}>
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
