import { ui } from "@client/pages/actions";
import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useSyncExternalStore,
  useState,
  useReducer,
  useRef,
  type CSSProperties,
  type KeyboardEvent as ReactKeyboardEvent,
} from "react";
import { Link2, MessageSquare, Plus, Undo2, Redo2, TriangleAlert } from "lucide-react";
import BlockTools, { FormatLabel } from "./BlockTools";
import { capturedInput, composingKey, useTextSelection } from "./capturedInput";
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
} from "@client/wiki/v1/wiki-WikiService_connectquery";
import type { LibraryItem } from "@client/wiki/v1/wiki_pb";
import { memberWrite } from "../data/api";
import type { DraftBuffer } from "../data/drafts";
import DocumentComments, { type CommentDraft } from "./DocumentComments";
import DraftRecoveryPanel from "./DraftRecoveryPanel";
import { useBlockSelection } from "./useBlockSelection";
import {
  blockClass,
  calloutOf,
  formats as blockFormats,
  codeIndent,
  editBlocks,
  slashChoices,
  typedShortcut,
  localDraftText,
  joinBlocks,
  nextKind,
  readBlock,
  replaceSelection,
  type Block,
  type Focus,
  type Editing,
} from "../data/blockEditing";
import { message, type WorkspaceProps } from "../app/workspace";
import {
  type Caret as RemoteCaret,
  remoteCarets,
  type Cursor,
  type RoomState,
  type CommentAnchor,
  commentAnchor,
  connect,
  observedSnapshot,
  block,
  patchText,
  readComments,
} from "../data/collaboration";

import {
  inlineLayout,
  formattedSplit,
  styleKey,
  toggleStyle,
  type Style,
} from "../data/inlineFormat";
import LiveIllustration, { illustration } from "./LiveIllustration";
import LiveTable from "./LiveTable";
import LibraryName, { type NameDraft } from "./LibraryName";
import { liveTables, type LiveTableData } from "../data/liveTable";
import {
  focusBlock,
  focusRow,
  LiveText,
  selectedStyles,
  SelectionTools,
} from "./LiveText";

export type LiveEditor = Editing & {
  peer: Cursor;
  writable: boolean;
  focus: React.RefObject<Focus | null>;
  readTable(index: number): LiveTableData | undefined;
  carets: ReturnType<typeof remoteCarets>;
  annotate(anchor: CommentAnchor): void;
};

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
  const [generation, reopen] = useReducer((n: number) => n + 1, 0);
  const [kept] = useState<RoomBuffer>(() => ({}));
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

