import { useEffect, useMemo, useState } from "react";
import { create } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { saveLibraryItem } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { LibraryItemSchema, type LibraryItem } from "@gen/wiki/v1/wiki_pb";
import { Dialog, Tabs } from "radix-ui";
import {
  File,
  FileText,
  Folder,
  FolderPlus,
  Plus,
  Upload,
  Ellipsis,
  Search,
  X,
} from "lucide-react";
import {
  libraryLabels,
  libraryPaths,
  message,
  type WorkspaceProps,
} from "../app/workspace";
import { ConfirmDelete } from "../components/ConfirmDelete";
import { formats, useLibraryUpload } from "../data/useLibraryUpload";
import { initial } from "../data/collaboration";
import { DateLabel } from "./Home";
import { FilePreview } from "./Raw";
import Collaborative from "./Collaborative";
import LibraryName, { changedName } from "./LibraryName";
import { requireCurrentAccount } from "../data/api";

const all = "全部文档",
  mine = "我的文档";
const pageSize = 50;

function ItemIcon({ kind }: { kind: string }) {
  if (kind === "folder") return <Folder size={17} />;
  return kind === "file" ? <File size={17} /> : <FileText size={17} />;
}
function FileUpload(
  props: WorkspaceProps & { folder: string; item?: LibraryItem },
) {
  const { folder, item } = props;
  const { busy, send } = useLibraryUpload(props);
  return (
    <label className="btn btn-outline file-chooser">
      <Upload size={15} />
      {busy ? "正在解析…" : item ? "替换文件" : "上传文件"}
      <input
        type="file"
        disabled={busy}
        accept={formats}
        aria-label={item ? "替换文件" : "上传文件"}
        onChange={(e) => {
          void send(e.target.files?.[0], folder, item);
          e.target.value = "";
        }}
      />
    </label>
  );
}

