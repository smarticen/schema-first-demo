import React, { useEffect, useState, useRef } from "react";
import * as Y from "yjs";
import { FileText, Folder, MessageSquare, Plus, Upload } from "lucide-react";
import { api } from "./api";
import { position, connect, block, initial, patchText } from "./collaboration";

export default function Library({
  info,
  selected,
  space,
  go,
  notify,
  refresh,
}) {
  const author = info.user.name;
  const items = info.libraryDocs || [],
    current = items.find((entry) => entry.id === selected),
    path = "spaces/" + space.id + "/library",
    folder = current?.kind === "folder" ? selected : current?.parent || "",
    [query, search] = useState(""),
    [tab, filter] = useState("全部"),
    [editing, setEdit] = useState(null);
  const docs = items.filter(
    (item) =>
      (query
        ? item.title.toLowerCase().includes(query.toLowerCase())
        : (item.parent || "") === folder) &&
      (tab === "全部" || item.author === author),
  );
  const crumbs = [];
  let root = items.find((entry) => entry.id === folder);
  while (root) {
    crumbs.unshift(root);
    root = items.find((entry) => entry.id === root.parent);
  }
  async function save(item, remove = false, text = "") {
    try {
      const { id } = await api(path, {
        item,
        remove,
        initial: item.id || item.kind === "folder" ? undefined : initial(text),
      });
      setEdit(null);
      refresh();
      if (!remove) go("library", id);
      else if (current?.id === item.id) go("library", item.parent);
    } catch (error) {
      notify(error.message);
    }
  }
  const row = (item) => (
    <div className="lib-file-row" key={item.id}>
      <button className="lib-file-main" onClick={() => go("library", item.id)}>
        {item.kind === "folder" ? <Folder size={17} /> : <FileText size={17} />}
        <span className="lib-file-title">{item.title}</span>
      </button>
      <small className="muted">
        {item.author}　{item.updated}
      </small>
      {info.canEdit && <button onClick={() => setEdit(item)}>管理</button>}
    </div>
  );
  return (
    <>
      <div
        className={
          "wide-container lib-home " + (info.canEdit ? "" : "reader-only")
        }
      >
        <div className="row">
          <button onClick={() => go("library")}>文档库</button>
          {crumbs.map((entry) => (
            <button key={entry.id} onClick={() => go("library", entry.id)}>
              /　{entry.title}
            </button>
          ))}
          {current?.kind === "doc" && info.canEdit && (
            <button onClick={() => setEdit(current)}>重命名 / 移动</button>
          )}
        </div>
        {editing && (
          <form
            className="panel stack"
            onSubmit={(event) => {
              event.preventDefault();
              save({
                ...editing,
                ...Object.fromEntries(new FormData(event.currentTarget)),
              });
            }}
          >
            <input
              className="input"
              autoFocus
              required
              name="title"
              aria-label="名称"
              placeholder={editing.kind === "doc" ? "文档标题" : "文件夹名称"}
              defaultValue={editing.title}
            />
            <select
              name="parent"
              className="input"
              defaultValue={editing.parent}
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
              <button className="btn btn-primary">保存</button>
              <button type="button" onClick={() => setEdit(null)}>
                取消
              </button>
              {editing.id && (
                <button
                  type="button"
                  className="btn btn-danger"
                  onClick={() => confirm("确认删除？") && save(editing, true)}
                >
                  删除
                </button>
              )}
            </div>
          </form>
        )}
        {current?.kind !== "doc" && (
          <>
            <div className="bar">
              <h1>{current?.title || "文档库"}</h1>
              <div className="row">
                <button
                  className="btn btn-primary"
                  onClick={() =>
                    setEdit({ parent: folder, kind: "doc", author })
                  }
                >
                  <Plus size={15} />
                  新建文档
                </button>
                <button
                  className="btn btn-outline"
                  onClick={() =>
                    setEdit({ parent: folder, kind: "folder", author })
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
                      const file = event.target.files[0];
                      if (file)
                        await save(
                          {
                            kind: "doc",
                            parent: folder,
                            title: file.name,
                            author,
                          },
                          false,
                          await file.text(),
                        );
                    }}
                  />
                </label>
              </div>
            </div>
            {!folder && (
              <section>
                <h3>最近编辑</h3>
                <div className="cards">
                  {items
                    .filter((entry) => entry.kind === "doc")
                    .slice(0, 4)
                    .map((entry) => (
                      <button
                        className="panel"
                        key={entry.id}
                        onClick={() => go("library", entry.id)}
                      >
                        <FileText size={18} />
                        <h3>{entry.title}</h3>
                      </button>
                    ))}
                </div>
              </section>
            )}
            <div className="bar">
              <div role="tablist">
                {["全部", "我创建的"].map((name) => (
                  <button
                    role="tab"
                    key={name}
                    aria-selected={name === tab}
                    onClick={() => filter(name)}
                  >
                    {name}
                  </button>
                ))}
              </div>
              <input
                className="input"
                placeholder="查找文档"
                value={query}
                onChange={(event) => search(event.target.value)}
              />
            </div>
            {docs.map(row)}
            {!docs.length && <div className="empty-box">暂无文档</div>}
          </>
        )}
      </div>
      {current?.kind === "doc" && (
        <Collaborative
          sources={info.sources}
          key={current.id}
          author={author}
          refresh={refresh}
          item={current}
          path={path + "/" + current.id + "/sync"}
          notify={notify}
          space={space}
        />
      )}
    </>
  );
}
function Collaborative({
  sources,
  author,
  refresh,
  item,
  path,
  notify,
  space,
}) {
  const [writable, permission] = useState(false);
  const [doc] = useState(() => new Y.Doc()),
    [peer] = useState(() => ({
      client: crypto.randomUUID(),
      author,
      focus: "",
    })),
    [peers, setPeers] = useState([]),
    [status, setStatus] = useState("连接中"),
    [comments, toggle] = useState(true),
    [, redraw] = useState(0),
    [reply, setReply] = useState("");
  const blocks = doc.getArray("blocks"),
    thread = doc.getArray("comments");
  useEffect(() => {
    const draw = () => redraw((value) => value + 1);
    doc.on("update", draw);
    const stop = connect(path, doc, peer, setPeers, setStatus, permission);
    return () => {
      doc.off("update", draw);
      stop();
    };
  }, [doc, path, peer]);
  function add(index, kind) {
    blocks.insert(index, [block(kind)]);
  }
  async function publish() {
    try {
      const content = blocks
        .toArray()
        .map(
          (node) =>
            (node.get("type") === "标题" ? "## " : "") +
            node.get("text").toString(),
        )
        .join("\n\n");
      const previous = sources.find(
        (entry) => entry.config?.document_id === item.id,
      );
      const source = await api(
        previous
          ? "sources/" + previous.id + "?update_mask=name,config"
          : "sources",
        {
          id: previous?.id,
          version: previous?.version,
          space_id: space.id,
          name: item.title,
          source_type: "reference",
          config: { content, document_id: item.id },
        },
        previous ? "PUT" : "POST",
      );
      const synced = await api("sources/" + source.id + "/sync", {});
      const key = "library/" + item.id;
      const pages = await api(
        "wiki-pages?space_id=" +
          space.id +
          "&filter=" +
          encodeURIComponent('page_key = "' + key + '"'),
      );
      const page = pages.wiki_pages?.find((entry) => entry.page_key === key);
      await api(
        page
          ? "wiki-pages/" +
              page.id +
              "?update_mask=title,markdown_body,source_refs"
          : "wiki-pages",
        {
          id: page?.id,
          version: page?.version,
          title: item.title,
          page_key: key,
          space_id: space.id,
          markdown_body: content,
          source_refs: [source.id + "@" + synced.sync_cursor],
        },
        page ? "PUT" : "POST",
      );
      refresh();
      notify("已发布到 Wiki");
    } catch (error) {
      notify(error.message);
    }
  }
  return (
    <div className={"collab-shell " + (writable ? "" : "reader-only")}>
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
          <button
            className="btn btn-primary"
            disabled={!writable}
            onClick={publish}
          >
            发布到 Wiki
          </button>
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
              notify("协作链接已复制");
            } catch {
              prompt("协作链接", link);
            }
          }}
        >
          复制协作链接
        </button>
        <div className="bn-blocks">
          {blocks.toArray().map((node, index) => (
            <TextBlock
              key={node.get("id")}
              {...{ doc, node, index, blocks, peer, peers, writable, add }}
            />
          ))}
        </div>
        <div className="row">
          {["段落", "标题", "列表", "待办", "提示", "代码"].map((kind) => (
            <button
              className="btn btn-outline btn-xs"
              key={kind}
              onClick={() => add(blocks.length, kind)}
            >
              ＋ {kind}
            </button>
          ))}
        </div>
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
        </aside>
      )}
    </div>
  );
}
function TextBlock({ writable, node, doc, peer, peers, index, blocks, add }) {
  const text = node.get("text"),
    kind = node.get("type"),
    id = node.get("id"),
    ref = useRef();
  const value = text.toString();
  useEffect(() => {
    const field = ref.current;
    field.style.height = "auto";
    field.style.height = field.scrollHeight + "px";
  }, [value]);
  return (
    <section className="edit-block">
      <div className="row">
        <select
          aria-label="段落类型"
          value={kind}
          onChange={(event) => node.set("type", event.target.value)}
        >
          {["段落", "标题", "列表", "待办", "提示", "代码"].map((type) => (
            <option key={type}>{type}</option>
          ))}
        </select>
        <button onClick={() => add(index + 1, "段落")}>＋</button>
        <button onClick={() => blocks.delete(index, 1)}>删除</button>
        {peers
          .filter((entry) => entry.client !== peer.client && entry.focus === id)
          .map((entry) => (
            <small className="tag tag-accent" key={entry.client}>
              {entry.author} 正在编辑
            </small>
          ))}
      </div>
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
            { 标题: "bn-h", 提示: "bn-callout", 代码: "bn-code" }[kind] || ""
          }
          value={value}
          onFocus={(event) => peer.point(id, text, event.target.selectionStart)}
          onSelect={(event) =>
            peer.point(id, text, event.target.selectionStart)
          }
          onBlur={() => peer.point("")}
          onChange={(event) => {
            patchText(doc, text, event.target.value);
            peer.point(id, text, event.target.selectionStart);
          }}
        />
      </div>
    </section>
  );
}
function Caret({ doc, text, entry, value }) {
  const index = position(doc, text, entry.cursor);
  if (index == null) return null;
  const hue =
    Array.from(entry.client).reduce(
      (sum, letter) => sum + letter.charCodeAt(0),
      0,
    ) % 360;
  return (
    <div className="cursor-mirror" aria-hidden="true">
      {value.slice(0, index)}
      <i
        className="remote-caret"
        style={{ "--peer": "hsl(" + hue + " 68% 42%)" }}
      >
        <b>{entry.author}</b>
      </i>
      {value.slice(index)}
    </div>
  );
}
