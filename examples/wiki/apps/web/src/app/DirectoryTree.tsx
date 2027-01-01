import { PageTypeIcon } from "../components/PageType";
import { useState, useEffect, useRef, type ReactNode } from "react";
import { Collapsible } from "radix-ui";
import { item as menuItem, Popup } from "@client/pages/actions";
import { Link } from "react-router";
import {
  ChevronRight,
  FileText,
  Files,
  Folder,
  FolderPlus,
  Plus,
  Upload,
} from "lucide-react";
import { pageLink } from "@client/pages/App";
import type { LibraryItem, PageListing } from "@client/wiki/v1/wiki_pb";
import { saveLibraryItem } from "@client/wiki/v1/wiki-WikiService_connectquery";
import { formats, useLibraryUpload } from "../data/useLibraryUpload";
import { inKeyOrder, usePageTitles } from "../data/pageTitles";
import { addLibraryEntry, type WorkspaceProps } from "./workspace";

function leaf(id: string, title: string, active: string, url: string) {
  return (
    <Link
      key={id}
      aria-current={id === active ? "page" : undefined}
      className="tree-link"
      to={url}
      title={title}
    >
      <FileText size={15} />
      <span className="truncate">{title}</span>
    </Link>
  );
}

type BranchProps = {
  match: boolean;
  selected: boolean;
  active?: string;
  title: string;
  url: string;
  icon: ReactNode;
  count?: number;
  action?: ReactNode;
  children: () => ReactNode;
};

// Shared navigation model. Following a link reopens its path, while
// collapsing a branch does not change the page the user is reading.
function TreeBranch(props: BranchProps) {
  const { match, selected, title, url, count } = props;
  const [expanded, set] = useState(match);
  useEffect(() => {
    if (match) set(true);
  }, [match, props.active, selected]);
  return (
    <Collapsible.Root className="branch" open={expanded} onOpenChange={set}>
      <div className="tree-row" aria-current={selected ? "page" : undefined}>
        <Collapsible.Trigger
          className="caret"
          aria-label={(expanded ? "折叠" : "展开") + title}
        >
          <ChevronRight size={14} />
        </Collapsible.Trigger>
        <Link to={url} onClick={() => set(true)} title={title}>
          {props.icon}
          <span className="truncate">{title}</span>
          {count !== undefined && <small>{count}</small>}
        </Link>
        {props.action}
      </div>
      <Collapsible.Content className="branch-children">
        {expanded && props.children()}
      </Collapsible.Content>
    </Collapsible.Root>
  );
}

export function PageTree({
  info,
  groups,
  page,
  selected,
  view,
  favorites,
  children,
}: WorkspaceProps & { favorites: string[]; children: ReactNode }) {
  const active = page?.pageKey || "";
  const visible = usePageTitles(info.id, [...favorites, active]);
  const current = visible.get(active);
  const stars = inKeyOrder(favorites, visible);
  const groupKey = view === "overview" ? selected.split("|", 1)[0] : undefined;
  const pageLeaf = ({ pageKey, title }: PageListing) =>
    leaf(pageKey, title, active, pageLink("WikiPage", pageKey, info.id));

  return (
    <>
      {!!stars.length && (
        <>
          <h2>收藏夹</h2>
          {stars.map(pageLeaf)}
        </>
      )}
      <h2>页面类型</h2>
      {children}
      {groups.map(({ id, key, name, count, recent }) => {
        const selected = key === groupKey || id === groupKey;
        const url = pageLink("overview", key, info.id);
        // Even a recent page needs a fresh visibility check when opened.
        const rows = recent.filter(
          (row) => row.pageKey !== active || !!current,
        );
        const listed = rows.some((row) => row.pageKey === active);
        const outside =
          current && (current.schemaId || "sources") === id && !listed;
        if (outside) rows.unshift(current);
        return (
          <TreeBranch
            key={id}
            match={selected || listed || !!outside}
            {...{ active, selected, url, count }}
            title={name}
            icon={<PageTypeIcon type={key} />}
          >
            {() => (
              <>
                {rows.map(pageLeaf)}
                {(!count || count > recent.length) && (
                  <Link to={url} className="tree-link more">
                    {count ? "查看全部 " + count + " 篇" : "暂无页面"}
                  </Link>
                )}
              </>
            )}
          </TreeBranch>
        );
      })}
    </>
  );
}

const visiblePerFolder = 40;

export function LibraryTree(props: WorkspaceProps) {
  const { info, space, selected } = props;
  const input = useRef<HTMLInputElement>(null);
  const parent = useRef("");
  const { send, busy } = useLibraryUpload(props);
  const { folders, paths, label } = info.library;
  const path = new Set(paths(selected).map((i) => i.id));
  const writable = info.can(saveLibraryItem);
  const href = (id = "") => pageLink("library", id, space.id);

  function contents(parent: string): ReactNode {
    const items = folders.get(parent);
    if (!items?.length) return <span className="tree-link more">暂无文档</span>;
    const shown = items.filter(
      (item, i) => i < visiblePerFolder || path.has(item.id),
    );
    return (
      <>
        {shown.map((item) => {
          const { id } = item;
          const title = label(item);
          if (item.kind !== "folder")
            return leaf(id, title, selected, href(id));
          return (
            <TreeBranch
              key={id}
              match={path.has(id)}
              active={selected}
              selected={selected === id}
              url={href(id)}
              title={title}
              icon={<Folder size={15} />}
              action={action(item)}
            >
              {() => contents(id)}
            </TreeBranch>
          );
        })}
        {items.length > shown.length && (
          <Link to={href(parent)} className="tree-link more">
            查看全部 {items.length} 项
          </Link>
        )}
      </>
    );
  }

  function action(folder?: LibraryItem) {
    if (!writable) return null;
    const title = folder ? label(folder) : "全部文档";
    const target = folder?.id || "";
    return (
      <Popup
        trigger={{
          className: "icon-btn tree-add",
          title: "新增",
          "aria-label": "在" + title + "中新增",
          children: <Plus size={16} />,
        }}
        align="start"
        sideOffset={4}
      >
        {menuItem("新建在线文档", () => addLibraryEntry(props, target, "doc"), {
          icon: FileText,
        })}
        {menuItem(
          "新建子目录",
          () => addLibraryEntry(props, target, "folder"),
          { icon: FolderPlus },
        )}
        {menuItem(
          busy ? "正在解析…" : "上传本地文件",
          () => {
            parent.current = target;
            input.current?.click();
          },
          { disabled: busy, icon: Upload },
        )}
      </Popup>
    );
  }
  return (
    <>
      {writable && (
        <input
          ref={input}
          type="file"
          aria-label="从侧栏上传文件"
          hidden
          accept={formats}
          onChange={(e) => {
            void send(e.currentTarget.files?.[0], parent.current);
            e.currentTarget.value = "";
          }}
        />
      )}
      <div
        className="tree-row pl-control"
        aria-current={!selected ? "page" : undefined}
      >
        <Link to={href()}>
          <Files size={15} />
          <span>全部文档</span>
        </Link>
        {action()}
      </div>
      {contents("")}
    </>
  );
}
