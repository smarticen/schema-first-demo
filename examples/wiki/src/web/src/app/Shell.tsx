import { Profile } from "../features/Accounts";

import { useState, useEffect, type ReactNode } from "react";
import { Collapsible } from "radix-ui";
import { Link } from "react-router";
import { pageLink, type NavigationEntry } from "@gen/pages/App";
import { createSpace } from "@gen/space/v1/space-SpaceService_connectquery";
import { createWikiPage } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { settingsTabs, type WorkspaceProps, type Group } from "./workspace";
import {
  Plus,
  ChevronRight,
  Search,
  Settings,
  Moon,
  Sun,
  Menu,
  Link2,
  BookOpen,
  FileText,
  Network,
} from "lucide-react";
import { stamp } from "../data/api";
export default function Shell({
  user,
  notify,
  space,
  spaces,
  go,
  edit,
  view,
  selected,
  page,
  groups,
  info,
  open,
  navigation,
  switchSpace,
  children,
}: WorkspaceProps & {
  navigation: readonly NavigationEntry[];
  children: ReactNode;
}) {
  const [mobile, menu] = useState(false),
    [dark, theme] = useState(localStorage.wikiTheme === "dark");
  useEffect(() => {
    document.body.dataset.theme = localStorage.wikiTheme = dark
      ? "dark"
      : "light";
  }, [dark]);
  useEffect(() => menu(false), [view, selected, space.id]);
  const entry = (name: string) => navigation.find((item) => item.name === name);
  const tabs = settingsTabs(navigation);
  const current = entry(view);
  const settings = tabs[0];
  const sync = entry("refresh") || entry("members");
  const search = entry("ask");
  const home = entry("WikiPage");
  const docsHome = entry("library");
  const overview = entry("overview");
  const extras = navigation.filter(
    (item) =>
      !tabs.includes(item) &&
      !["WikiPage", "overview", "library", "graph", "ask"].includes(item.name),
  );
  useEffect(() => {
    if (!search) return;
    function shortcut(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        go("ask");
      }
    }
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, [search, go]);
  const library = view === "library",
    reading = view === "WikiPage" && current ? page : undefined,
    group = groups.find((item) => item.id === page?.typeId);
  const docs = reading
    ? [...new Set(reading.sourceRefs.map((ref) => ref.split("#")[0] ?? ref))]
    : [];
  return (
    <div className="shell">
      <div
        className={"mobile-backdrop " + (mobile ? "open" : "")}
        onClick={() => menu(false)}
      />
      <aside className={"sidebar " + (mobile ? "open" : "")}>
        <div className="sidebar-top">
          <div className="space-row">
            <div className="space-picker">
              <div className="space-avatar">{space.name[0]}</div>
              <select
                className="space-select"
                aria-label="切换知识空间"
                value={space.id}
                onChange={(event) => switchSpace(event.target.value)}
              >
                {spaces.map((item) => (
                  <option value={item.id} key={item.id}>
                    {item.name}
                  </option>
                ))}
              </select>
            </div>
            {info.can(createSpace) && (
              <button
                className="icon-btn"
                title="新建空间"
                onClick={() => edit("Space")}
              >
                <Plus size={16} />
              </button>
            )}
          </div>
          {search && (
            <Link
              className="quick-search-btn"
              to={search.href}
              aria-current={current === search ? "page" : undefined}
            >
              <Search size={14} />
              <span>{search.title}...</span>
              <span className="kbd">⌘K</span>
            </Link>
          )}
          <div className="mode-switch" role="group" aria-label="浏览模式">
            {home && (
              <Link
                aria-current={!library ? "page" : undefined}
                className={"mode-switch-btn " + (!library ? "active" : "")}
                to={home.href}
              >
                Wiki
              </Link>
            )}
            {docsHome && (
              <Link
                aria-current={library ? "page" : undefined}
                className={"mode-switch-btn " + (library ? "active" : "")}
                to={docsHome.href}
              >
                {docsHome.title}
              </Link>
            )}
          </div>
        </div>
        <nav className="sidebar-tree" key={space.id}>
          {library && docsHome ? (
            <>
              <Link className="nav-btn" to={docsHome.href}>
                <BookOpen size={15} />
                全部文档
              </Link>
              {info.libraryDocs.map((item) => (
                <Link
                  className={
                    "tree-item root-child " +
                    (selected === item.id ? "active" : "")
                  }
                  key={item.id}
                  to={pageLink("library", item.id, space.id)}
                >
                  <FileText size={14} />
                  <span className="truncate">{item.title}</span>
                </Link>
              ))}
            </>
          ) : (
            home &&
            overview && (
              <>
                <Link className="nav-btn" to={overview.href}>
                  <BookOpen size={16} />
                  {overview.title}
                  <span className="dir-count ml-auto">{info.pages.length}</span>
                </Link>
                {groups.map((item) => (
                  <Branch
                    key={item.id}
                    item={item}
                    active={reading?.id}
                    go={go}
                  />
                ))}
              </>
            )
          )}
          {extras.map((item) => (
            <Link
              key={item.name}
              className="nav-btn"
              to={item.href}
              aria-current={item === current ? "page" : undefined}
            >
              {item.title}
            </Link>
          ))}
        </nav>
        <Profile {...{ user, open, notify }} />
        <div className="sidebar-bottom-nav">
          {settings && (
            <Link
              className="nav-btn"
              aria-current={
                current && tabs.includes(current) ? "page" : undefined
              }
              to={settings.href}
            >
              <Settings size={15} />
              空间设置
            </Link>
          )}
        </div>
        <div className="sidebar-footer">
          {sync && (
            <Link className="sync-pill" to={sync.href}>
              <span className="dot bg-(--ok)" />
              {info.runs[0] ? stamp(info.runs[0].startedAt) : "暂无更新"}
            </Link>
          )}
          <button
            className="icon-btn"
            title="切换主题"
            onClick={() => theme(!dark)}
          >
            {dark ? <Sun size={16} /> : <Moon size={16} />}
          </button>
        </div>
      </aside>
      <div className="canvas">
        <header className="topbar">
          <button
            className="icon-btn mobile-only"
            aria-label="打开菜单"
            onClick={() => menu(true)}
          >
            <Menu size={18} />
          </button>
          <div className="breadcrumb truncate">
            <span>{space.name}</span> /{" "}
            {reading ? (
              <>
                <button onClick={() => go("overview")}>Wiki 总览</button> /{" "}
                <button onClick={() => go("overview", group?.id)}>
                  {group?.name}
                </button>{" "}
                / <strong className="truncate">{reading.title}</strong>
              </>
            ) : (
              <strong>
                {current && tabs.includes(current)
                  ? "空间设置"
                  : current?.title}
              </strong>
            )}
          </div>
          <div className="topbar-actions">
            {reading && (
              <>
                {entry("graph") && (
                  <button
                    className="btn btn-outline btn-sm"
                    onClick={() => go("graph", reading.id)}
                  >
                    <Network size={15} />
                    关系图
                  </button>
                )}
                <button
                  className="btn btn-outline btn-sm"
                  onClick={() => open({ kind: "来源", docs })}
                >
                  <Link2 size={14} />
                  来源 ({docs.length})
                </button>
              </>
            )}
            {info.can(createWikiPage) && (
              <button
                title="新建页面"
                className="icon-btn"
                onClick={() => edit("WikiPage")}
              >
                <Plus size={16} />
              </button>
            )}
          </div>
        </header>
        <main className="min-w-0 flex-1">{children}</main>
      </div>
    </div>
  );
}
function Branch({
  item,
  active,
  go,
}: {
  item: Group;
  active?: string;
  go: WorkspaceProps["go"];
}) {
  return (
    <Collapsible.Root className="dir-node" defaultOpen>
      <div className="dir-row">
        <Collapsible.Trigger className="dir-caret" aria-label={item.name}>
          <ChevronRight size={13} />
        </Collapsible.Trigger>
        <button
          className="dir-btn branch"
          onClick={() => go("overview", item.id)}
        >
          {item.name}
        </button>
        <span className="dir-count">{item.items.length}</span>
      </div>
      <Collapsible.Content className="dir-children">
        {item.items.slice(0, 8).map((entry) => (
          <div
            key={entry.id}
            className={"dir-row " + (active === entry.id ? "active" : "")}
          >
            <button
              className="dir-btn"
              title={entry.title}
              onClick={() => go("WikiPage", entry.id)}
            >
              <FileText size={14} className="dir-ico" />
              <span className="truncate">{entry.title}</span>
            </button>
          </div>
        ))}
        {item.items.length > 8 && (
          <button className="more" onClick={() => go("overview", item.id)}>
            查看全部 {item.items.length} 篇 →
          </button>
        )}
      </Collapsible.Content>
    </Collapsible.Root>
  );
}
