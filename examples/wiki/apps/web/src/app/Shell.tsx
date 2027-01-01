import { guarded, item as menuItem, Popup, ui } from "@client/pages/actions";
import { useState, useEffect, useEffectEvent, type ReactNode } from "react";
import { DropdownMenu as Menu } from "radix-ui";
import { Link, useNavigate } from "react-router";
import { pageLink, useAppNavigation } from "@client/pages/App";
import { PageTree, LibraryTree } from "./DirectoryTree";
import {
  Archive,
  ArrowLeft,
  ArrowRight,
  BookOpen,
  Check,
  ChevronsLeft,
  ChevronsUpDown,
  Ellipsis,
  Files,
  Folder,
  Home,
  Image as ImageIcon,
  Library,
  Link2,
  ListChecks,
  ListPlus,
  Menu as Bars,
  Network,
  PanelLeft,
  Plus,
  Search,
  Settings,
  TextSearch,
  type LucideIcon,
} from "lucide-react";
import { settingsTabs, type WorkspaceProps } from "./workspace";
import { Profile } from "../features/Accounts";
import { ThemeButton, useStars } from "../features/Home";
import QuickFind from "./QuickFind";
import { phoneSidebar, SidebarResize, useSidebar } from "./Sidebar";
import { readPreference, remember } from "../data/preferences";

const findShortcut = /Mac|iPhone|iPad/.test(navigator.platform)
  ? "⌘ K"
  : "Ctrl K";

function Switcher({ space, spaces, info, switchSpace, open }: WorkspaceProps) {
  return (
    <Popup
      trigger={{
        className: "space-picker",
        children: (
          <>
            <span className="space-avatar">{Array.from(space.name)[0]}</span>
            <span className="truncate">{space.name}</span>
            <ChevronsUpDown size={14} />
          </>
        ),
      }}
      className="popup space-menu"
      align="start"
      collisionPadding={8}
    >
      {menuItem("我的空间", () => switchSpace(""), { icon: Home })}
      <Menu.Separator />
      <Menu.Label>{info.user.email}</Menu.Label>
      {spaces.map((item) => (
        <Menu.Item key={item.id} onSelect={() => switchSpace(item.id)}>
          <span className="space-avatar">{Array.from(item.name)[0]}</span>
          <span className="truncate">{item.name}</span>
          {item.id === info.id && <Check size={16} />}
        </Menu.Item>
      ))}
      {guarded.newSpace(info, () => open({ kind: "新建空间" }), { icon: Plus })}
    </Popup>
  );
}
function Controls(
  props: WorkspaceProps & {
    stars: ReturnType<typeof useStars>;
    find: () => void;
    cover?: { hidden: boolean; toggle(): void };
  },
) {
  const { info, space, view, go, open, notify, selected, stars, find } = props;
  const navigation = useAppNavigation();
  const navigate = useNavigate();
  const reading = view === "WikiPage" && props.page;
  const section = navigation.find((x) => x.name === view);
  const archived = !!reading && reading.archived;
  const graph = !archived && navigation.some((x) => x.name === "graph");
  const copy = () =>
    navigator.clipboard.writeText(location.href).then(
      () => notify("链接已复制"),
      () => notify("请从地址栏复制链接"),
    );
  const group = reading && navigation.some((n) => n.name === "overview");
  const folder = info.library.byId.get(selected);
  const parents = folder?.parent ? info.library.paths(folder.parent) : [];
  const groupKey = reading
    ? archived
      ? "~archive"
      : reading.schemaId || "sources"
    : selected.split("|", 1)[0];
  const collection = props.groups.find(
    (g) => g.id === groupKey || g.key === groupKey,
  );
  const groupTitle = groupKey === "~archive" ? "归档" : collection?.name;
  const title = reading
    ? reading.title
    : view === "WikiPage"
      ? "知识库"
      : view === "overview" && groupTitle
        ? groupTitle
        : folder?.title || section?.title || "知识空间";
  useEffect(() => {
    document.title = title + " · " + space.name + " · Ares Wiki";
    return () => {
      document.title = "Ares Wiki";
    };
  }, [title, space.name]);
  return (
    <>
      <div className="history-actions">
        {ui.icon(<ArrowLeft size={16} />, () => void navigate(-1), {
          "aria-label": "后退",
        })}
        {ui.icon(<ArrowRight size={16} />, () => void navigate(1), {
          "aria-label": "前进",
        })}
      </div>
      <nav className="crumbs" aria-label="当前位置">
        {ui.crumb(space.name, () =>
          go(view === "library" ? "library" : "WikiPage"),
        )}
        {group && (
          <>
            <span>/</span>
            {ui.crumb(groupTitle || "目录", () => go("overview", groupKey))}
          </>
        )}
        {folder && (
          <>
            <span>/</span>
            <button onClick={() => go("library")}>文档库</button>
            {parents.length > 1 && (
              <>
                <span>/</span>
                <Popup
                  trigger={{
                    className: "icon-btn",
                    "aria-label": "上级目录",
                    children: <Ellipsis size={15} />,
                  }}
                  align="start"
                >
                  {parents
                    .slice(0, -1)
                    .map((item) =>
                      menuItem(
                        <span className="truncate">{item.title}</span>,
                        () => go("library", item.id),
                        { key: item.id, icon: Folder },
                      ),
                    )}
                </Popup>
              </>
            )}
            {parents.slice(-1).map((item) => (
              <span className="parent-folder" key={item.id}>
                <span>/</span>
                {ui.crumb(item.title, () => go("library", item.id))}
              </span>
            ))}
          </>
        )}
        <span>/</span>
        <strong className="truncate" aria-current="page" title={title}>
          {title}
        </strong>
      </nav>
      <div className="topbar-actions">
        {reading && (
          <>
            {graph &&
              ui.plain("关系图", () => go("graph", reading.id), {
                className: "plain-action desktop-only",
                icon: Network,
              })}
            {ui.plain(
              ` 来源 (${new Set(reading.sourceRefs).size})`,
              () => open({ kind: "来源", docs: reading.sourceRefs }),
              { icon: Files },
            )}
            {!archived &&
              navigation.some((entry) => entry.name === "reading-lists") &&
              ui.icon(
                <ListPlus size={18} />,
                () => open({ kind: "加入阅读清单" }),
                {
                  "aria-label": "加入阅读清单",
                  title: "加入阅读清单",
                },
              )}
            {stars.button(reading.pageKey, { archived: reading.archived })}
          </>
        )}
        <Popup
          trigger={{
            className: "icon-btn",
            "aria-label": "更多操作",
            children: <Ellipsis size={20} />,
          }}
        >
          {menuItem(
            <>
              查找 <kbd>{findShortcut}</kbd>
            </>,
            find,
            { icon: Search },
          )}
          {menuItem("复制链接", () => void copy(), { icon: Link2 })}
          {props.cover &&
            menuItem(
              props.cover.hidden ? "显示总览封面" : "隐藏总览封面",
              props.cover.toggle,
              { icon: ImageIcon },
            )}
          {reading &&
            graph &&
            menuItem("查看关系图", () => go("graph", reading.id), {
              icon: Network,
            })}
          {folder &&
            guarded.manageDocument(
              info,
              () => open({ kind: "管理文档", item: folder }),
              { icon: Settings },
            )}
          {folder?.parent &&
            menuItem("返回上级目录", () => go("library", folder.parent), {
              icon: Folder,
            })}
          {selected &&
            menuItem(
              "返回列表",
              () => (archived ? go("overview", "~archive") : go(view)),
              { icon: ArrowLeft },
            )}
          <Menu.Separator />
          {menuItem("我的空间", () => void navigate("/"), { icon: Home })}
        </Popup>
      </div>
    </>
  );
}

