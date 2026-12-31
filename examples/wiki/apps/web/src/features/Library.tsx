import { ui } from "@client/pages/actions";
import { changedName } from "@client/wiki/rules";
import { useEffect, useState } from "react";
import { saveLibraryItem } from "@client/wiki/v1/wiki-WikiService_connectquery";
import type { LibraryItem } from "@client/wiki/v1/wiki_pb";
import { Tabs } from "radix-ui";
import {
  NamedOptions,
  ConfirmDelete,
  PaperDialog,
  InputField,
  SelectField,
} from "../components/controls";
import {
  File,
  FileText,
  Folder,
  FolderPlus,
  Plus,
  Upload,
  Ellipsis,
} from "lucide-react";
import {
  addLibraryEntry,
  message,
  type WorkspaceProps,
} from "../app/workspace";
import { formats, useLibraryUpload } from "../data/useLibraryUpload";
import { initial } from "../data/collaboration";
import { DateLabel, shelfFind } from "./Home";
import { FilePreview } from "./Raw";
import Collaborative from "./Collaborative";
import LibraryName, { useDirectoryMutation } from "./LibraryName";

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
  const mutation = useDirectoryMutation(info.principal.id, refresh);
  const isDoc = item.kind === "doc";
  const title = item.id ? "重命名或移动" : isDoc ? "新建文档" : "新建文件夹";
  const { libraryDocs: items } = info;
  const { label, paths, byId } = info.library;
  const folders = items.flatMap((f) => {
    if (f.kind !== "folder") return [];
    const path = paths(f.id);
    if (item.id && path.some((parent) => parent.id === item.id)) return [];
    const name = label(f);
    return [
      {
        id: f.id,
        title: name === f.title ? path.map((p) => p.title).join(" / ") : name,
      },
    ];
  });
  // This dialog can outlive a role change or a source access review.
  // Keep the typed title only while the original item remains visible.
  const current = byId.get(item.id);
  const stale = !!current && changedName(item, current);
  const locked = stale || mutation.isPending;
  const visible =
    info.can(saveLibraryItem) &&
    (!item.id || !!current) &&
    (!item.parent || byId.has(item.parent));
  useEffect(() => {
    if (!visible) close();
  }, [visible, close]);
  if (!visible) return null;
  function save(remove = false) {
    if (locked) return;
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
    <PaperDialog
      open
      onClose={close}
      title={title}
      contentClassName="paper-dialog stack"
      closeSize={15}
    >
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <InputField
          label="名称"
          autoFocus
          required
          maxLength={160}
          name="title"
          placeholder={isDoc ? "文档标题" : "名称"}
          value={draft.title}
          onChange={(e) => edit({ ...draft, title: e.target.value })}
        />
        <SelectField
          label="所在目录"
          value={draft.parent}
          onChange={(e) => edit({ ...draft, parent: e.target.value })}
        >
          <option value="">文档库</option>
          <NamedOptions items={folders} />
        </SelectField>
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
              disabled={locked}
              onDelete={() => save(true)}
            />
          )}
          {ui.outline("取消", close, { className: "btn btn-outline push" })}
          {ui.primary("保存", "submit", {
            disabled: locked || !draft.title.trim(),
          })}
        </div>
      </form>
    </PaperDialog>
  );
}
export default function Library(props: WorkspaceProps & { fetching: boolean }) {
  const { info, selected, go } = props;
  const canEdit = info.can(saveLibraryItem);
  const items = info.libraryDocs;
  const { label, byId, folders } = info.library;
  const current = byId.get(selected);
  const folder = current?.kind === "folder" ? selected : current?.parent || "";
  const [query, search] = useState("");
  const [limit, setLimit] = useState(pageSize);
  const term = query.trim().toLowerCase();
  const recent =
    !selected && !term
      ? items.filter((i) => i.kind !== "folder").slice(0, 4)
      : [];
  const matches = term
    ? items.filter((i) => i.title.toLowerCase().includes(term))
    : items;
  const docs = term ? matches : (folders.get(folder) ?? []);
  const tabs = [{ title: all, entries: docs }];
  if (!selected)
    tabs.push({ title: mine, entries: matches.filter((item) => item.isMine) });
  const editable = { info, refresh: props.refresh, writable: canEdit };
  const tools = (item: LibraryItem) =>
    canEdit &&
    ui.icon(
      <Ellipsis size={18} />,
      () => props.open({ kind: "管理文档", item }),
      { "aria-label": "管理" + label(item), title: "重命名、移动或删除" },
    );
  const row = (item: LibraryItem) => (
    <div className="lib-file-row" key={item.id}>
      <LibraryName
        item={item}
        {...editable}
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
            {!props.fetching && ui.link("刷新目录", props.refresh)}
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
                <LibraryName item={current} {...editable} />
              ) : (
                <h1 className="doc-title">文档库</h1>
              )}
              {canEdit && (
                <div className="row">
                  <FileUpload {...props} folder={folder} />
                  {ui.outline(
                    "新建文件夹",
                    () => addLibraryEntry(props, folder, "folder"),
                    { icon: FolderPlus },
                  )}
                  {ui.primary(
                    "新建文档",
                    () => addLibraryEntry(props, folder, "doc"),
                    { icon: Plus },
                  )}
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
              defaultValue={all}
              onValueChange={() => setLimit(pageSize)}
            >
              <div className="bar filter-bar">
                <Tabs.List aria-label="文档筛选">
                  {tabs.map(({ title }) => (
                    <Tabs.Trigger key={title} value={title}>
                      {title}
                    </Tabs.Trigger>
                  ))}
                </Tabs.List>
                {shelfFind(
                  "查找文档",
                  query,
                  (text) => {
                    search(text);
                    setLimit(pageSize);
                  },
                  "search",
                )}
              </div>
              {tabs.map(({ title, entries }) => (
                <Tabs.Content key={title} value={title}>
                  <div className="lib-file-row list-header">
                    <span>名称</span>
                    <span>创建者</span>
                    <span>最近更新</span>
                  </div>
                  {entries.slice(0, limit).map(row)}
                  {entries.length > limit &&
                    ui.button(
                      `显示更多（还剩 ${entries.length - limit} 项）`,
                      () => setLimit((n) => n + pageSize),
                      { className: "btn lib-more" },
                    )}
                  {!entries.length && (
                    <div className="empty-box">
                      {query ? "没有匹配文档" : "暂无文档"}
                    </div>
                  )}
                </Tabs.Content>
              ))}
            </Tabs.Root>
          </>
        )}
      </div>
      {current?.kind === "doc" && (
        <Collaborative
          {...props}
          key={JSON.stringify([info.principal.id, info.id, current.id])}
          author={info.user.name}
          item={current}
        />
      )}
    </>
  );
}
