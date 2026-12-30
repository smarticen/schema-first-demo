import {
  useState,
  useEffect,
  useEffectEvent,
  useRef,
  type ReactNode,
} from "react";
import { DropdownMenu as Menu } from "radix-ui";
import { Link, useNavigate } from "react-router";
import { pageLink, type NavigationEntry } from "@gen/pages/App";
import { createSpace } from "@gen/space/v1/space-SpaceService_connectquery";
import { saveLibraryItem } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { Branch, Leaf, LibraryTree } from "./DirectoryTree";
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
  Library,
  Link2,
  Menu as Bars,
  Network,
  PanelLeft,
  Plus,
  Search,
  Settings,
  Star,
  TextSearch,
} from "lucide-react";
import { libraryPaths, settingsTabs, type WorkspaceProps } from "./workspace";
import { Profile } from "../features/Accounts";
import { ThemeButton, useStars } from "../features/Home";
import { inKeyOrder, usePageTitles } from "../data/pageTitles";
import QuickFind from "./QuickFind";
import { phoneSidebar, SidebarResize, useDesktopSidebar } from "./Sidebar";

type Props = WorkspaceProps & {
  navigation: readonly NavigationEntry[];
  children: ReactNode;
};

function Switcher({ space, spaces, info, switchSpace, open }: WorkspaceProps) {
  return (
    <Menu.Root>
      <Menu.Trigger className="space-picker">
        <span className="space-avatar">{Array.from(space.name)[0]}</span>
        <span className="truncate">{space.name}</span>
        <ChevronsUpDown size={14} />
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content
          className="popup space-menu"
          align="start"
          sideOffset={5}
          collisionPadding={8}
        >
          <Menu.Item onSelect={() => switchSpace("")}>
            <Home size={15} />
            我的空间
          </Menu.Item>
          <Menu.Separator />
          <Menu.Label>{info.user.email}</Menu.Label>
          {spaces.map((item) => (
            <Menu.Item key={item.id} onSelect={() => switchSpace(item.id)}>
              <span className="space-avatar">{Array.from(item.name)[0]}</span>
              <span className="truncate">{item.name}</span>
              {item.id === info.id && <Check size={16} />}
            </Menu.Item>
          ))}
          {info.can(createSpace) && (
            <Menu.Item onSelect={() => open({ kind: "新建空间" })}>
              <Plus size={15} />
              新建空间
            </Menu.Item>
          )}
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  );
}
function Controls({
  page,
  groups,
  info,
  view,
  selected,
  space,
  go,
  open,
  notify,
  navigation,
  favorite,
  toggle,
  find,
}: Props & { toggle: () => void; favorite: boolean; find: () => void }) {
  const navigate = useNavigate();
  const reading = view === "WikiPage" && page;
  const section = navigation.find((x) => x.name === view);
  const archived = !!reading && reading.archived;
  const graph = !archived && navigation.some((x) => x.name === "graph");
  const copy = () =>
    navigator.clipboard.writeText(location.href).then(
      () => notify("链接已复制"),
      () => notify("请从地址栏复制链接"),
    );
  const group = reading && navigation.some((n) => n.name === "overview");
  const folder =
    view === "library"
      ? info.libraryDocs.find((i) => i.id === selected)
      : undefined;
  const parents = folder?.parent
    ? libraryPaths(info.libraryDocs)(folder.parent)
    : [];
  const groupKey = reading
    ? archived
      ? "~archive"
      : reading.schemaId || "sources"
    : selected.split("|", 1)[0];
  const collection = groups.find(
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
        <button
          className="icon-btn"
          aria-label="后退"
          onClick={() => void navigate(-1)}
        >
          <ArrowLeft size={16} />
        </button>
        <button
          className="icon-btn"
          aria-label="前进"
          onClick={() => void navigate(1)}
        >
          <ArrowRight size={16} />
        </button>
      </div>
      <nav className="crumbs" aria-label="当前位置">
        <button
          className="truncate"
          onClick={() => go(view === "library" ? "library" : "WikiPage")}
        >
          {space.name}
        </button>
        {group && (
          <>
            <span>/</span>
            <button
              className="truncate"
              onClick={() => go("overview", groupKey)}
            >
              {groupTitle || "目录"}
            </button>
          </>
        )}
        {folder && (
          <>
            <span>/</span>
            <button onClick={() => go("library")}>文档库</button>
            {parents.length > 1 && (
              <>
                <span>/</span>
                <Menu.Root>
                  <Menu.Trigger className="icon-btn" aria-label="上级目录">
                    <Ellipsis size={15} />
                  </Menu.Trigger>
                  <Menu.Portal>
                    <Menu.Content
                      className="popup"
                      align="start"
                      sideOffset={5}
                    >
                      {parents.slice(0, -1).map((item) => (
                        <Menu.Item
                          key={item.id}
                          onSelect={() => go("library", item.id)}
                        >
                          <Folder size={15} />
                          <span className="truncate">{item.title}</span>
                        </Menu.Item>
                      ))}
                    </Menu.Content>
                  </Menu.Portal>
                </Menu.Root>
              </>
            )}
            {parents.slice(-1).map((item) => (
              <span className="parent-folder" key={item.id}>
                <span>/</span>
                <button
                  className="truncate"
                  onClick={() => go("library", item.id)}
                >
                  {item.title}
                </button>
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
            {graph && (
              <button
                className="plain-action desktop-only"
                onClick={() => go("graph", reading.id)}
              >
                <Network size={15} />
                关系图
              </button>
            )}
            <button
              className="plain-action"
              onClick={() => open({ kind: "来源", docs: reading.sourceRefs })}
            >
              <Files size={15} /> 来源 ({new Set(reading.sourceRefs).size})
            </button>
            <button
              className="icon-btn"
              aria-label={favorite ? "取消收藏" : "收藏页面"}
              aria-pressed={favorite}
              disabled={reading.archived && !favorite}
              onClick={toggle}
            >
              <Star size={17} className={favorite ? "is-starred" : ""} />
            </button>
          </>
        )}
        <Menu.Root>
          <Menu.Trigger aria-label="更多操作" className="icon-btn">
            <Ellipsis size={20} />
          </Menu.Trigger>
          <Menu.Portal>
            <Menu.Content className="popup" align="end" sideOffset={5}>
              <Menu.Item onSelect={find}>
                <Search size={15} />
                查找 <kbd>⌘ K</kbd>
              </Menu.Item>
              <Menu.Item onSelect={() => void copy()}>
                <Link2 size={15} />
                复制链接
              </Menu.Item>
              {reading && graph && (
                <Menu.Item onSelect={() => go("graph", page.id)}>
                  <Network size={15} />
                  查看关系图
                </Menu.Item>
              )}
              {folder && info.can(saveLibraryItem) && (
                <Menu.Item
                  onSelect={() => open({ kind: "管理文档", item: folder })}
                >
                  <Settings size={15} />
                  重命名、移动或删除
                </Menu.Item>
              )}
              {folder?.parent && (
                <Menu.Item onSelect={() => go("library", folder.parent)}>
                  <Folder size={15} />
                  返回上级目录
                </Menu.Item>
              )}
              {selected && (
                <Menu.Item
                  onSelect={() =>
                    archived ? go("overview", "~archive") : go(view)
                  }
                >
                  <ArrowLeft size={15} />
                  返回列表
                </Menu.Item>
              )}
              <Menu.Separator />
              <Menu.Item onSelect={() => void navigate("/")}>
                <Home size={15} />
                我的空间
              </Menu.Item>
            </Menu.Content>
          </Menu.Portal>
        </Menu.Root>
      </div>
    </>
  );
}

export default function Shell(props: Props) {
  const {
    user,
    notify,
    space,
    groups,
    view,
    selected,
    navigation,
    page,
    children,
    open,
  } = props;
  const [mobile, menu] = useState(false),
    [finder, find] = useState(false);
  const sidebar = useRef<HTMLElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const desktop = useDesktopSidebar(sidebar);
  const { tiny, peek, dismiss } = desktop;
  const library = view === "library";
  const stars = useStars("wiki/pages/" + user.email + "/" + space.id);
  const current = page?.pageKey || "";
  const visible = usePageTitles(
    space.id,
    library ? [] : [...stars.list, current],
  );
  const favorites = inKeyOrder(stars.list, visible);
  const entry = (name: string) => navigation.find((item) => item.name === name);
  const tabs = settingsTabs(navigation);
  const settings = tabs[0];
  useEffect(() => {
    menu(false);
    find(false);
    dismiss();
  }, [view, selected, space.id, dismiss]);
  useEffect(() => {
    if (!mobile) return;
    const opener = menuButton.current;
    const narrow = window.matchMedia(phoneSidebar);
    const closeOnDesktop = () => {
      if (!narrow.matches) menu(false);
    };
    narrow.addEventListener("change", closeOnDesktop);
    // The current workspace switch precedes its active page in the tree.
    const active = sidebar.current?.querySelector<HTMLElement>(
      'a[aria-current="location"], a[aria-current="page"]',
    );
    (active ?? sidebar.current)?.focus({ preventScroll: true });
    return () => {
      narrow.removeEventListener("change", closeOnDesktop);
      if (narrow.matches) opener?.focus({ preventScroll: true });
    };
  }, [mobile]);
  const shortcut = useEffectEvent((e: KeyboardEvent) => {
    if (e.defaultPrevented || e.isComposing) return;
    if (e.key === "Escape") {
      menu(false);
      desktop.escape();
    }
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
      if (!e.repeat) desktop.pin(tiny);
    }
  });
  useEffect(() => {
    const listener = (event: KeyboardEvent) => shortcut(event);
    window.addEventListener("keydown", listener);
    return () => window.removeEventListener("keydown", listener);
  }, []);
  const overview = (view === "overview" || view === "WikiPage") && !selected;
  const label = library ? "查找文档" : "搜索";
  return (
    <div className={"shell " + (tiny ? "collapsed" : "")}>
      {mobile && (
        <button
          aria-label="关闭侧栏"
          className="mobile-backdrop open"
          onClick={() => menu(false)}
        />
      )}
      <aside
        id="workspace-sidebar"
        ref={sidebar}
        tabIndex={-1}
        className={"sidebar " + (mobile ? "open" : peek ? "peek" : "")}
        aria-label="空间导航"
        onPointerEnter={desktop.stay}
        onPointerLeave={desktop.leave}
        onBlurCapture={desktop.leave}
        onClick={(event) => {
          // Selecting the current route still dismisses the drawer.
          if (
            (mobile || peek) &&
            event.target instanceof Element &&
            event.target.closest("a[href]")
          ) {
            menu(false);
            dismiss();
          }
        }}
      >
        <div className="sidebar-top">
          <div className="space-row">
            <Switcher {...props} />
            <button
              className="icon-btn"
              aria-label={peek ? "固定侧栏" : "折叠侧栏"}
              aria-keyshortcuts={mobile ? undefined : "Control+\\ Meta+\\"}
              title={
                mobile
                  ? "关闭侧栏"
                  : peek
                    ? "固定侧栏"
                    : "折叠侧栏 (⌘/Ctrl + \\)"
              }
              onClick={() => {
                if (mobile) menu(false);
                else desktop.pin(peek);
              }}
            >
              {peek ? <PanelLeft size={17} /> : <ChevronsLeft size={17} />}
            </button>
          </div>
          <button className="nav-btn" onClick={() => find(true)}>
            <Search size={17} />
            {label}
            <kbd>⌘ K</kbd>
          </button>
          <nav className="view-switch" aria-label="工作区切换">
            {entry("WikiPage") && (
              <Link
                className="nav-btn"
                to={entry("WikiPage")!.href}
                aria-current={!library ? "location" : undefined}
              >
                <BookOpen size={17} />
                知识库
              </Link>
            )}
            {entry("library") && (
              <Link
                className="nav-btn"
                to={entry("library")!.href}
                aria-current={library ? "location" : undefined}
              >
                <Files size={17} />
                文档库
              </Link>
            )}
          </nav>
          {!library && entry("ask") && (
            <Link
              className="nav-btn"
              to={entry("ask")!.href}
              aria-current={view === "ask" ? "page" : undefined}
            >
              <TextSearch size={17} />
              知识检索
            </Link>
          )}
          {!library && entry("graph") && (
            <Link
              className="nav-btn"
              to={entry("graph")!.href}
              aria-current={view === "graph" ? "page" : undefined}
            >
              <Network size={17} />
              关系图
            </Link>
          )}
        </div>
        <nav className="sidebar-tree">
          {library ? (
            <>
              <h2>文档目录</h2>
              <LibraryTree {...props} />
            </>
          ) : (
            <>
              {!!favorites.length && (
                <>
                  <h2>收藏夹</h2>
                  {favorites.map((entry) => (
                    <Leaf
                      key={entry.pageKey}
                      space={space.id}
                      id={entry.pageKey}
                      active={current}
                      title={entry.title}
                    />
                  ))}
                </>
              )}
              <h2>页面类型</h2>
              {entry("WikiPage") && (
                <Link
                  className="nav-btn"
                  to={entry("WikiPage")!.href}
                  aria-current={overview ? "page" : undefined}
                >
                  <Library size={16} /> Wiki 总览
                </Link>
              )}
              {groups.map((item) => (
                <Branch
                  key={item.id}
                  item={item}
                  current={visible.get(current)}
                  selected={
                    view === "overview" &&
                    [item.key, item.id].includes(
                      selected.split("|", 1)[0] ?? "",
                    )
                  }
                  space={space.id}
                  active={current}
                />
              ))}
              {entry("blueprints") && (
                <Link
                  className="nav-btn secondary"
                  to={entry("blueprints")!.href}
                >
                  <Plus size={16} />
                  管理页面类型
                </Link>
              )}
            </>
          )}
        </nav>
        <div className="sidebar-bottom-nav">
          {!library && (
            <Link
              className="nav-btn"
              to={pageLink("overview", "~archive", space.id)}
              aria-current={
                selected === "~archive" ||
                (view === "WikiPage" && page?.archived)
                  ? "page"
                  : undefined
              }
            >
              <Archive size={16} />
              归档
            </Link>
          )}
          {settings && (
            <Link
              className="nav-btn"
              to={settings.href}
              aria-current={
                tabs.some((x) => x.name === view) ? "page" : undefined
              }
            >
              <Settings size={16} />
              空间设置
            </Link>
          )}
        </div>
        <div className="sidebar-footer">
          <Profile {...{ user, open, notify }} />
          <ThemeButton />
        </div>
        <SidebarResize />
      </aside>
      <div className="canvas" inert={mobile}>
        <header className="topbar">
          <button
            ref={menuButton}
            aria-controls="workspace-sidebar"
            aria-expanded={mobile}
            aria-label="打开菜单"
            className="icon-btn mobile-only"
            onClick={() => menu(true)}
          >
            <Bars size={18} />
          </button>
          {tiny && (
            <button
              ref={desktop.opener}
              aria-controls="workspace-sidebar"
              aria-expanded={peek}
              aria-label="展开侧栏"
              aria-keyshortcuts={"Control+\\ Meta+\\ ArrowDown"}
              title="点击固定侧栏，按 ↓ 临时展开"
              className="icon-btn desktop-only sidebar-opener"
              onPointerEnter={desktop.stay}
              onPointerMove={(event) => {
                // Collapsing with the shortcut can place this button under a
                // stationary pointer. Only actual movement opens a preview.
                if (!peek && event.pointerType === "mouse" && !event.buttons)
                  desktop.show();
              }}
              onPointerLeave={desktop.leave}
              onKeyDown={(event) => {
                if (event.key === "ArrowDown" || event.key === "ArrowRight") {
                  event.preventDefault();
                  desktop.show(true);
                }
              }}
              onClick={() => desktop.pin(true)}
            >
              <PanelLeft size={17} />
            </button>
          )}
          <Controls
            {...props}
            favorite={stars.list.includes(current)}
            toggle={() => stars.toggle(current)}
            find={() => find(true)}
          />
        </header>
        <main className="min-w-0 flex-1">{children}</main>
      </div>
      {finder && <QuickFind {...props} close={() => find(false)} />}
    </div>
  );
}