export default function Shell(props: WorkspaceProps & { children: ReactNode }) {
  const { user, space, view, selected, page, children } = props;
  const navigation = useAppNavigation();
  const [finder, find] = useState(false);
  const [hideCover, setHideCover] = useState(
    () => readPreference("wikiCover") === "hidden",
  );
  function toggleCover() {
    remember("wikiCover", hideCover ? undefined : "hidden");
    setHideCover(!hideCover);
  }
  const sidebar = useSidebar();
  const { tiny, peek, mobile, menuButton, dismiss } = sidebar;
  const library = view === "library";
  const stars = useStars("wiki/pages/" + user.email + "/" + space.id);
  const tabs = settingsTabs(navigation);
  const entry = (name: string) => navigation.find((item) => item.name === name);
  function link(
    href: string | undefined,
    Icon: LucideIcon,
    title: string,
    active: boolean | "location" = false,
    variant: "top" | "secondary" | "default" = "default",
  ) {
    if (!href) return null;
    return (
      <Link
        className={variant === "secondary" ? "nav-btn secondary" : "nav-btn"}
        to={href}
        aria-current={active === true ? "page" : active || undefined}
      >
        <Icon size={variant === "top" ? 17 : 16} />
        {title}
      </Link>
    );
  }
  function top(
    name: string,
    Icon: LucideIcon,
    title?: string,
    active: boolean | "location" = view === name,
  ) {
    const item = entry(name);
    return item && link(item.href, Icon, title ?? item.title, active, "top");
  }
  useEffect(() => {
    find(false);
    dismiss();
  }, [view, selected, space.id, dismiss]);
  const shortcut = useEffectEvent((e: KeyboardEvent) => {
    if (e.defaultPrevented || e.isComposing) return;
    if (e.key === "Escape") sidebar.escape();
    if (!(e.metaKey || e.ctrlKey)) return;
    if (e.key.toLowerCase() === "k") {
      e.preventDefault();
      find(true);
    }
    if (
      e.key === "\\" &&
      !e.altKey &&
      !e.shiftKey &&
      !window.matchMedia(phoneSidebar).matches
    ) {
      e.preventDefault();
      if (!e.repeat) sidebar.pin(tiny);
    }
  });
  useEffect(() => {
    const listener = (event: KeyboardEvent) => shortcut(event);
    window.addEventListener("keydown", listener);
    return () => window.removeEventListener("keydown", listener);
  }, []);
  const overview = (view === "overview" || view === "WikiPage") && !selected;
  const archived =
    selected === "~archive" || (view === "WikiPage" && page?.archived);
  const label = library ? "查找文档" : "搜索";
  return (
    <div className={"shell " + (tiny ? "collapsed" : "")}>
      {mobile && (
        <button
          aria-label="关闭侧栏"
          className="mobile-backdrop open"
          onClick={dismiss}
        />
      )}
      <aside
        id="workspace-sidebar"
        ref={sidebar.panel}
        tabIndex={-1}
        className={"sidebar " + (mobile ? "open" : peek ? "peek" : "")}
        aria-label="空间导航"
        onPointerEnter={sidebar.stay}
        onPointerLeave={sidebar.leave}
        onBlurCapture={sidebar.leave}
        onClick={(event) => {
          // Selecting the current route still dismisses the drawer.
          if (
            (mobile || peek) &&
            event.target instanceof Element &&
            event.target.closest("a[href]")
          ) {
            dismiss();
          }
        }}
      >
        <div className="sidebar-top">
          <div className="space-row">
            <Switcher {...props} />
            {ui.icon(
              peek ? <PanelLeft size={17} /> : <ChevronsLeft size={17} />,
              () => {
                if (mobile) dismiss();
                else sidebar.pin(peek);
              },
              {
                "aria-label": peek ? "固定侧栏" : "折叠侧栏",
                "aria-keyshortcuts": mobile ? undefined : "Control+\\ Meta+\\",
                title: mobile
                  ? "关闭侧栏"
                  : peek
                    ? "固定侧栏"
                    : "折叠侧栏 (⌘/Ctrl + \\)",
              },
            )}
          </div>
          <button className="nav-btn" onClick={() => find(true)}>
            <Search size={17} />
            {label}
            <kbd>{findShortcut}</kbd>
          </button>
          <nav className="view-switch" aria-label="工作区切换">
            {top("WikiPage", BookOpen, "知识库", !library && "location")}
            {top("library", Files, undefined, library && "location")}
          </nav>
          {!library && top("ask", TextSearch, "知识检索")}
          {!library && top("reading-lists", ListChecks)}
          {!library && top("graph", Network)}
        </div>
        <nav className="sidebar-tree">
          {library ? (
            <>
              <h2>文档目录</h2>
              <LibraryTree {...props} />
            </>
          ) : (
            <>
              <PageTree {...props} favorites={stars.list}>
                {link(entry("WikiPage")?.href, Library, "Wiki 总览", overview)}
              </PageTree>
              {link(
                entry("blueprints")?.href,
                Plus,
                "管理页面类型",
                false,
                "secondary",
              )}
            </>
          )}
        </nav>
        <div className="sidebar-bottom-nav">
          {!library &&
            link(
              pageLink("overview", "~archive", space.id),
              Archive,
              "归档",
              archived,
            )}
          {link(
            tabs[0]?.href,
            Settings,
            "空间设置",
            tabs.some((tab) => tab.name === view),
          )}
        </div>
        <div className="sidebar-footer">
          <Profile {...props} />
          <ThemeButton />
        </div>
        <SidebarResize />
      </aside>
      <div className="canvas control-stack flex-fill" inert={mobile}>
        <header className="topbar">
          <button
            ref={menuButton}
            aria-controls="workspace-sidebar"
            aria-expanded={mobile}
            aria-label="打开菜单"
            className="icon-btn mobile-only"
            onClick={() => sidebar.menu(true)}
          >
            <Bars size={18} />
          </button>
          {tiny && (
            <button
              ref={sidebar.opener}
              aria-controls="workspace-sidebar"
              aria-expanded={peek}
              aria-label="展开侧栏"
              aria-keyshortcuts={"Control+\\ Meta+\\ ArrowDown"}
              title="点击固定侧栏，按 ↓ 临时展开"
              className="icon-btn desktop-only sidebar-opener"
              onPointerEnter={sidebar.stay}
              onPointerMove={(event) => {
                // Collapsing with the shortcut can place this button under a
                // stationary pointer. Only actual movement opens a preview.
                if (!peek && event.pointerType === "mouse" && !event.buttons)
                  sidebar.show();
              }}
              onPointerLeave={sidebar.leave}
              onKeyDown={(event) => {
                if (event.key === "ArrowDown" || event.key === "ArrowRight") {
                  event.preventDefault();
                  sidebar.show(true);
                }
              }}
              onClick={() => sidebar.pin(true)}
            >
              <PanelLeft size={17} />
            </button>
          )}
          <Controls
            {...props}
            stars={stars}
            find={() => find(true)}
            cover={
              overview ? { hidden: hideCover, toggle: toggleCover } : undefined
            }
          />
        </header>
        <main
          className="min-w-0 flex-1"
          data-compact={(overview && hideCover) || undefined}
        >
          {children}
        </main>
      </div>
      {finder && <QuickFind {...props} close={() => find(false)} />}
    </div>
  );
}
