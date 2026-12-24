import { Profile } from "./Accounts";

import React, { useState, useEffect } from "react";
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
import { stamp } from "./api";
export default function Shell({
  user,
  refresh,
  notify,
  space,
  spaces,
  go,
  view,
  selected,
  page,
  groups,
  info,
  open,
  settings,
  switchSpace,
  children,
}) {
  const [mobile, menu] = useState(false),
    [dark, theme] = useState(localStorage.wikiTheme === "dark");
  useEffect(() => {
    document.body.dataset.theme = localStorage.wikiTheme = dark
      ? "dark"
      : "light";
  }, [dark]);
  useEffect(() => menu(false), [view, selected, space.id]);
  const library = view === "library",
    reading = view === "wiki" && page,
    group = groups.find((item) => item.id === page?.typeId);
  const docs = reading
    ? [...new Set((page.source_refs || []).map((ref) => ref.split("#")[0]))]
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
            <button
              className="icon-btn"
              title="新建空间"
              onClick={() => open({ kind: "新建空间" })}
            >
              <Plus size={16} />
            </button>
          </div>
          <button className="quick-search-btn" onClick={() => go("ask")}>
            <Search size={14} />
            <span>搜索或提问...</span>
            <span className="kbd">⌘K</span>
          </button>
          <div className="mode-switch" role="tablist">
            <button
              className={"mode-switch-btn " + (!library ? "active" : "")}
              onClick={() => go("wiki", page?.id)}
            >
              Wiki
            </button>
            <button
              className={"mode-switch-btn " + (library ? "active" : "")}
              onClick={() => go("library")}
            >
              文档库
            </button>
          </div>
        </div>
        <nav className="sidebar-tree" key={space.id}>
          {library ? (
            <>
              <button className="nav-btn" onClick={() => go("library")}>
                <BookOpen size={15} />
                全部文档
              </button>
              {(info.libraryDocs || info.sources).map((item) => (
                <button
                  className={
                    "tree-item root-child " +
                    (selected === item.id ? "active" : "")
                  }
                  key={item.id}
                  onClick={() => go("library", item.id)}
                >
                  <FileText size={14} />
                  <span className="truncate">{item.title || item.name}</span>
                </button>
              ))}
            </>
          ) : (
            <>
              <button className="nav-btn" onClick={() => go("overview")}>
                <BookOpen size={16} />
                Wiki 总览
                <span className="dir-count push">{info.pages.length}</span>
              </button>
              {groups.map((item) => (
                <Branch
                  key={item.id}
                  item={item}
                  active={reading?.id}
                  go={go}
                />
              ))}
            </>
          )}
        </nav>
        <Profile {...{ user, open, notify }} />
        <div className="sidebar-bottom-nav">
          <button
            className="nav-btn"
            aria-current={view === "settings" ? "page" : undefined}
            onClick={() => settings(info.manage ? "数据源" : "空间成员")}
          >
            <Settings size={15} />
            空间设置
          </button>
        </div>
        <div className="sidebar-footer">
          <button className="sync-pill" onClick={() => settings("自动更新")}>
            <span className="dot" style={{ background: "var(--ok)" }} />
            {info.runs[0] ? stamp(info.runs[0].started_at) : "暂无更新"}
          </button>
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
                / <strong className="truncate">{page.title}</strong>
              </>
            ) : (
              <strong>
                {
                  {
                    library: "文档库",
                    settings: "空间设置",
                    ask: "搜索或提问",
                    overview: "Wiki 总览",
                    wiki: "Wiki",
                    graph: "关系图",
                  }[view]
                }
              </strong>
            )}
          </div>
          <div className="topbar-actions">
            {reading && (
              <>
                <button
                  className="btn btn-outline btn-sm"
                  onClick={() => go("graph", page.id)}
                >
                  <Network size={15} />
                  关系图
                </button>
                <button
                  className="btn btn-outline btn-sm"
                  onClick={() => open({ kind: "来源", docs })}
                >
                  <Link2 size={14} />
                  来源 ({docs.length})
                </button>
              </>
            )}
            {info.canEdit && (
              <button
                title="新建页面"
                className="icon-btn"
                onClick={() => open({ kind: "新建页面" })}
              >
                <Plus size={16} />
              </button>
            )}
          </div>
        </header>
        <main style={{ flex: 1, minWidth: 0 }}>{children}</main>
      </div>
    </div>
  );
}
function Branch({ item, active, go }) {
  const [expanded, toggle] = useState(true);
  return (
    <div className="dir-node">
      <div className="dir-row">
        <button
          aria-expanded={expanded}
          className="dir-caret"
          onClick={() => toggle(!expanded)}
        >
          <ChevronRight size={13} />
        </button>
        <button
          className="dir-btn branch"
          onClick={() => go("overview", item.id)}
        >
          {item.name}
        </button>
        <span className="dir-count">{item.items.length}</span>
      </div>
      {expanded && (
        <div className="dir-children">
          {item.items.slice(0, 8).map((entry) => (
            <div
              key={entry.id}
              className={"dir-row " + (active === entry.id ? "active" : "")}
            >
              <button
                className="dir-btn"
                title={entry.title}
                onClick={() => go("wiki", entry.id)}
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
        </div>
      )}
    </div>
  );
}
