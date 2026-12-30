import * as Y from "yjs";
import { block } from "./collaboration";
import { insertBlocks, orderedBlocks, removeBlocks } from "./blockOrder";

export type Block = ReturnType<typeof block>;
export type Focus = { id: string; position: number; end?: number };
export type Editing = {
  blocks: Y.Array<Block>;
  undo: Y.UndoManager;
};

export function readBlock(node?: Block) {
  if (!(node instanceof Y.Map)) return;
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

// A private clipboard copy for the editor. It never creates a source
// revision, and comments do not expand their possibly detached excerpts.
export function localDraftText(
  entries: ReturnType<typeof readBlock>[],
  comments: { author: string; text: string }[],
  unsent: string,
) {
  const lines: string[] = [];
  for (const entry of entries) {
    if (!entry) continue;
    const value = entry.text.toString();
    if (entry.kind === "待办")
      lines.push((entry.node.get("done") ? "[x] " : "[ ] ") + value);
    else if (entry.kind === "列表") lines.push("• " + value);
    else lines.push(value);
  }
  if (comments.length) {
    lines.push("", "评论");
    for (const comment of comments)
      lines.push(comment.author + " · " + comment.text);
  }
  if (unsent.trim()) lines.push("", "尚未发送的评论", unsent);
  return lines.join("\n");
}

type Selection = {
  start: number;
  end: number;
  direction: HTMLTextAreaElement["selectionDirection"];
};

// Capture the selection before Yjs moves its endpoints, but restore it only
// if this exact text changed. A remote comment must not move the next key.
export function trackSelection(
  text: Y.Text,
  read: () => Selection | undefined,
) {
  const doc = text.doc!;
  type Relative = {
    start: Y.RelativePosition;
    end: Y.RelativePosition;
    direction: Selection["direction"];
  };
  let candidate: Relative | undefined;
  let changed: Relative | undefined;
  function before(transaction: Y.Transaction) {
    candidate = undefined;
    const selection = transaction.local ? undefined : read();
    if (!selection) {
      changed = undefined;
      return;
    }
    // React can batch multiple incoming transactions into one paint.
    if (changed) return;
    const { start, end, direction } = selection;
    const a = Y.createRelativePositionFromTypeIndex(text, start);
    candidate = {
      start: a,
      end:
        start === end
          ? a
          : Y.createRelativePositionFromTypeIndex(text, end, -1),
      direction,
    };
  }
  function updated() {
    if (candidate) changed = candidate;
  }
  doc.on("beforeTransaction", before);
  text.observe(updated);
  return {
    consume(): Selection | undefined {
      const range = changed;
      changed = undefined;
      if (!range) return;
      const start = Y.createAbsolutePositionFromRelativePosition(
        range.start,
        doc,
      );
      const end = Y.createAbsolutePositionFromRelativePosition(range.end, doc);
      if (start?.type !== text || end?.type !== text || start.index > end.index)
        return;
      return { start: start.index, end: end.index, direction: range.direction };
    },
    destroy() {
      doc.off("beforeTransaction", before);
      text.unobserve(updated);
    },
  };
}

// Menu order, slash lookup and Markdown expansion share one catalogue.
// The first shortcut is also the one advertised in the slash menu.
function format(
  words: string,
  hint: string,
  shortcuts: string[] = [],
  className = "",
) {
  return { words: words.split(" "), hint, shortcuts, className };
}
export const formats = {
  段落: format("正文 text paragraph", "写一段普通文字"),
  标题: format("heading title", "标出一个小节", ["#"], "bn-h"),
  列表: format("bullet list", "逐项列出要点", ["-", "*"]),
  待办: format("清单 todo task checkbox", "添加可勾选的任务", ["[]", "[ ]"]),
  提示: format("提示框 callout quote", "突出一段重要说明", [">"], "bn-callout"),
  代码: format("代码块 code", "保留空格和缩进", ["```"], "bn-code"),
  表格: format("table grid", "逐格记录和比较数据"),
};
export type BlockKind = keyof typeof formats;
export const blockKinds = Object.keys(formats) as BlockKind[];

export function slashChoices(value: string) {
  if (!value.startsWith("/") || value.length > 32 || value.includes("\n"))
    return [];
  const query = value.slice(1).trim().toLowerCase();
  return blockKinds.filter(
    (label) =>
      label.includes(query) ||
      formats[label].words.some((word) => word.startsWith(query)),
  );
}
const markdown = new Map(
  blockKinds.flatMap((label) =>
    formats[label].shortcuts.map((key) => [key + " ", label] as const),
  ),
);
export function typedShortcut(value: string, key: string | null) {
  if (key === " ") return markdown.get(value);
}

export function blockClass(kind: string) {
  return Object.hasOwn(formats, kind)
    ? formats[kind as BlockKind].className
    : "";
}
export function codeIndent(
  value: string,
  start: number,
  end: number,
  outdent: boolean,
) {
  if (!outdent && start === end) {
    const spaces = "  ";
    return {
      value: value.slice(0, start) + spaces + value.slice(end),
      start: start + 2,
      end: end + 2,
    };
  }
  const first = start ? value.lastIndexOf("\n", start - 1) + 1 : 0;
  const boundary = end > start && value[end - 1] === "\n" ? end - 1 : end;
  const next = value.indexOf("\n", boundary);
  const last = next < 0 ? value.length : next;
  const lines = value.slice(first, last).split("\n");
  const changed = lines.map((line) =>
    outdent ? line.replace(/^(  ?|\t)/, "") : "  " + line,
  );
  const body = changed.join("\n");
  const delta = body.length - (last - first);
  if (!delta) return; // Shift+Tab on unindented code leaves the editor normally.
  const a = Math.max(first, start + changed[0]!.length - lines[0]!.length);
  return {
    value: value.slice(0, first) + body + value.slice(last),
    start: a,
    end: Math.max(a, end + delta),
  };
}

// One user action produces one shared update and one local undo step.
export function editBlocks({ blocks, undo }: Editing, apply: () => void) {
  undo.stopCapturing();
  blocks.doc!.transact(apply);
  undo.stopCapturing();
}

export function nextKind(kind: string) {
  return kind === "待办" || kind === "列表" ? kind : "段落";
}

export function pasteLines(
  edit: Editing,
  node: Block,
  start: number,
  end: number,
  lines: string[],
): Focus | undefined {
  const { blocks } = edit;
  const index = orderedBlocks(blocks).indexOf(node);
  const entry = readBlock(node);
  if (index < 0 || !entry || entry.kind === "代码" || lines.length < 2) return;
  const { text, kind } = entry;
  const tail = text.toString().slice(end);
  const last = lines.length - 1;
  const fresh = lines
    .slice(1)
    .map((line, i) =>
      block(nextKind(kind), i + 1 === last ? line + tail : line),
    );
  editBlocks(edit, () => {
    text.delete(start, text.length - start);
    text.insert(start, lines[0]!);
    insertBlocks(blocks, index + 1, fresh);
  });
  return { id: String(fresh.at(-1)!.get("id")), position: lines[last]!.length };
}

export function joinBlocks(edit: Editing, right: number): Focus | undefined {
  const { blocks } = edit;
  if (right <= 0 || right >= blocks.length) return;
  const rows = orderedBlocks(blocks);
  const left = readBlock(rows[right - 1]);
  const other = readBlock(rows[right]);
  if (!left || !other) return;
  const position = left.text.length;
  editBlocks(edit, () => {
    left.text.insert(position, other.text.toString());
    removeBlocks(blocks, [other.node]);
  });
  return { id: left.id, position };
}

// A collaborator may have inserted a new block between two selected ones.
// Only the exact original nodes may be removed, never a stale numeric range.
export function replaceSelection(
  edit: Editing,
  selected: Block[],
  lines: string[],
): Focus | undefined {
  const { blocks } = edit;
  const rows = orderedBlocks(blocks);
  const index = selected.length ? rows.indexOf(selected[0]!) : -1;
  if (index < 0 || !selected.every((node, i) => rows[index + i] === node))
    return;
  const fresh = lines.map((line) => block("段落", line));
  if (!fresh.length && blocks.length === selected.length) fresh.push(block());
  editBlocks(edit, () => {
    removeBlocks(blocks, selected);
    if (fresh.length) insertBlocks(blocks, index, fresh);
  });
  const target =
    fresh.at(-1) ?? orderedBlocks(blocks)[Math.min(index, blocks.length - 1)];
  const next = readBlock(target);
  if (next)
    return {
      id: next.id,
      position: fresh.length || index === blocks.length ? next.text.length : 0,
    };
}
