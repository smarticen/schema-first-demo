import { useState, useEffect, useMemo, useRef, type ReactNode } from "react";
import { Collapsible, DropdownMenu as Menu } from "radix-ui";
import { Link } from "react-router";
import {
  ChevronRight,
  FileText,
  Files,
  Folder,
  FolderPlus,
  PanelsTopLeft,
  Plus,
  Upload,
} from "lucide-react";
import { pageLink } from "@gen/pages/App";
import type { LibraryItem } from "@gen/wiki/v1/wiki_pb";
import { saveLibraryItem } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { formats, useLibraryUpload } from "../data/useLibraryUpload";
import {
  addLibraryEntry,
  groupByKey,
  libraryLabels,
  libraryPaths,
  type Group,
  type WorkspaceProps,
} from "./workspace";

export function Leaf({
  id,
  title,
  active,
  space,
  kind = "WikiPage",
}: {
  id: string;
  title: string;
  space: string;
  active?: string;
  kind?: string;
}) {
  return (
    <Link
      aria-current={id === active ? "page" : undefined}
      className="tree-link"
      to={pageLink(kind, id, space)}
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
  children: ReactNode;
};

// Shared navigation model. Following a link reopens its path, while
// collapsing a branch does not change the page the user is reading.
function TreeBranch({
  match,
  selected,
  active,
  title,
  url,
  icon,
  count,
  action,
  children,
}: BranchProps) {
  const [expanded, set] = useState(match);
  useEffect(() => {
    if (match) set(true);
  }, [match, active, selected]);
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
          {icon}
          <span className="truncate">{title}</span>
          {count !== undefined && <small>{count}</small>}
        </Link>
        {action}
      </div>
      <Collapsible.Content className="branch-children">
        {children}
      </Collapsible.Content>
    </Collapsible.Root>
  );
}

export function Branch({
  item,
  space,
  active,
  selected,
  current,
}: {
  item: Group;
  current?: Pick<
    Group["items"][number],
    "pageKey" | "schemaId" | "title" | "archived"
  >;
  space: string;
  active?: string;
  selected: boolean;
}) {
  const url = pageLink("overview", item.key, space);
  // A linked page outside the recent window can still be open. Require
  // the current directory response for it as well, including pending pages.
  const rows = item.items.filter((row) => row.pageKey !== active || !!current);
  const recent = rows.some((e) => e.pageKey === active);
  const outside =
    !recent &&
    current &&
    !current.archived &&
    (current.schemaId || "sources") === item.id;
  return (
    <TreeBranch
      match={selected || recent || !!outside}
      {...{ active, selected, url }}
      title={item.name}
      count={item.count}
      icon={<PanelsTopLeft size={15} />}
    >
      {(outside && current ? [current, ...rows] : rows).map((e) => (
        <Leaf
          key={e.pageKey}
          space={space}
          active={active}
          id={e.pageKey}
          title={e.title}
        />
      ))}
      {(!item.count || item.count > item.items.length) && (
        <Link to={url} className="tree-link more">
          {item.count ? "查看全部 " + item.count + " 篇" : "暂无页面"}
        </Link>
      )}
    </TreeBranch>
  );
}

type DirectoryProps = {
  folders: Map<string, LibraryItem[]>;
  label: (item: LibraryItem) => string;
  selected: string;
  space: string;
  path: Set<string>;
  action: (folder?: LibraryItem) => ReactNode;
};

const visiblePerFolder = 40;

function FolderContents(props: DirectoryProps & { parent: string }) {
  const { folders, parent, path, selected, space, action } = props;
  const items = folders.get(parent);
  if (!items?.length) return <span className="tree-link more">暂无文档</span>;
  const shown = items.filter(
    (item, i) => i < visiblePerFolder || path.has(item.id),
  );
  return (
    <>
      {shown.map((item) =>
        item.kind === "folder" ? (
          <TreeBranch
            key={item.id}
            match={path.has(item.id)}
            active={selected}
            selected={selected === item.id}
            url={pageLink("library", item.id, space)}
            title={props.label(item)}
            icon={<Folder size={15} />}
            action={action(item)}
          >
            <FolderContents {...props} parent={item.id} />
          </TreeBranch>
        ) : (
          <Leaf
            key={item.id}
            space={space}
            active={selected}
            title={props.label(item)}
            id={item.id}
            kind="library"
          />
        ),
      )}
      {items.length > shown.length && (
        <Link
          to={pageLink("library", parent, space)}
          className="tree-link more"
        >
          查看全部 {items.length} 项
        </Link>
      )}
    </>
  );
}

export function LibraryTree(props: WorkspaceProps) {
  const { info, space, selected } = props;
  const input = useRef<HTMLInputElement>(null);
  const parent = useRef("");
  const { send, busy } = useLibraryUpload(props);
  const { libraryDocs, can } = info;
  const folders = useMemo(
    () => groupByKey(libraryDocs, (item) => item.parent),
    [libraryDocs],
  );
  const path = new Set(libraryPaths(libraryDocs)(selected).map((i) => i.id));
  const label = useMemo(() => libraryLabels(libraryDocs), [libraryDocs]);
  const writable = can(saveLibraryItem);
  function action(folder?: LibraryItem) {
    if (!writable) return null;
    const title = folder ? label(folder) : "全部文档";
    const target = folder?.id || "";
    return (
      <Menu.Root>
        <Menu.Trigger
          className="icon-btn tree-add"
          title="新增"
          aria-label={"在" + title + "中新增"}
        >
          <Plus size={16} />
        </Menu.Trigger>
        <Menu.Portal>
          <Menu.Content className="popup" align="start" sideOffset={4}>
            <Menu.Item onSelect={() => addLibraryEntry(props, target, "doc")}>
              <FileText size={15} />
              新建在线文档
            </Menu.Item>
            <Menu.Item
              onSelect={() => addLibraryEntry(props, target, "folder")}
            >
              <FolderPlus size={15} />
              新建子目录
            </Menu.Item>
            <Menu.Item
              disabled={busy}
              onSelect={() => {
                parent.current = target;
                input.current?.click();
              }}
            >
              <Upload size={15} />
              {busy ? "正在解析…" : "上传本地文件"}
            </Menu.Item>
          </Menu.Content>
        </Menu.Portal>
      </Menu.Root>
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
        className="tree-row tree-home"
        aria-current={!selected ? "page" : undefined}
      >
        <Link to={pageLink("library", undefined, space.id)}>
          <Files size={15} />
          <span>全部文档</span>
        </Link>
        {action()}
      </div>
      <FolderContents
        {...{ folders, selected, path, action, label }}
        space={space.id}
        parent=""
      />
    </>
  );
}