export function EditItem({
  info,
  selected,
  go,
  refresh,
  item,
  close,
}: WorkspaceProps & { item: LibraryItem; close: () => void }) {
  const [draft, edit] = useState(item);
  const mutation = useMutation(saveLibraryItem, {
    networkMode: "always",
    retry: false,
    onMutate: () => requireCurrentAccount(info.principal.id),
    onError: () => refresh(),
  });
  const isDoc = item.kind === "doc";
  const title = item.id ? "重命名或移动" : isDoc ? "新建文档" : "新建文件夹";
  const ancestors = useMemo(
    () => libraryPaths(info.libraryDocs),
    [info.libraryDocs],
  );
  const label = useMemo(
    () => libraryLabels(info.libraryDocs),
    [info.libraryDocs],
  );
  const folders = info.libraryDocs.filter(
    (f) =>
      f.kind === "folder" &&
      (!item.id || !ancestors(f.id).some((parent) => parent.id === item.id)),
  );
  // This dialog can outlive a role change or a source access review.
  // Keep the typed title only while the original item remains visible.
  const current = info.libraryDocs.find((entry) => entry.id === item.id);
  const stale = !!current && changedName(item, current);
  const visible =
    info.can(saveLibraryItem) &&
    (!item.id || !!current) &&
    (!item.parent ||
      info.libraryDocs.some((entry) => entry.id === item.parent));
  useEffect(() => {
    if (!visible) close();
  }, [visible, close]);
  if (!visible) return null;
  function save(remove = false) {
    if (stale || mutation.isPending) return;
    mutation.mutate(
      {
        spaceId: info.id,
        item: remove ? item : draft,
        remove,
        initial: !item.id && isDoc ? initial("") : undefined,
      },
      {
        onSuccess({ id }) {
          close();
          refresh();
          if (remove && selected === item.id) go("library", item.parent);
          if (!remove && !item.id) go("library", id);
        },
      },
    );
  }
  return (
    <Dialog.Root
      open
      onOpenChange={(v) => {
        if (!v) close();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="scrim" />
        <Dialog.Content
          className="paper-dialog stack"
          aria-describedby={undefined}
        >
          <div className="bar">
            <Dialog.Title>{title}</Dialog.Title>
            <Dialog.Close aria-label="关闭" className="icon-btn">
              <X size={15} />
            </Dialog.Close>
          </div>
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              save();
            }}
          >
            <label className="control">
              名称
              <input
                className="input"
                autoFocus
                required
                maxLength={160}
                name="title"
                placeholder={isDoc ? "文档标题" : "名称"}
                value={draft.title}
                onChange={(e) => edit({ ...draft, title: e.target.value })}
              />
            </label>
            <label className="control">
              所在目录
              <select
                className="input"
                value={draft.parent}
                onChange={(e) => edit({ ...draft, parent: e.target.value })}
              >
                <option value="">文档库</option>
                {folders.map((f) => (
                  <option key={f.id} value={f.id}>
                    {label(f) === f.title
                      ? ancestors(f.id)
                          .map((p) => p.title)
                          .join(" / ")
                      : label(f)}
                  </option>
                ))}
              </select>
            </label>
            {stale ? (
              <p role="alert">目录中的名称或位置已变化，请关闭后重新编辑</p>
            ) : (
              mutation.error && <p role="alert">{message(mutation.error)}</p>
            )}
            <div className="row">
              {item.id && (
                <ConfirmDelete
                  className="btn btn-danger"
                  name={label(item)}
                  disabled={stale || mutation.isPending}
                  onDelete={() => save(true)}
                />
              )}
              <button
                type="button"
                className="btn btn-outline push"
                onClick={close}
              >
                取消
              </button>
              <button
                className="btn btn-primary"
                disabled={stale || mutation.isPending || !draft.title.trim()}
              >
                保存
              </button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
export default function Library(props: WorkspaceProps & { fetching: boolean }) {
  const { info, selected, go } = props;
  const author = info.user.name;
  const canEdit = info.can(saveLibraryItem);
  const items = info.libraryDocs;
  const label = useMemo(() => libraryLabels(items), [items]);
  const current = items.find((i) => i.id === selected);
  const folder = current?.kind === "folder" ? selected : current?.parent || "";
  const [query, search] = useState("");
  const [editing, edit] = useState<LibraryItem | null>(null);
  const [limit, setLimit] = useState(pageSize);
  const term = query.trim().toLowerCase();
  const tabs = selected ? [all] : [all, mine];
  const recent =
    !selected && !term
      ? items.filter((i) => i.kind !== "folder").slice(0, 4)
      : [];
  const matches = items.filter(
    (i) => !term || i.title.toLowerCase().includes(term),
  );
  const docs = term ? matches : matches.filter((i) => i.parent === folder);
  const add = (kind: string) =>
    edit(create(LibraryItemSchema, { kind, author, parent: folder }));
  const tools = (item: LibraryItem) =>
    canEdit && (
      <button
        aria-label={"管理" + label(item)}
        title="重命名、移动或删除"
        className="icon-btn"
        onClick={() => edit(item)}
      >
        <Ellipsis size={18} />
      </button>
    );
  const row = (item: LibraryItem) => (
    <div className="lib-file-row" key={item.id}>
      <LibraryName
        item={item}
        info={info}
        refresh={props.refresh}
        writable={canEdit}
        row={{
          label: label(item),
          icon: <ItemIcon kind={item.kind} />,
          open: () => go("library", item.id),
        }}
      />
      <small className="muted truncate">{item.author}</small>
      <DateLabel value={item.updated} />
      {tools(item)}
    </div>
  );
  return (
    <>
      {editing && (
        <EditItem {...props} item={editing} close={() => edit(null)} />
      )}
      <div
        className={
          "wide-container lib-home " +
          (current?.kind === "doc" ? "doc-path" : "")
        }
      >
        {current?.kind === "file" && canEdit && (
          <div className="lib-path">
            <FileUpload {...props} folder={folder} item={current} />
          </div>
        )}
        {selected && !current && (
          <p role="status">
            {props.fetching ? "正在读取文档…" : "找不到文档，可能已被移除。"}{" "}
            {!props.fetching && (
              <button className="text-link" onClick={props.refresh}>
                刷新目录
              </button>
            )}
          </p>
        )}
        {current?.kind === "file" && (
          <FilePreview
            key={current.version}
            item={current.id + "@" + current.version}
            library
            {...props}
          />
        )}
        {(!selected || current?.kind === "folder") && (
          <>
            <div className="bar">
              {current ? (
                <LibraryName
                  item={current}
                  info={info}
                  refresh={props.refresh}
                  writable={canEdit}
                />
              ) : (
                <h1 className="doc-title">文档库</h1>
              )}
              {canEdit && (
                <div className="row">
                  <FileUpload {...props} folder={folder} />
                  <button
                    className="btn btn-outline"
                    onClick={() => add("folder")}
                  >
                    <FolderPlus size={15} />
                    新建文件夹
                  </button>
                  <button
                    className="btn btn-primary"
                    onClick={() => add("doc")}
                  >
                    <Plus size={15} />
                    新建文档
                  </button>
                </div>
              )}
            </div>
            {recent.length > 0 && (
              <section className="lib-recent" aria-label="最近更新">
                <h2>最近更新</h2>
                <div className="lib-tray">
                  {recent.map((item) => (
                    <button
                      key={item.id}
                      title={label(item)}
                      aria-label={"打开最近更新的" + label(item)}
                      onClick={() => go("library", item.id)}
                    >
                      <ItemIcon kind={item.kind} />
                      <span className="truncate">{label(item)}</span>
                      <small className="truncate">{item.author}</small>
                      <DateLabel value={item.updated} />
                    </button>
                  ))}
                </div>
              </section>
            )}
            <Tabs.Root
              key={selected}
              defaultValue={all}
              onValueChange={() => setLimit(pageSize)}
            >
              <div className="bar filter-bar">
                <Tabs.List aria-label="文档筛选">
                  {tabs.map((t) => (
                    <Tabs.Trigger key={t} value={t}>
                      {t}
                    </Tabs.Trigger>
                  ))}
                </Tabs.List>
                <label className="shelf-find">
                  <Search size={15} />
                  <input
                    type="search"
                    aria-label="查找文档"
                    placeholder="查找文档"
                    value={query}
                    onChange={(e) => {
                      search(e.target.value);
                      setLimit(pageSize);
                    }}
                  />
                </label>
              </div>
              {tabs.map((tab) => {
                const entries =
                  tab === all ? docs : matches.filter((i) => i.isMine);
                return (
                  <Tabs.Content key={tab} value={tab}>
                    <div className="lib-file-row list-header">
                      <span>名称</span>
                      <span>创建者</span>
                      <span>最近更新</span>
                    </div>
                    {entries.length ? (
                      <>
                        {entries.slice(0, limit).map(row)}
                        {entries.length > limit && (
                          <button
                            className="btn lib-more"
                            onClick={() => setLimit((n) => n + pageSize)}
                          >
                            显示更多（还剩 {entries.length - limit} 项）
                          </button>
                        )}
                      </>
                    ) : (
                      <div className="empty-box">
                        {query ? "没有匹配文档" : "暂无文档"}
                      </div>
                    )}
                  </Tabs.Content>
                );
              })}
            </Tabs.Root>
          </>
        )}
      </div>
      {current?.kind === "doc" && (
        <Collaborative
          {...props}
          key={JSON.stringify([
            props.info.principal.id,
            props.space.id,
            current.id,
          ])}
          author={author}
          item={current}
        />
      )}
    </>
  );
}