// Read one projection per Yjs update, including deletes. The render and
// stale-menu checks share it, even if React hasn't painted the update yet.
function useLiveDocument() {
  const [store] = useState(() => {
    const doc = new Y.Doc(),
      blocks = doc.getArray<Block>("blocks");
    function read() {
      const entries = orderedBlocks(blocks).map(readBlock);
      const discussion = readComments(doc.getArray("comments"));
      const tableAt = Array<LiveTableData | undefined>(entries.length);
      for (const [index, table] of liveTables(entries))
        tableAt.fill(table, index, index + table.length);
      return { doc, blocks, entries, discussion, tableAt };
    }
    let view: ReturnType<typeof read> | undefined;
    doc.on("update", () => {
      view = undefined;
    });
    const snapshot = () => (view ??= read());
    return {
      snapshot,
      readTable: (index: number) => snapshot().tableAt[index],
      subscribe(notify: () => void) {
        doc.on("update", notify);
        return () => doc.off("update", notify);
      },
    };
  });
  const { snapshot, subscribe, readTable } = store;
  return { ...useSyncExternalStore(subscribe, snapshot, snapshot), readTable };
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
  const [room, publish] = useReducer(
    (state: RoomState, patch: Partial<RoomState>) => ({ ...state, ...patch }),
    { writable: false, peers: [], status: "连接中" },
  );
  const { writable, peers, status, revision, revoked, recovery } = room;
  const { orderSupported, grant } = room;
  const [renaming, setRenaming] = useState(false);
  const allowed = info.can(saveLibraryItem);
  useLayoutEffect(() => {
    if (!allowed || revoked || recovery || (revision && !writable)) {
      kept.title = undefined;
    }
  }, [allowed, revoked, recovery, revision, writable, kept]);
  const titleMismatch = !!revision && revision.title !== item.title;
  // A room can learn about a rename before the directory does. Reread
  // the directory entry, including its etag, without remounting Y.Doc.
  const observe = useEffectEvent((patch: Partial<RoomState>) => {
    publish(patch);
    if (
      patch.revoked ||
      (patch.revision && patch.revision.title !== item.title)
    )
      refresh();
    // Only restore a title under the same confirmed grant.
    if (patch.revision && (!patch.grant || kept.title?.grant !== patch.grant))
      kept.title = undefined;
  });
  const complete = useMutation(
    saveCompleteDocument,
    memberWrite(info.principal.id),
  );
  // Observe current grants without reconnecting and losing unacknowledged edits.
  const principal = useEffectEvent(() => info.principal);
  const { doc, blocks, entries, discussion, tableAt, readTable } =
      useLiveDocument(),
    [peer] = useState<Cursor>(() => ({
      client: crypto.randomUUID(),
      author,
      focus: "",
    })),
    [comments, toggle] = useState(false),
    [linkFallback, setLinkFallback] = useState(""),
    [draft, setDraft] = useState<CommentDraft>({ text: "" });
  const [undo] = useState(() => historyFor(blocks));
  const focus = useRef<Focus | null>(null);
  const threadButton = useRef<HTMLButtonElement>(null);
  const editor: LiveEditor = {
    blocks,
    undo,
    focus,
    writable,
    peer,
    carets: remoteCarets(peers, peer),
    readTable,
    annotate,
  };
  const selection = useBlockSelection({ ...editor, notify });
  useLayoutEffect(() => {
    if (!focus.current) return;
    const { id, position, end } = focus.current;
    focus.current = null;
    focusBlock(document.getElementById("block-" + id), position, end);
  });

  useEffect(() => {
    const stop = connect(
      space.id,
      item.id,
      doc,
      peer,
      kept,
      principal,
      observe,
      reopen,
    );
    return () => {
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
        {ui.outline("重新载入", () => location.reload())}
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
    if (renaming) return notify("请先确认或取消重命名");
    if (titleMismatch) {
      notify("标题已变化，请核对后再保存完整修订");
      peer.recheck?.();
      return;
    }
    if (!revision) return notify("草稿仍在同步，请在保存完成后重新确认");
    if (!revision.dirty) return;
    const snapshot = observedSnapshot(doc, revision.persisted);
    if (!snapshot) {
      notify("协作内容刚刚变化，请核对最新草稿后再保存");
      peer.recheck?.();
      return;
    }
    if (hasOrder(blocks) && !revision.supportsBlockOrder)
      return notify("当前服务器不支持区块排序，请更新服务后再完整保存");
    // Freeze the rendered order with the same click as the Yjs snapshot.
    const orderedIds = revision.supportsBlockOrder
      ? entries.map((entry) => entry?.id ?? "")
      : [];
    if (orderedIds.includes(""))
      return notify("当前区块未完整显示，请重新载入文档");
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
          publish({ revision: undefined });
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
    editBlocks(editor, () => insertBlocks(blocks, index, [fresh]));
    focus.current = { id: String(fresh.get("id")), position };
  }
  function join(right: number) {
    if (!writable || tableAt[right] || tableAt[right - 1]) return;
    if (
      [right - 1, right].some((i) => {
        const entry = entries[i];
        return entry?.kind === "段落" && illustration(entry.text.toString());
      })
    )
      return;
    focus.current = joinBlocks(editor, right) ?? null;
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
    if (!box || tableAt[destination]) return;
    const typed =
      box instanceof HTMLTextAreaElement || box instanceof HTMLInputElement;
    if (moveBlock(editor, source, target.node, after))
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
        if (!writable || !(e.metaKey || e.ctrlKey)) return;
        const key = e.key.toLowerCase();
        if (key === "s") {
          e.preventDefault();
          if (!e.nativeEvent.isComposing && !e.repeat) save();
        } else if (
          (key === "z" || key === "y") &&
          !e.nativeEvent.isComposing &&
          e.target instanceof HTMLElement &&
          e.target.closest('[id^="block-"],.live-table,.live-prose')
        ) {
          e.preventDefault();
          history(e.shiftKey || key === "y");
        }
      }}
    >
      <article className="collab-paper">
        <div className="edit-toolbar">
          <div className="inline-flex pl-chip">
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
              {ui.icon(<Undo2 size={15} />, () => history(false), {
                "aria-label": "撤销",
                onMouseDown: (event) => event.preventDefault(),
                disabled: !undo.canUndo(),
              })}
              {ui.icon(<Redo2 size={15} />, () => history(true), {
                "aria-label": "重做",
                onMouseDown: (event) => event.preventDefault(),
                disabled: !undo.canRedo(),
              })}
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
          {ui.plain(`评论 ${discussion.length}`, () => toggle(!comments), {
            icon: MessageSquare,
            size: 14,
            ref: threadButton,
            "aria-expanded": comments,
            "aria-controls": comments ? "document-comments" : undefined,
          })}
          {ui.icon(
            <Link2 size={16} />,
            async () => {
              const link = location.href;
              try {
                await navigator.clipboard.writeText(link);
                setLinkFallback("");
                notify("协作链接已复制");
              } catch {
                setLinkFallback(link);
              }
            },
            { "aria-label": "复制协作链接", title: "复制协作链接" },
          )}
        </div>
        <LibraryName
          key={grant}
          item={item}
          paused={!writable && !revision && !recovery}
          resume={grant && kept.title?.grant === grant ? kept.title : undefined}
          onDraft={(draft) => {
            kept.title = draft && grant ? { ...draft, grant } : undefined;
          }}
          info={info}
          refresh={refresh}
          writable={writable && grant !== undefined && !complete.isPending}
          roomTitle={revision?.title}
          onBusy={setRenaming}
          onSaved={() => {
            publish({ revision: undefined });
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
            const table = tableAt[index];
            if (table && index !== table.index) return null;
            const selected = selection.selected.has(entry.node);
            return (
              <section
                key={entry.id}
                className="edit-block"
                data-selected={selected || undefined}
                data-drop-id={table ? undefined : entry.id}
                data-drop-index={table ? undefined : index}
              >
                {table ? (
                  <LiveTable {...editor} table={table} />
                ) : (
                  <TextBlock
                    {...{ editor, index, entry, selected, add, join }}
                    move={
                      orderSupported
                        ? (to, after, id) => reorder(entry.node, to, after, id)
                        : undefined
                    }
                  />
                )}
              </section>
            );
          })}
        </div>
        {writable && (
          <button
            className="plain-action secondary mt-paper -ml-tight"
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
  if (kind === "标题" || calloutOf(kind)) return kind;
  return "输入文字，按 / 选择段落类型";
}

function TextBlock({
  editor,
  index,
  entry,
  selected,
  add,
  join,
  move,
}: {
  editor: LiveEditor;
  index: number;
  entry: NonNullable<ReturnType<typeof readBlock>>;
  selected: boolean;
  add(index: number, kind: string, value?: string, position?: number): void;
  join(right: number): void;
  move?: (index: number, after: boolean, targetId?: string) => void;
}) {
  const { id, text, node, kind } = entry;
  const { peer, carets, writable, blocks, undo, annotate } = editor;
  const doc = blocks.doc!;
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
  const pending = useRef(false);
  const tracking = useTextSelection(text, pending, !rich && !picture);
  const { ref } = tracking;
  const others = carets(entry);
  const [chosen, choose] = useState<{ start: number; end: number }>();
  const restore = useRef<typeof chosen>(undefined);
  const tools =
    writable && !selected && !picture && kind !== "代码" ? chosen : undefined;
  function remember(box: HTMLTextAreaElement) {
    if (kind !== "代码" && inlineLayout(box.value).length)
      restore.current = { start: box.selectionStart, end: box.selectionEnd };
  }
  function selectionAt(start: number, end: number) {
    choose(start === end ? undefined : { start, end });
    peer.point?.(id, text, start);
  }
  // Re-read block identity at event time, including after a menu was opened.
  function canEdit() {
    return writable && atBlock(blocks, index) === node;
  }
  function style(command: Style, start: number, end: number) {
    if (!canEdit() || text.toString() !== value) return;
    const result = toggleStyle(text, undo, start, end, command);
    if (result) restore.current = result;
  }
  useLayoutEffect(() => {
    const span = restore.current;
    restore.current = undefined;
    if (span && (kind !== "代码" || ref.current === document.activeElement))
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
    list
      .querySelector('[aria-selected="true"]')
      ?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [slash, choice, query]);
  const physicalEnter = useRef(false);
  const nativeTab = useRef(false);
  // Mobile keyboards can send beforeinput without a usable keydown. Let
  // the browser own composing, Shift+Enter, and literal code line breaks.
  const softEnter = useEffectEvent((event: InputEvent) => {
    const box = ref.current;
    if (
      !box ||
      !event.cancelable ||
      event.isComposing ||
      pending.current ||
      physicalEnter.current ||
      kind === "代码" ||
      (event.inputType !== "insertLineBreak" &&
        event.inputType !== "insertParagraph") ||
      !canEdit()
    )
      return;
    event.preventDefault();
    if (slash) transform(options[choice]!, query);
    else split(box.selectionStart, box.selectionEnd);
  });
  useLayoutEffect(() => {
    const box = ref.current;
    if (!box) return;
    box.addEventListener("beforeinput", softEnter);
    return () => box.removeEventListener("beforeinput", softEnter);
  }, [text, rich, picture]);
  useLayoutEffect(() => {
    const box = ref.current;
    if (!box) return;
    // Modern engines resize on wrapping and font changes. Only legacy
    // browsers need a measuring pass when content or the column changes.
    if (CSS.supports("field-sizing", "content")) return;
    const size = () => {
      box.style.height = "auto";
      box.style.height = box.scrollHeight + "px";
    };
    size();
    const observer = new ResizeObserver(size);
    observer.observe(box);
    return () => observer.disconnect();
  }, [text, value, kind, rich, picture]);
  function transform(type: string, command?: string, insertAfter = false) {
    if (!canEdit()) return;
    if (command !== undefined && text.toString() !== command) return;
    if (type === "表格") {
      // A table is projected from the ordinary document rows, not a
      // parallel data store. Preserve a non-empty paragraph on conversion.
      const start =
        !insertAfter && (command || !text.length) ? index : index + 1;
      const cells = ["|列 1|列 2|", "|---|---|", "|||"];
      const rows = cells.map((v) => block("段落", v));
      const first = start === index ? node : rows[0]!;
      const adjacentPipe = (at: number) =>
        readBlock(atBlock(blocks, at))?.text.toString().startsWith("|");
      const pad = adjacentPipe(start - 1);
      if (adjacentPipe(index + 1)) rows.push(block());
      editBlocks(editor, () => {
        if (start === index) {
          if (text.length) text.delete(0, text.length);
          node.set("type", "段落");
          node.delete("done");
          text.insert(0, cells[0]!);
          insertBlocks(blocks, start + 1, rows.slice(1));
        } else insertBlocks(blocks, start, rows);
        if (pad) insertBlocks(blocks, start, [block()]);
      });
      menu("");
      editor.focus.current = {
        id: String(first.get("id")),
        position: 0,
        end: 3,
      };
      return;
    }
    editBlocks(editor, () => {
      if (command) text.delete(0, text.length);
      if (kind === "待办" && type !== "待办") node.delete("done");
      node.set("type", type);
    });
    menu("");
    ref.current?.focus();
  }
  function split(start: number, end: number) {
    if (!text.length && nextKind(kind) !== "段落") return transform("段落");
    editBlocks(editor, () => {
      const cut = rich
        ? formattedSplit(text.toString(), start, end)
        : { start, close: "", tail: text.toString().slice(end), cursor: 0 };
      text.delete(cut.start, text.length - cut.start);
      if (cut.close) text.insert(cut.start, cut.close);
      add(index + 1, nextKind(kind), cut.tail, cut.cursor);
    });
  }
  function mark(checked: boolean) {
    if (kind === "待办" && canEdit())
      editBlocks(editor, () => node.set("done", checked));
  }
  function keyboard(e: ReactKeyboardEvent<HTMLTextAreaElement>) {
    physicalEnter.current = e.key === "Enter";
    if (
      composingKey(e.nativeEvent) ||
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
    const leave = e.key === "Tab" && nativeTab.current;
    if (e.key !== "Shift") nativeTab.current = false;
    if (leave) return;
    const { selectionStart, selectionEnd } = e.currentTarget;
    if (blockKey(e.nativeEvent, selectionStart, selectionEnd))
      e.preventDefault();
  }

  // CodeMirror consumes a handled key by return value. Textareas also own
  // slash choices, literal code indentation and physical keyboard shortcuts.
  function blockKey(event: KeyboardEvent, start: number, end: number) {
    const { key, shiftKey, altKey } = event;
    const command = event.ctrlKey || event.metaKey;
    const editable = rich ? canEdit() : writable;
    const step = key === "ArrowUp" ? -1 : key === "ArrowDown" ? 1 : 0;
    if (editable && move && shiftKey && command && step) {
      if (!event.repeat) move(index + step, step > 0);
      return true;
    }
    if (
      !rich &&
      slash &&
      (step ||
        key === "Escape" ||
        key === "Enter" ||
        (key === "Tab" && !shiftKey))
    ) {
      if (step) highlight((choice + options.length + step) % options.length);
      else if (key === "Escape") menu("");
      else transform(options[choice]!, query);
      return true;
    }
    // Read-only blocks still allow navigation. Rich blocks cross vertical
    // boundaries anywhere on a first/last line; plain ones only at the edge.
    if (!command && !shiftKey && (rich || !altKey) && start === end) {
      const up = step === -1,
        down = step === 1;
      if (
        (up || key === "ArrowLeft") &&
        (start === 0 || (up && rich && !value.slice(0, start).includes("\n")))
      )
        return focusRow(atBlock(blocks, index - 1), true);
      if (
        (down || key === "ArrowRight") &&
        (end === text.length ||
          (down && rich && !value.slice(end).includes("\n")))
      )
        return focusRow(atBlock(blocks, index + 1), false);
    }
    if (!editable) return false;
    const action = styleKey(event);
    if (action && kind !== "代码" && start < end) {
      style(action, start, end);
      return true;
    }
    if (
      command &&
      altKey &&
      (key.toLowerCase() === "m" || (!rich && event.code === "KeyM"))
    ) {
      annotate(commentAnchor(id, text, start, end));
      return true;
    }
    if (command && key === "Enter" && (kind === "待办" || kind === "代码")) {
      if (kind === "代码") add(index + 1, "段落");
      else mark(!node.get("done"));
      return true;
    }
    if (command || (!rich && altKey)) return false;
    if (kind === "代码" && key === "Tab") {
      const edit = codeIndent(value, start, end, shiftKey);
      if (!edit) return false;
      restore.current = edit;
      editBlocks(editor, () => patchText(doc, text, edit.value));
      return true;
    }
    if (key === "Enter" && !shiftKey && !altKey && kind !== "代码") {
      split(start, end);
      return true;
    }
    if (start !== end) return false;
    if (key === "Backspace" && start === 0) {
      if (kind !== "段落") transform("段落");
      else if (index > 0) join(index);
      return true;
    }
    if (
      key === "Delete" &&
      end === text.length &&
      (rich || index + 1 < blocks.length)
    ) {
      join(index + 1);
      return true;
    }
    return false;
  }
  return (
    <>
      {tools && (
        <SelectionTools
          pressed={selectedStyles(syntax, tools.start, tools.end)}
          onStyle={(command) => style(command, tools.start, tools.end)}
          onComment={() =>
            annotate(commentAnchor(id, text, tools.start, tools.end))
          }
        />
      )}
      {writable && (
        <BlockTools
          {...{ kind, index, move, transform }}
          total={blocks.length}
          insert={(type) => {
            if (!canEdit()) return;
            if (type === "表格") transform(type, undefined, true);
            else add(index + 1, type);
          }}
          annotate={() => annotate(commentAnchor(id, text, 0, 0))}
          remove={() => {
            if (canEdit())
              editor.focus.current =
                replaceSelection(editor, [node], []) ?? null;
          }}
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
              {blockFormats[t].shortcuts[0] && (
                <kbd aria-hidden="true">{blockFormats[t].shortcuts[0]}</kbd>
              )}
            </button>
          ))}
        </div>
      )}
      {calloutOf(kind)?.tone === "warning" && (
        <div className="warning-caption">
          <TriangleAlert size={15} aria-hidden="true" />
          {kind}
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
            keyboard={blockKey}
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
            {tools && (
              <div
                className="cursor-mirror selection-mirror"
                aria-hidden="true"
              >
                {value.slice(0, tools.start)}
                <span>{value.slice(tools.start, tools.end)}</span>
                {value.slice(tools.end)}
              </div>
            )}
            {others.map((entry) => (
              <Caret key={entry.client} {...entry} value={value} />
            ))}
            <textarea
              readOnly={!writable}
              {...tracking}
              id={"block-" + id}
              rows={1}
              style={{ fieldSizing: "content" }}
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
              className={blockClass(kind)}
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
                remember(event.currentTarget);
                pending.current = false;
              }}
              onKeyDown={keyboard}
              onKeyUp={() => {
                physicalEnter.current = false;
              }}
              {...capturedInput((event) => {
                if (!canEdit()) return;
                const box = event.currentTarget,
                  value = box.value;
                const input =
                  event.nativeEvent instanceof InputEvent
                    ? event.nativeEvent
                    : undefined;
                if (!pending.current && !input?.isComposing) {
                  if (
                    kind === "段落" &&
                    input?.inputType === "insertText" &&
                    value === text.toString() + " "
                  ) {
                    const type = typedShortcut(value, input.data);
                    if (type) return transform(type, text.toString());
                  }
                  remember(box);
                }
                patchText(doc, text, value);
                menu(kind !== "代码" && value.startsWith("/") ? value : "");
                highlight(0);
                peer.point?.(id, text, event.currentTarget.selectionStart);
              })}
            />
          </>
        )}
      </div>
    </>
  );
}
function Caret({
  offset: index,
  author,
  client,
  value,
}: RemoteCaret & { value: string }) {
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
  }, [index, value, author]);
  const hue =
    Array.from(client).reduce((sum, letter) => sum + letter.charCodeAt(0), 0) %
    360;
  const color: CSSProperties & { "--peer": string } = {
    "--peer": "hsl(" + hue + " 68% 42%)",
  };
  return (
    <div className="cursor-mirror" aria-hidden="true">
      {value.slice(0, index)}
      <i ref={ref} className="remote-caret" style={color}>
        <b>{author}</b>
      </i>
      {value.slice(index)}
    </div>
  );
}
