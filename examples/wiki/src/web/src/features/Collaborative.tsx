import {
  useCallback,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useState,
  useRef,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { Link2, MessageSquare, Plus, Undo2, Redo2 } from "lucide-react";
import BlockTools, { FormatLabel } from "./BlockTools";
import { capturedInput } from "./capturedInput";
import {
  atBlock,
  hasOrder,
  historyFor,
  insertBlocks,
  moveBlock,
  orderedBlocks,
} from "../data/blockOrder";
import * as Y from "yjs";
import { useMutation } from "@connectrpc/connect-query";
import {
  saveCompleteDocument,
  saveLibraryItem,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type { DocumentStatusResponse, LibraryItem } from "@gen/wiki/v1/wiki_pb";
import { requireCurrentAccount } from "../data/api";
import type { DraftBuffer } from "../data/drafts";
import DocumentComments, { type CommentDraft } from "./DocumentComments";
import DraftRecoveryPanel from "./DraftRecoveryPanel";
import { useBlockSelection } from "./useBlockSelection";
import {
  codeIndent,
  editBlocks,
  slashChoices,
  typedShortcut,
  trackSelection,
  localDraftText,
  joinBlocks,
  nextKind,
  readBlock,
  replaceSelection,
  type Block,
  type Focus,
} from "../data/blockEditing";
import { message, type WorkspaceProps } from "../app/workspace";
import {
  type LivePeer,
  type DraftRecovery,
  type CommentAnchor,
  commentAnchor,
  position,
  connect,
  observedSnapshot,
  block,
  patchText,
  readComments,
} from "../data/collaboration";

import {
  inlineLayout,
  formattedSplit,
  markers as inlineMarkers,
  styleKey,
  toggleStyle,
  type Style,
} from "../data/inlineFormat";
import LiveIllustration, { illustration } from "./LiveIllustration";
import LiveTable from "./LiveTable";
import LibraryName, { type NameDraft } from "./LibraryName";
import { liveTables } from "../data/liveTable";
import { focusBlock, LiveText, SelectionTools } from "./LiveText";

const markers = {
  表格: "",
  段落: "",
  标题: "#",
  列表: "-",
  待办: "[]",
  提示: ">",
  代码: "```",
};
type Cursor = Parameters<typeof connect>[3];
type EditorProps = Pick<
  WorkspaceProps,
  "refresh" | "notify" | "space" | "info"
> & {
  author: string;
  item: LibraryItem;
};

// Library keys this boundary by principal, space and document. The title
// stays in memory only, apart from the Yjs update and its local backup.
type RoomBuffer = DraftBuffer & { title?: NameDraft & { grant: string } };
export default function Collaborative(props: EditorProps) {
  const [generation, next] = useState(0);
  const [kept] = useState<RoomBuffer>(() => ({}));
  const reopen = useCallback(() => next((n) => n + 1), []);
  return <Editor key={generation} {...props} kept={kept} reopen={reopen} />;
}

function previewPending(doc: Y.Doc, delta: Uint8Array) {
  const preview = new Y.Doc();
  try {
    Y.applyUpdate(preview, Y.encodeStateAsUpdate(doc));
    Y.applyUpdate(preview, delta);
    const rows = orderedBlocks(preview.getArray<Block>("blocks")).map(
      readBlock,
    );
    return localDraftText(rows, readComments(preview.getArray("comments")), "");
  } finally {
    preview.destroy();
  }
}

function Editor({
  info,
  author,
  refresh,
  item,
  notify,
  space,
  kept,
  reopen,
}: EditorProps & { kept: RoomBuffer; reopen: () => void }) {
  const [writable, permission] = useState(false);
  const [orderSupported, supportOrder] = useState(false);
  const [revoked, setRevoked] = useState(false);
  const [recovery, setRecovery] = useState<DraftRecovery | null>();
  const [revision, setRevision] = useState<DocumentStatusResponse>();
  const [renaming, setRenaming] = useState(false);
  const [grant, setGrant] = useState<string>();
  const [resume, setResume] = useState<NameDraft>();
  const allowed = info.can(saveLibraryItem);
  useLayoutEffect(() => {
    if (!allowed || revoked || recovery || (revision && !writable)) {
      kept.title = undefined;
      setResume(undefined);
    }
  }, [allowed, revoked, recovery, revision, writable, kept]);
  const titleMismatch = !!revision && revision.title !== item.title;
  // A room can learn about a rename before the directory does. Reread
  // the directory entry, including its etag, without remounting Y.Doc.
  const observeRevision = useEffectEvent((state?: DocumentStatusResponse) => {
    if (state) {
      // Reconnecting with pending body edits creates a fresh Y.Doc.
      // Only restore a local title after the server confirms the same grant.
      if (state.grantId !== grant) {
        setGrant(state.grantId);
        if (!state.grantId || kept.title?.grant !== state.grantId)
          kept.title = undefined;
        setResume(kept.title);
      }
      supportOrder(state.supportsBlockOrder);
      if (state.title !== item.title) refresh();
    }
    setRevision(state);
  });
  const complete = useMutation(saveCompleteDocument, {
    networkMode: "always",
    onMutate: () => requireCurrentAccount(info.principal.id),
  });
  // Observe current grants without reconnecting and losing unacknowledged edits.
  const principal = useEffectEvent(() => info.principal);
  const recheck = useEffectEvent((lostAccess: boolean) => {
    if (lostAccess) setRevoked(true);
    refresh();
  });
  const [doc] = useState(() => new Y.Doc()),
    [peer] = useState<Cursor>(() => ({
      client: crypto.randomUUID(),
      author,
      focus: "",
    })),
    [peers, setPeers] = useState<LivePeer[]>([]),
    [status, setStatus] = useState("连接中"),
    [comments, toggle] = useState(false),
    [, redraw] = useState(0),
    [linkFallback, setLinkFallback] = useState(""),
    [draft, setDraft] = useState<CommentDraft>({ text: "" });
  const blocks = doc.getArray<Block>("blocks"),
    thread = doc.getArray<unknown>("comments");
  const discussion = readComments(thread);
  const entries = orderedBlocks(blocks).map(readBlock);
  const tables = liveTables(entries);
  const tableRows = new Set<number>();
  for (const [first, table] of tables) {
    for (let row = 0; row < table.length; row++) tableRows.add(first + row);
  }
  const [undo] = useState(() => historyFor(blocks));
  const focus = useRef<Focus | null>(null);
  const threadButton = useRef<HTMLButtonElement>(null);
  const selection = useBlockSelection({
    blocks,
    undo,
    focus,
    writable,
    notify,
  });
  useLayoutEffect(() => {
    if (!focus.current) return;
    const next = document.getElementById("block-" + focus.current.id);
    const target = focus.current;
    focus.current = null;
    focusBlock(next, target.position, target.end);
  });

  useEffect(() => {
    const draw = () => redraw((value) => value + 1);
    doc.on("update", draw);
    const stop = connect(space.id, item.id, doc, peer, {
      peers: setPeers,
      status: setStatus,
      revision: observeRevision,
      writable: permission,
      principal,
      denied: recheck,
      recovery: setRecovery,
      kept,
      reopen,
    });
    return () => {
      doc.off("update", draw);
      stop();
      undo.destroy();
      doc.destroy();
    };
  }, [doc, space.id, item.id, peer, undo, kept, reopen]);
  useEffect(() => {
    // The directory can also be renamed from the menu or another tab.
    peer.recheck?.();
  }, [peer, item.title]);
  if (revoked)
    return (
      <div role="alert" className="empty-box">
        已失去访问权限
        <button className="btn btn-outline" onClick={() => location.reload()}>
          重新载入
        </button>
      </div>
    );
  if (recovery === null)
    return (
      <div role="status" className="empty-box">
        {status}
      </div>
    );
  function save() {
    if (!writable || complete.isPending) return;
    if (renaming) {
      notify("请先确认或取消重命名");
      return;
    }
    if (titleMismatch) {
      notify("标题已变化，请核对后再保存完整修订");
      peer.recheck?.();
      return;
    }
    if (!revision) {
      notify("草稿仍在同步，请在保存完成后重新确认");
      return;
    }
    if (!revision.dirty) return;
    const snapshot = observedSnapshot(doc, revision.persisted);
    if (!snapshot) {
      notify("协作内容刚刚变化，请核对最新草稿后再保存");
      peer.recheck?.();
      return;
    }
    if (hasOrder(blocks) && !revision.supportsBlockOrder) {
      notify("当前服务器不支持区块排序，请更新服务后再完整保存");
      return;
    }
    // Freeze the rendered order with the same click as the Yjs snapshot.
    const orderedIds = revision.supportsBlockOrder
      ? entries.map((entry) => entry?.id ?? "")
      : [];
    if (orderedIds.includes("")) {
      notify("当前区块未完整显示，请重新载入文档");
      return;
    }
    complete.mutate(
      {
        spaceId: space.id,
        id: item.id,
        title: revision.title,
        baseVersion: revision.version,
        sequence: revision.sequence,
        snapshot,
        orderedIds,
      },
      {
        onSuccess() {
          setRevision(undefined);
          notify("完整修订已保存");
          refresh();
        },
        onError(error) {
          notify(message(error));
        },
        onSettled() {
          // Only retry reading the status. A new save always needs another click.
          peer.recheck?.();
        },
      },
    );
  }
  function annotate(anchor: CommentAnchor) {
    if (!writable) return;
    setDraft((current) => ({ ...current, anchor }));
    toggle(true);
  }
  function add(index: number, kind: string, value = "", position = 0) {
    if (!writable) return;
    const fresh = block(kind, value);
    editBlocks({ blocks, undo }, () => insertBlocks(blocks, index, [fresh]));
    focus.current = { id: String(fresh.get("id")), position };
  }
  function remove(index: number) {
    if (!writable) return;
    const selected = entries[index]?.node;
    if (selected)
      focus.current =
        replaceSelection({ blocks, undo }, [selected], []) ?? null;
  }
  function join(right: number) {
    if (!writable || tableRows.has(right) || tableRows.has(right - 1)) return;
    if (
      [right - 1, right].some((i) => {
        const entry = entries[i];
        return entry?.kind === "段落" && illustration(entry.text.toString());
      })
    )
      return;
    focus.current = joinBlocks({ blocks, undo }, right) ?? null;
  }
  function reorder(
    source: Block,
    destination: number,
    after: boolean,
    targetId?: string,
  ) {
    if (!writable || !orderSupported) return;
    const target = entries[destination];
    if (!target || (targetId !== undefined && targetId !== target.id)) return;
    const id = String(source.get("id"));
    const box = document.getElementById("block-" + id);
    if (!box || tableRows.has(destination)) return;
    const typed =
      box instanceof HTMLTextAreaElement || box instanceof HTMLInputElement;
    if (moveBlock({ blocks, undo }, source, target.node, after))
      focus.current = {
        id,
        position: typed ? (box.selectionStart ?? 0) : 0,
        end: typed ? (box.selectionEnd ?? undefined) : undefined,
      };
  }
  function history(redo: boolean) {
    if (!writable) return;
    const active = document.activeElement;
    const changed = redo ? undo.redo() : undo.undo();
    if (!changed || !(active instanceof HTMLTextAreaElement)) return;
    const index = Number(active.dataset.blockIndex);
    if (!Number.isInteger(index) || !blocks.length) return;
    const rows = orderedBlocks(blocks);
    const next = readBlock(
      rows.find((node) => "block-" + node.get("id") === active.id) ??
        rows[Math.min(index, rows.length - 1)],
    );
    if (next) focus.current = { id: next.id, position: active.selectionStart };
  }
  return (
    <div
      className="collab-shell"
      onKeyDown={(e) => {
        if (
          writable &&
          (e.metaKey || e.ctrlKey) &&
          e.key.toLowerCase() === "s"
        ) {
          e.preventDefault();
          if (!e.nativeEvent.isComposing && !e.repeat) save();
          return;
        }
        if (
          !writable ||
          !(e.metaKey || e.ctrlKey) ||
          e.nativeEvent.isComposing ||
          !["z", "y"].includes(e.key.toLowerCase()) ||
          !(e.target instanceof HTMLElement) ||
          !(
            e.target.id.startsWith("block-") ||
            e.target.closest(".live-table, .live-prose")
          )
        )
          return;
        e.preventDefault();
        history(e.shiftKey || e.key.toLowerCase() === "y");
      }}
    >
      <article className="collab-paper">
        <div className="edit-toolbar">
          <div className="presence-stack">
            {peers.slice(0, 3).map((entry) => (
              <span
                className="presence-avatar"
                key={entry.client}
                title={entry.author}
              >
                {Array.from(entry.author).slice(-2).join("")}
              </span>
            ))}
            {peers.length > 3 && (
              <span
                className="presence-avatar"
                title={peers
                  .slice(3)
                  .map((entry) => entry.author)
                  .join("、")}
              >
                +{peers.length - 3}
              </span>
            )}
          </div>
          <small role="status">
            {peers.length} 人在线 · {status}
            {revision &&
              (revision.dirty
                ? " · 待完整保存"
                : revision.version
                  ? " · 已完整保存"
                  : " · 暂无完整修订")}
          </small>
          {writable && (
            <div className="history-actions">
              <button
                className="icon-btn"
                aria-label="撤销"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => history(false)}
                disabled={!undo.canUndo()}
              >
                <Undo2 size={15} />
              </button>
              <button
                className="icon-btn"
                aria-label="重做"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => history(true)}
                disabled={!undo.canRedo()}
              >
                <Redo2 size={15} />
              </button>
            </div>
          )}
          {writable && (
            <button
              className="commit-document"
              type="button"
              title="将当前正文保存为完整修订（Ctrl / ⌘ + S）"
              disabled={
                renaming ||
                titleMismatch ||
                !revision?.dirty ||
                complete.isPending
              }
              onClick={save}
            >
              {complete.isPending ? "正在完整保存…" : "保存完整修订"}
            </button>
          )}
          <button
            ref={threadButton}
            onClick={() => toggle(!comments)}
            className="plain-action"
            aria-expanded={comments}
            aria-controls={comments ? "document-comments" : undefined}
          >
            <MessageSquare size={14} />
            评论 {discussion.length}
          </button>
          <button
            className="icon-btn"
            aria-label="复制协作链接"
            title="复制协作链接"
            onClick={async () => {
              const link = location.href;
              try {
                await navigator.clipboard.writeText(link);
                setLinkFallback("");
                notify("协作链接已复制");
              } catch {
                setLinkFallback(link);
              }
            }}
          >
            <Link2 size={16} />
          </button>
        </div>
        <LibraryName
          key={grant}
          item={item}
          paused={!writable && !revision && !recovery}
          resume={resume}
          onDraft={(draft) => {
            if (resume) setResume(undefined);
            kept.title = draft && grant ? { ...draft, grant } : undefined;
          }}
          info={info}
          refresh={refresh}
          writable={writable && grant !== undefined && !complete.isPending}
          roomTitle={revision?.title}
          onBusy={setRenaming}
          onSaved={() => {
            setRevision(undefined);
            peer.recheck?.();
          }}
        />

        {recovery && (
          <DraftRecoveryPanel
            recovery={recovery}
            read={() =>
              recovery.confirmation
                ? previewPending(doc, recovery.confirmation)
                : localDraftText(entries, discussion, draft.text)
            }
          />
        )}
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
        <span className="sr-only" aria-live="polite">
          {selection.selected.size
            ? "已选择 " + selection.selected.size + " 段"
            : ""}
        </span>
        <div className="bn-blocks" {...selection.handlers}>
          {entries.map((entry, index) => {
            if (!entry) return null;
            const table = tables.get(index);
            if (table)
              return (
                <section
                  key={entry.id}
                  data-selected={
                    table.rows.every((row) =>
                      selection.selected.has(row.node),
                    ) || undefined
                  }
                  className="edit-block"
                >
                  <LiveTable
                    {...{
                      table,
                      paragraphFocus: focus,
                      blocks,
                      writable,
                      undo,
                      peer,
                      peers,
                      annotate,
                    }}
                  />
                </section>
              );
            if (tableRows.has(index)) return null;
            return (
              <TextBlock
                key={entry.id}
                selected={selection.selected.has(entry.node)}
                move={
                  orderSupported
                    ? (index, after, id) =>
                        reorder(entry.node, index, after, id)
                    : undefined
                }
                {...entry}
                {...{
                  doc,
                  index,
                  blocks,
                  peer,
                  peers,
                  writable,
                  add,
                  remove,
                  join,
                  annotate,
                  undo,
                }}
              />
            );
          })}
        </div>
        {writable && (
          <button
            className="plain-action secondary add-block"
            onClick={() => add(blocks.length, "段落")}
          >
            <Plus size={15} />
            新增段落
          </button>
        )}
      </article>
      {comments && (
        <DocumentComments
          {...{ doc, entries, discussion, author, writable, draft, setDraft }}
          close={() => {
            toggle(false);
            threadButton.current?.focus();
          }}
        />
      )}
    </div>
  );
}
const leaveCode = "按 Esc 再按 Tab 或 Shift+Tab 可移出代码块，不修改正文";
function hint(kind: string) {
  if (kind === "代码")
    return "输入代码，Ctrl / ⌘ + Enter 新建段落，Esc 后按 Tab 移出";
  if (kind === "待办") return "待办事项";
  if (kind === "标题" || kind === "提示") return kind;
  return "输入文字，按 / 选择段落类型";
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
  remove,
  join,
  move,
  annotate,
  selected,
  undo,
}: NonNullable<ReturnType<typeof readBlock>> & {
  writable: boolean;
  doc: Y.Doc;
  peer: Cursor;
  peers: LivePeer[];
  index: number;
  blocks: Y.Array<Block>;
  add(index: number, kind: string, value?: string, position?: number): void;
  remove(index: number): void;
  join(right: number): void;
  move?: (index: number, after: boolean, targetId?: string) => void;
  annotate(anchor: CommentAnchor): void;
  selected: boolean;
  undo: Y.UndoManager;
}) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const value = text.toString();
  const [activeRich, holdRich] = useState(false);
  const [composing, compose] = useState(false);
  const picture = !composing && kind === "段落" && !!illustration(value);
  // A standalone '>' in an imported quotation is an empty quoted line.
  // Keep a just-typed '>' in the plain control until the shortcut resolves.
  const syntax = useMemo(() => inlineLayout(value), [value]);
  const quoting =
    value === ">" &&
    index > 0 &&
    readBlock(atBlock(blocks, index - 1))
      ?.text.toString()
      .startsWith(">");
  const rich =
    kind !== "代码" &&
    !picture &&
    !composing &&
    (activeRich || ((value !== ">" || quoting) && syntax.length > 0));
  const others = peers.filter(
    (entry) =>
      entry.client !== peer.client && entry.focus === id && entry.cursor,
  );
  const [chosen, choose] = useState<{ start: number; end: number }>();
  const restore = useRef<{ start: number; end: number } | null>(null);
  function selectionAt(start: number, end: number) {
    choose(start === end ? undefined : { start, end });
    peer.point?.(id, text, start);
  }
  function style(command: Style, start: number, end: number) {
    if (
      !writable ||
      text.toString() !== value ||
      atBlock(blocks, index) !== node
    )
      return;
    const result = toggleStyle(text, undo, start, end, command);
    if (result) restore.current = result;
  }
  useLayoutEffect(() => {
    const span = restore.current;
    restore.current = null;
    if (span)
      focusBlock(document.getElementById("block-" + id), span.start, span.end);
  });
  const [query, menu] = useState(""),
    [choice, highlight] = useState(0);
  const options = query && query === value ? slashChoices(query) : [];
  const slash = writable && !selected && !composing && options.length > 0;
  const formats = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const list = formats.current;
    const box = ref.current;
    if (!slash || !list || !box) return;
    const rect = box.getBoundingClientRect();
    const below =
      (window.visualViewport?.height ?? window.innerHeight) - rect.bottom;
    const above = rect.top - 54;
    list.classList.toggle("above", below < list.scrollHeight && above > below);
    list.style.maxHeight =
      Math.max(88, Math.min(420, Math.max(above, below) - 8)) + "px";
    const active = list.querySelector<HTMLElement>('[aria-selected="true"]');
    if (active) {
      const top = active.offsetTop,
        bottom = top + active.offsetHeight;
      if (top < list.scrollTop) list.scrollTop = top;
      else if (bottom > list.scrollTop + list.clientHeight)
        list.scrollTop = bottom - list.clientHeight;
    }
  }, [slash, choice, query]);
  const codeSelection = useRef<{ start: number; end: number } | null>(null);
  const selection = useRef<ReturnType<typeof trackSelection> | null>(null);
  const pending = useRef(false);
  const physicalEnter = useRef(false);
  const nativeTab = useRef(false);
  // Mobile keyboards can send beforeinput without a usable keydown. Let
  // the browser own composing, Shift+Enter, and literal code line breaks.
  const softEnter = useEffectEvent((event: InputEvent) => {
    const box = ref.current;
    if (
      !writable ||
      !box ||
      !event.cancelable ||
      event.isComposing ||
      pending.current ||
      physicalEnter.current ||
      kind === "代码" ||
      (event.inputType !== "insertLineBreak" &&
        event.inputType !== "insertParagraph") ||
      atBlock(blocks, index) !== node
    )
      return;
    event.preventDefault();
    if (slash) transform(options[choice]!, query);
    else split(box.selectionStart, box.selectionEnd);
  });
  useLayoutEffect(() => {
    const box = ref.current;
    if (!box) return;
    const stop = () => {
      selection.current?.destroy();
      selection.current = null;
    };
    const start = () => {
      stop();
      selection.current = trackSelection(text, () =>
        pending.current
          ? undefined
          : {
              start: box.selectionStart,
              end: box.selectionEnd,
              direction: box.selectionDirection,
            },
      );
    };
    const beforeInput = (event: InputEvent) => softEnter(event);
    if (box === document.activeElement) start();
    box.addEventListener("beforeinput", beforeInput);
    box.addEventListener("focus", start);
    box.addEventListener("blur", stop);
    return () => {
      stop();
      box.removeEventListener("beforeinput", beforeInput);
      box.removeEventListener("focus", start);
      box.removeEventListener("blur", stop);
    };
  }, [text, rich, picture]);
  useLayoutEffect(() => {
    const box = ref.current;
    if (!box) return;
    const range = selection.current?.consume();
    if (range && box === document.activeElement)
      box.setSelectionRange(range.start, range.end, range.direction);
    if (codeSelection.current && box === document.activeElement) {
      const { start, end } = codeSelection.current;
      box.setSelectionRange(start, end);
    }
    codeSelection.current = null;
    function size() {
      if (!box) return;
      box.style.height = "auto";
      box.style.height = box.scrollHeight + "px";
    }
    size();
    let width = box.clientWidth;
    const observer = new ResizeObserver(() => {
      if (width !== box.clientWidth || box.scrollHeight > box.clientHeight) {
        width = box.clientWidth;
        size();
      }
    });
    observer.observe(box);
    return () => observer.disconnect();
  }, [doc, text, value, kind, rich, picture]);
  function transform(type: string, command?: string, insertAfter = false) {
    if (!writable || atBlock(blocks, index) !== node) return;
    if (command !== undefined && text.toString() !== command) return;
    if (type === "表格") {
      // A table is projected from the ordinary document rows, not a
      // parallel data store. Preserve a non-empty paragraph on conversion.
      const start =
        !insertAfter && (command || !text.length) ? index : index + 1;
      const cells = ["|列 1|列 2|", "|---|---|", "|||"];
      const rows = cells.map((v) => block("段落", v));
      const first = start === index ? node : rows[0]!;
      const previous = start
        ? readBlock(atBlock(blocks, start - 1))
        : undefined;
      const next = readBlock(atBlock(blocks, index + 1));
      if (next?.text.toString().startsWith("|")) rows.push(block());
      editBlocks({ blocks, undo }, () => {
        if (start === index) {
          if (text.length) text.delete(0, text.length);
          node.set("type", "段落");
          node.delete("done");
          text.insert(0, cells[0]!);
          insertBlocks(blocks, start + 1, rows.slice(1));
        } else insertBlocks(blocks, start, rows);
        if (previous?.text.toString().startsWith("|"))
          insertBlocks(blocks, start, [block()]);
      });
      menu("");
      requestAnimationFrame(() => {
        focusBlock(document.getElementById("block-" + first.get("id")), 0, 3);
      });
      return;
    }
    editBlocks({ blocks, undo }, () => {
      if (command) text.delete(0, text.length);
      if (kind === "待办" && type !== "待办") node.delete("done");
      node.set("type", type);
    });
    menu("");
    ref.current?.focus();
  }
  function split(start: number, end: number) {
    if (!text.length && nextKind(kind) !== "段落") return transform("段落");
    editBlocks({ blocks, undo }, () => {
      const cut = rich
        ? formattedSplit(text.toString(), start, end)
        : { start, close: "", tail: text.toString().slice(end), cursor: 0 };
      text.delete(cut.start, text.length - cut.start);
      if (cut.close) text.insert(cut.start, cut.close);
      add(index + 1, nextKind(kind), cut.tail, cut.cursor);
    });
  }
  function mark(checked: boolean) {
    if (writable && kind === "待办" && atBlock(blocks, index) === node)
      editBlocks({ blocks, undo }, () => node.set("done", checked));
  }
  function chooseFormat(event: KeyboardEvent) {
    if (!slash) return false;
    if (event.key === "Escape") menu("");
    else if (event.key === "Enter" || (event.key === "Tab" && !event.shiftKey))
      transform(options[choice]!, query);
    else if (event.key === "ArrowDown" || event.key === "ArrowUp")
      highlight(
        (choice + options.length + (event.key === "ArrowDown" ? 1 : -1)) %
          options.length,
      );
    else return false;
    event.preventDefault();
    return true;
  }
  function moveTo(other: number, atEnd: boolean) {
    if (other < 0 || other >= blocks.length) return false;
    const entry = readBlock(atBlock(blocks, other));
    if (!entry) return false;
    const box = document.getElementById("block-" + entry.id);
    return focusBlock(box, atEnd ? entry.text.length : 0);
  }
  function keyboard(e: KeyboardEvent<HTMLTextAreaElement>) {
    physicalEnter.current = e.key === "Enter";
    if (
      e.nativeEvent.isComposing ||
      e.nativeEvent.keyCode === 229 ||
      pending.current ||
      atBlock(blocks, index) !== node
    ) {
      nativeTab.current = false;
      return;
    }
    // Tab normally indents code. Escape releases the next Tab in either
    // direction without inserting a paragraph or removing indentation.
    if (writable && kind === "代码" && e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      nativeTab.current = true;
      return;
    }
    if (e.key !== "Shift") {
      const leave = e.key === "Tab" && nativeTab.current;
      nativeTab.current = false;
      if (leave) return;
    }
    if (
      writable &&
      move &&
      e.shiftKey &&
      (e.ctrlKey || e.metaKey) &&
      (e.key === "ArrowUp" || e.key === "ArrowDown")
    ) {
      e.preventDefault();
      const down = e.key === "ArrowDown";
      if (!e.repeat) move(index + (down ? 1 : -1), down);
      return;
    }
    if (chooseFormat(e)) return;
    const { selectionStart: start, selectionEnd: end } = e.currentTarget;
    const command = e.ctrlKey || e.metaKey;
    const markStyle = styleKey(e.nativeEvent);
    if (writable && kind !== "代码" && markStyle && start < end) {
      e.preventDefault();
      style(markStyle, start, end);
      return;
    }
    if (!command && !e.shiftKey && !e.altKey && start === end) {
      const previous =
        start === 0 && (e.key === "ArrowLeft" || e.key === "ArrowUp");
      const next =
        end === text.length &&
        (e.key === "ArrowRight" || e.key === "ArrowDown");
      if ((previous || next) && moveTo(index + (previous ? -1 : 1), previous)) {
        e.preventDefault();
        return;
      }
    }
    if (!writable) return;
    if (
      command &&
      e.altKey &&
      (e.code === "KeyM" || e.key.toLowerCase() === "m")
    ) {
      e.preventDefault();
      annotate(commentAnchor(id, text, start, end));
      return;
    }
    if (command && e.key === "Enter" && (kind === "待办" || kind === "代码")) {
      e.preventDefault();
      if (kind === "代码") add(index + 1, "段落");
      else mark(!node.get("done"));
      return;
    }
    if (command || e.altKey) return;
    if (kind === "代码" && e.key === "Tab") {
      const edit = codeIndent(value, start, end, e.shiftKey);
      if (!edit) return;
      e.preventDefault();
      codeSelection.current = edit;
      editBlocks({ blocks, undo }, () => patchText(doc, text, edit.value));
      return;
    }
    if (e.key === "Enter" && !e.shiftKey && kind !== "代码") {
      e.preventDefault();
      split(start, end);
      return;
    }
    if (start !== end) return;
    if (e.key === "Backspace" && start === 0) {
      e.preventDefault();
      if (kind !== "段落") transform("段落");
      else if (index > 0) join(index);
    } else if (
      e.key === "Delete" &&
      end === text.length &&
      index + 1 < blocks.length
    ) {
      e.preventDefault();
      join(index + 1);
    }
  }
  function richKeyboard(
    event: globalThis.KeyboardEvent,
    start: number,
    end: number,
  ) {
    const key = event.key;
    const command = event.ctrlKey || event.metaKey;
    if (writable && atBlock(blocks, index) === node) {
      if (
        move &&
        event.shiftKey &&
        command &&
        (key === "ArrowUp" || key === "ArrowDown")
      ) {
        const down = key === "ArrowDown";
        if (!event.repeat) move(index + (down ? 1 : -1), down);
        return true;
      }
      const action = styleKey(event);
      if (action && start < end) {
        style(action, start, end);
        return true;
      }
      if (command && event.altKey && key.toLowerCase() === "m") {
        annotate(commentAnchor(id, text, start, end));
        return true;
      }
      if (command && key === "Enter" && kind === "待办") {
        mark(!node.get("done"));
        return true;
      }
      if (key === "Enter" && !event.shiftKey && !command && !event.altKey) {
        split(start, end);
        return true;
      }
      if (!command && start === end) {
        if (key === "Backspace" && start === 0) {
          if (kind !== "段落") transform("段落");
          else if (index > 0) join(index);
          return true;
        }
        if (key === "Delete" && end === text.length) {
          join(index + 1);
          return true;
        }
      }
    }
    if (!command && start === end && !event.shiftKey) {
      if (key === "ArrowLeft" && start === 0) return moveTo(index - 1, true);
      if (key === "ArrowRight" && end === text.length)
        return moveTo(index + 1, false);
      if (key === "ArrowUp" && !value.slice(0, start).includes("\n"))
        return moveTo(index - 1, true);
      if (key === "ArrowDown" && !value.slice(end).includes("\n"))
        return moveTo(index + 1, false);
    }
    return false;
  }
  return (
    <section
      className="edit-block"
      data-selected={selected || undefined}
      data-drop-id={id}
      data-drop-index={index}
    >
      {writable && !selected && chosen && !picture && kind !== "代码" && (
        <SelectionTools
          pressed={syntax.flatMap((r) =>
            r.style &&
            Object.hasOwn(inlineMarkers, r.style) &&
            r.outer &&
            r.outer.from <= chosen.start &&
            r.outer.to >= chosen.end
              ? [r.style as Style]
              : [],
          )}
          onStyle={(command) => style(command, chosen.start, chosen.end)}
          onComment={() =>
            annotate(commentAnchor(id, text, chosen.start, chosen.end))
          }
        />
      )}
      {writable && (
        <BlockTools
          {...{ kind, index, move, transform }}
          total={blocks.length}
          insert={(type) => {
            if (!writable || atBlock(blocks, index) !== node) return;
            if (type === "表格") transform(type, undefined, true);
            else add(index + 1, type);
          }}
          annotate={() => annotate(commentAnchor(id, text, 0, 0))}
          remove={() => remove(index)}
        />
      )}
      {slash && (
        <div
          ref={formats}
          id={"formats-" + id}
          role="listbox"
          className="popup slash-menu block-choices"
          aria-label="转换段落"
        >
          <span className="menu-title" aria-hidden="true">
            基本区块
          </span>
          {options.map((t, i) => (
            <button
              key={t}
              role="option"
              id={"format-" + id + "-" + i}
              aria-label={t}
              aria-selected={choice === i}
              tabIndex={-1}
              onMouseEnter={() => highlight(i)}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => transform(t, query)}
            >
              <FormatLabel kind={t} detailed />
              {markers[t] && <kbd aria-hidden="true">{markers[t]}</kbd>}
            </button>
          ))}
        </div>
      )}
      <div className="edit-line">
        {kind === "列表" && (
          <span className="block-marker" aria-hidden="true">
            •
          </span>
        )}
        {kind === "待办" && (
          <input
            type="checkbox"
            aria-label={"第 " + (index + 1) + " 段已完成"}
            disabled={!writable}
            checked={!!node.get("done")}
            onChange={(event) => mark(event.target.checked)}
          />
        )}
        {picture ? (
          <LiveIllustration {...{ text, node, writable, undo, blocks }} />
        ) : rich ? (
          <LiveText
            {...{ id, text, index, undo, writable, kind }}
            peers={others}
            keyboard={richKeyboard}
            select={(start, end) => {
              holdRich(true);
              selectionAt(start, end);
            }}
            blur={() => {
              holdRich(false);
              choose(undefined);
              peer.point?.("");
            }}
          />
        ) : (
          <>
            {chosen && writable && !selected && kind !== "代码" && (
              <div
                className="cursor-mirror selection-mirror"
                aria-hidden="true"
              >
                {value.slice(0, chosen.start)}
                <span>{value.slice(chosen.start, chosen.end)}</span>
                {value.slice(chosen.end)}
              </div>
            )}
            {others.map((entry) => (
              <Caret key={entry.client} {...{ doc, text, entry, value }} />
            ))}
            <textarea
              readOnly={!writable}
              ref={ref}
              id={"block-" + id}
              rows={1}
              data-block-index={index}
              aria-label={"正文 " + (index + 1)}
              aria-description={
                "按住 Shift 点击另一段可以多选，连续两次全选可选中全文" +
                (kind === "代码" && writable ? "。" + leaveCode : "")
              }
              title={kind === "代码" && writable ? leaveCode : undefined}
              aria-keyshortcuts={
                writable
                  ? "Control+Alt+M Meta+Alt+M" +
                    (move
                      ? " Control+Shift+ArrowUp Control+Shift+ArrowDown Meta+Shift+ArrowUp Meta+Shift+ArrowDown"
                      : "")
                  : undefined
              }
              aria-controls={slash ? "formats-" + id : undefined}
              aria-activedescendant={
                slash ? "format-" + id + "-" + choice : undefined
              }
              placeholder={writable ? hint(kind) : " "}
              spellCheck={kind === "代码" ? false : undefined}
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
              onSelect={({ currentTarget: box }) =>
                selectionAt(box.selectionStart, box.selectionEnd)
              }
              onBlur={() => {
                compose(false);
                choose(undefined);
                physicalEnter.current = false;
                nativeTab.current = false;
                pending.current = false;
                undo.stopCapturing();
                menu("");
                peer.point?.("");
              }}
              onCompositionStart={() => {
                compose(true);
                pending.current = true;
                nativeTab.current = false;
              }}
              onPointerDown={() => {
                nativeTab.current = false;
              }}
              onCompositionEnd={(event) => {
                compose(false);
                if (inlineLayout(event.currentTarget.value).length)
                  restore.current = {
                    start: event.currentTarget.selectionStart,
                    end: event.currentTarget.selectionEnd,
                  };
                pending.current = false;
              }}
              onKeyDown={keyboard}
              onKeyUp={() => {
                physicalEnter.current = false;
              }}
              {...capturedInput((event) => {
                if (!writable || atBlock(blocks, index) !== node) return;
                const value = event.currentTarget.value;
                const native = event.nativeEvent;
                if (
                  kind === "段落" &&
                  !pending.current &&
                  native instanceof InputEvent &&
                  native.inputType === "insertText" &&
                  !native.isComposing &&
                  value === text.toString() + " "
                ) {
                  const type = typedShortcut(value, native.data);
                  if (type) return transform(type, text.toString());
                }
                if (
                  kind !== "代码" &&
                  !pending.current &&
                  !(native instanceof InputEvent && native.isComposing) &&
                  inlineLayout(value).length > 0
                )
                  restore.current = {
                    start: event.currentTarget.selectionStart,
                    end: event.currentTarget.selectionEnd,
                  };
                patchText(doc, text, value);
                menu(kind !== "代码" && value.startsWith("/") ? value : "");
                highlight(0);
                peer.point?.(id, text, event.currentTarget.selectionStart);
              })}
            />
          </>
        )}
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
  const ref = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const caret = ref.current;
    const mirror = caret?.parentElement;
    const label = caret?.firstElementChild;
    if (!caret || !mirror || !(label instanceof HTMLElement)) return;
    // Move only the name. The marker must keep pointing at the actual
    // Yjs position as the line wraps or the comments column opens.
    const place = () => {
      const right = mirror.getBoundingClientRect().right;
      const start = caret.getBoundingClientRect().left;
      const shift = Math.min(0, Math.floor(right - start - label.offsetWidth));
      label.style.transform = "translateX(" + shift + "px)";
    };
    place();
    const observer = new ResizeObserver(place);
    observer.observe(mirror);
    observer.observe(label);
    return () => observer.disconnect();
  }, [index, value, entry.author]);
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
      <i ref={ref} className="remote-caret" style={color}>
        <b>{entry.author}</b>
      </i>
      {value.slice(index)}
    </div>
  );
}
