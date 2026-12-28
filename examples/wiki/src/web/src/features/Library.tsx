import {
  useEffect,
  useEffectEvent,
  useState,
  useRef,
  type CSSProperties,
} from "react";
import { create } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import {
  createSource,
  syncSource,
  updateSource,
} from "@gen/source/v1/source-SourceService_connectquery";
import {
  createWikiPage,
  updateWikiPage,
  saveLibraryItem,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import {
  LibraryItemSchema,
  type LivePeer,
  type LibraryItem,
} from "@gen/wiki/v1/wiki_pb";
import { Tabs } from "radix-ui";
import { message, type WorkspaceProps } from "../app/workspace";
import { ConfirmDelete } from "../components/ConfirmDelete";
import * as Y from "yjs";
import { FileText, Folder, MessageSquare, Plus, Upload } from "lucide-react";
import { api } from "../data/api";
import {
  position,
  connect,
  block,
  initial,
  patchText,
} from "../data/collaboration";

const tabs = ["全部", "我创建的"];
const blockKinds = ["段落", "标题", "列表", "待办", "提示", "代码"];

export default function Library({
  info,
  selected,
  space,
  go,
  notify,
  refresh,
}: WorkspaceProps) {
  const author = info.user.name;
  const canEdit = info.can(saveLibraryItem);
  const items = info.libraryDocs,
    current = items.find((entry) => entry.id === selected),
    folder = current?.kind === "folder" ? selected : current?.parent || "",
    [query, search] = useState(""),
    [editing, setEdit] = useState<LibraryItem | null>(null);
  const docs = items.filter((item) =>
    query
      ? item.title.toLowerCase().includes(query.toLowerCase())
      : item.parent === folder,
  );
  const crumbs: LibraryItem[] = [];
  const byId = new Map(items.map((item) => [item.id, item]));
  let root = byId.get(folder);
  while (root && !crumbs.includes(root)) {
    crumbs.unshift(root);
    root = byId.get(root.parent);
  }
  const change = useMutation(saveLibraryItem, {
    onError: (error) => notify(message(error)),
    onSuccess: refresh,
  });
  function save(item: LibraryItem, remove = false, text = "") {
    change.mutate(
      {
        spaceId: space.id,
        item,
        remove,
        initial: item.id || item.kind === "folder" ? undefined : initial(text),
      },
      {
        onSuccess({ id }) {
          setEdit(null);
          if (!remove) go("library", id);
          else if (current?.id === item.id) go("library", item.parent);
        },
      },
    );
  }
  const row = (item: LibraryItem) => (
    <div className="lib-file-row" key={item.id}>
      <button className="lib-file-main" onClick={() => go("library", item.id)}>
        {item.kind === "folder" ? <Folder size={17} /> : <FileText size={17} />}
        <span className="lib-file-title truncate">{item.title}</span>
      </button>
      <small className="muted">
        {item.author}　{item.updated}
      </small>
      {canEdit && <button onClick={() => setEdit(item)}>管理</button>}
    </div>
  );
  return (
    <>
      <div className="wide-container lib-home">
        <div className="row">
          <button onClick={() => go("library")}>文档库</button>
          {crumbs.map((entry) => (
            <button key={entry.id} onClick={() => go("library", entry.id)}>
              /　{entry.title}
            </button>
          ))}
          {current?.kind === "doc" && canEdit && (
            <button onClick={() => setEdit(current)}>重命名 / 移动</button>
          )}
        </div>
        {editing && canEdit && (
          <form
            className="panel flex flex-col gap-4"
            onSubmit={(event) => {
              event.preventDefault();
              save(editing);
            }}
          >
            <input
              className="input"
              autoFocus
              required
              name="title"
              aria-label="名称"
              placeholder={editing.kind === "doc" ? "文档标题" : "文件夹名称"}
              value={editing.title}
              onChange={(event) =>
                setEdit({ ...editing, title: event.target.value })
              }
            />
            <select
              name="parent"
              className="input"
              aria-label="所在目录"
              value={editing.parent}
              onChange={(event) =>
                setEdit({ ...editing, parent: event.target.value })
              }
            >
              <option value="">根目录</option>
              {items
                .filter(
                  (item) => item.kind === "folder" && item.id !== editing.id,
                )
                .map((entry) => (
                  <option key={entry.id} value={entry.id}>
                    {entry.title}
                  </option>
                ))}
            </select>
            <div className="row">
              <button className="btn btn-primary" disabled={change.isPending}>
                保存
              </button>
              <button type="button" onClick={() => setEdit(null)}>
                取消
              </button>
              {editing.id && (
                <ConfirmDelete
                  className="btn btn-danger"
                  name={byId.get(editing.id)?.title ?? editing.title}
                  disabled={change.isPending}
                  onDelete={() => save(editing, true)}
                />
              )}
            </div>
          </form>
        )}
        {current?.kind !== "doc" && (
          <>
            <div className="bar">
              <h1>{current?.title || "文档库"}</h1>
              {canEdit && (
                <div className="row">
                  <button
                    className="btn btn-primary"
                    onClick={() =>
                      setEdit(
                        create(LibraryItemSchema, {
                          parent: folder,
                          kind: "doc",
                          author,
                        }),
                      )
                    }
                  >
                    <Plus size={15} />
                    新建文档
                  </button>
                  <button
                    className="btn btn-outline"
                    onClick={() =>
                      setEdit(
                        create(LibraryItemSchema, {
                          parent: folder,
                          kind: "folder",
                          author,
                        }),
                      )
                    }
                  >
                    新建文件夹
                  </button>
                  <label className="btn btn-outline">
                    <Upload size={15} />
                    上传
                    <input
                      hidden
                      type="file"
                      accept=".txt,.md,.csv"
                      onChange={async (event) => {
                        const file = event.target.files?.[0];
                        if (!file) return;
                        try {
                          save(
                            create(LibraryItemSchema, {
                              kind: "doc",
                              parent: folder,
                              title: file.name,
                              author,
                            }),
                            false,
                            await file.text(),
                          );
                        } catch (error) {
                          notify(message(error));
                        }
                      }}
                    />
                  </label>
                </div>
              )}
            </div>
            {!folder && (
              <section>
                <h3>最近编辑</h3>
                <div className="mt-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
                  {items
                    .filter((entry) => entry.kind === "doc")
                    .slice(0, 4)
                    .map((entry) => (
                      <button
                        className="panel min-w-0 cursor-pointer text-left hover:bg-(--bg-hover)"
                        key={entry.id}
                        onClick={() => go("library", entry.id)}
                      >
                        <FileText size={18} />
                        <h3 className="mt-3 truncate text-sm">{entry.title}</h3>
                      </button>
                    ))}
                </div>
              </section>
            )}
            <Tabs.Root defaultValue="全部">
              <div className="bar">
                <Tabs.List aria-label="文档筛选">
                  {tabs.map((name) => (
                    <Tabs.Trigger key={name} value={name}>
                      {name}
                    </Tabs.Trigger>
                  ))}
                </Tabs.List>
                <input
                  className="input"
                  placeholder="查找文档"
                  value={query}
                  onChange={(event) => search(event.target.value)}
                />
              </div>
              {tabs.map((tab) => {
                const entries =
                  tab === "全部"
                    ? docs
                    : docs.filter((item) => item.author === author);
                return (
                  <Tabs.Content className="mt-4" key={tab} value={tab}>
                    {entries.length ? (
                      entries.map(row)
                    ) : (
                      <div className="empty-box">暂无文档</div>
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
          info={info}
          key={current.id}
          author={author}
          refresh={refresh}
          item={current}
          notify={notify}
          space={space}
        />
      )}
    </>
  );
}
type Cursor = Parameters<typeof connect>[3];
type Block = ReturnType<typeof block>;
type Comment = { id: string; author: string; text: string; at: number };
function readBlock(node: Block) {
  const id = node.get("id");
  const kind = node.get("type");
  const text = node.get("text");
  if (
    typeof id === "string" &&
    typeof kind === "string" &&
    text instanceof Y.Text
  )
    return { id, kind, text, node };
}

function Collaborative({
  info,
  author,
  refresh,
  item,
  notify,
  space,
}: Pick<WorkspaceProps, "refresh" | "notify" | "space" | "info"> & {
  author: string;
  item: LibraryItem;
}) {
  const [writable, permission] = useState(false);
  // Observe current grants without reconnecting and losing unacknowledged edits.
  const principal = useEffectEvent(() => info.principal);
  const [doc] = useState(() => new Y.Doc()),
    [peer] = useState<Cursor>(() => ({
      client: crypto.randomUUID(),
      author,
      focus: "",
    })),
    [peers, setPeers] = useState<LivePeer[]>([]),
    [status, setStatus] = useState("连接中"),
    [comments, toggle] = useState(true),
    [, redraw] = useState(0),
    [linkFallback, setLinkFallback] = useState(""),
    [reply, setReply] = useState("");
  const blocks = doc.getArray<Block>("blocks"),
    thread = doc.getArray<Comment>("comments");
  const entries = blocks.toArray().map(readBlock);
  useEffect(() => {
    const draw = () => redraw((value) => value + 1);
    doc.on("update", draw);
    const stop = connect(
      space.id,
      item.id,
      doc,
      peer,
      setPeers,
      setStatus,
      permission,
      principal,
    );
    return () => {
      doc.off("update", draw);
      stop();
    };
  }, [doc, space.id, item.id, peer]);
  function add(index: number, kind: string) {
    blocks.insert(index, [block(kind)]);
  }
  const previous = info.sources.find(
    (entry) => entry.config.document_id === item.id,
  );
  const published = info.pages.some(
    (entry) => entry.pageKey === "library/" + item.id,
  );
  const publishable =
    info.can(previous ? updateSource : createSource) &&
    info.can(syncSource) &&
    info.can(published ? updateWikiPage : createWikiPage);
  async function publish() {
    try {
      const content = entries
        .map((entry) => {
          if (!entry) throw Error("无效的文档区块");
          return (entry.kind === "标题" ? "## " : "") + entry.text.toString();
        })
        .join("\n\n");
      await api.publish(
        space.id,
        item.id,
        item.title,
        content,
        previous?.id ?? "",
      );
      refresh();
      notify("已发布到 Wiki");
    } catch (error) {
      notify(message(error));
    }
  }
  return (
    <div className="collab-shell">
      <article className="collab-paper">
        <div className="bar">
          <div className="presence-stack">
            {peers.map((entry) => (
              <span
                className="presence-avatar"
                key={entry.client}
                title={entry.author}
              >
                {entry.author.slice(-2)}
              </span>
            ))}
          </div>
          <small>
            {peers.length} 人在线 · {status}
          </small>
          <button onClick={() => toggle(!comments)} className="btn btn-outline">
            <MessageSquare size={14} />
            评论 {thread.length}
          </button>
          {writable && publishable && (
            <button className="btn btn-primary" onClick={publish}>
              发布到 Wiki
            </button>
          )}
        </div>
        <h1 className="doc-title">{item.title}</h1>
        <button
          className="btn btn-ghost btn-sm"
          onClick={async () => {
            const link =
              location.origin +
              "/#" +
              new URLSearchParams({ space: space.id, doc: item.id });
            try {
              await navigator.clipboard.writeText(link);
              setLinkFallback("");
              notify("协作链接已复制");
            } catch {
              setLinkFallback(link);
            }
          }}
        >
          复制协作链接
        </button>
        {linkFallback && (
          <input
            className="input my-2"
            autoFocus
            readOnly
            aria-label="协作链接"
            onFocus={(event) => event.currentTarget.select()}
            value={linkFallback}
          />
        )}
        <div className="bn-blocks">
          {entries.map(
            (entry, index) =>
              entry && (
                <TextBlock
                  key={entry.id}
                  {...entry}
                  {...{ doc, index, blocks, peer, peers, writable, add }}
                />
              ),
          )}
        </div>
        {writable && (
          <div className="row">
            {blockKinds.map((kind) => (
              <button
                className="btn btn-outline btn-xs"
                key={kind}
                onClick={() => add(blocks.length, kind)}
              >
                ＋ {kind}
              </button>
            ))}
          </div>
        )}
      </article>
      {comments && (
        <aside className="collab-comments">
          <h3>评论</h3>
          {thread.toArray().map((entry) => (
            <div className="comment-card" key={entry.id}>
              <small>
                {entry.author} · {new Date(entry.at).toLocaleTimeString()}
              </small>
              <p>{entry.text}</p>
            </div>
          ))}
          {writable && (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                if (reply.trim())
                  thread.push([
                    {
                      id: crypto.randomUUID(),
                      author,
                      text: reply.trim(),
                      at: Date.now(),
                    },
                  ]);
                setReply("");
              }}
            >
              <textarea
                className="input"
                placeholder="添加评论"
                value={reply}
                onChange={(event) => setReply(event.target.value)}
              />
              <button className="btn btn-primary">发送</button>
            </form>
          )}
        </aside>
      )}
    </div>
  );
}
function TextBlock({
  writable,
  node,
  kind,
  id,
  text,
  doc,
  peer,
  peers,
  index,
  blocks,
  add,
}: NonNullable<ReturnType<typeof readBlock>> & {
  writable: boolean;
  doc: Y.Doc;
  peer: Cursor;
  peers: LivePeer[];
  index: number;
  blocks: Y.Array<Block>;
  add(index: number, kind: string): void;
}) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const value = text.toString();
  useEffect(() => {
    const field = ref.current;
    if (!field) return;
    field.style.height = "auto";
    field.style.height = field.scrollHeight + "px";
  }, [value]);
  return (
    <section className="edit-block">
      {writable && (
        <div className="row">
          <select
            aria-label="段落类型"
            value={kind}
            onChange={(event) => node.set("type", event.target.value)}
          >
            {blockKinds.map((type) => (
              <option key={type}>{type}</option>
            ))}
          </select>
          <button onClick={() => add(index + 1, "段落")}>＋</button>
          <button onClick={() => blocks.delete(index, 1)}>删除</button>
          {peers
            .filter(
              (entry) => entry.client !== peer.client && entry.focus === id,
            )
            .map((entry) => (
              <small className="tag tag-accent" key={entry.client}>
                {entry.author} 正在编辑
              </small>
            ))}
        </div>
      )}
      <div className="edit-line">
        {kind === "列表" && "•"}
        {kind === "待办" && (
          <input
            type="checkbox"
            disabled={!writable}
            checked={!!node.get("done")}
            onChange={(event) => node.set("done", event.target.checked)}
          />
        )}
        {peers
          .filter(
            (entry) =>
              entry.client !== peer.client &&
              entry.focus === id &&
              entry.cursor,
          )
          .map((entry) => (
            <Caret key={entry.client} {...{ doc, text, entry, value }} />
          ))}
        <textarea
          readOnly={!writable}
          ref={ref}
          rows={1}
          aria-label={"正文 " + (index + 1)}
          placeholder="开始输入…"
          className={
            kind === "标题"
              ? "bn-h"
              : kind === "提示"
                ? "bn-callout"
                : kind === "代码"
                  ? "bn-code"
                  : ""
          }
          value={value}
          onFocus={(event) =>
            peer.point?.(id, text, event.currentTarget.selectionStart)
          }
          onSelect={(event) =>
            peer.point?.(id, text, event.currentTarget.selectionStart)
          }
          onBlur={() => peer.point?.("")}
          onChange={(event) => {
            patchText(doc, text, event.target.value);
            peer.point?.(id, text, event.currentTarget.selectionStart);
          }}
        />
      </div>
    </section>
  );
}
function Caret({
  doc,
  text,
  entry,
  value,
}: {
  doc: Y.Doc;
  text: Y.Text;
  entry: LivePeer;
  value: string;
}) {
  const index = position(doc, text, entry.cursor);
  if (index == null) return null;
  const hue =
    Array.from(entry.client).reduce(
      (sum, letter) => sum + letter.charCodeAt(0),
      0,
    ) % 360;
  const color: CSSProperties & { "--peer": string } = {
    "--peer": "hsl(" + hue + " 68% 42%)",
  };
  return (
    <div className="cursor-mirror" aria-hidden="true">
      {value.slice(0, index)}
      <i className="remote-caret" style={color}>
        <b>{entry.author}</b>
      </i>
      {value.slice(index)}
    </div>
  );
}
