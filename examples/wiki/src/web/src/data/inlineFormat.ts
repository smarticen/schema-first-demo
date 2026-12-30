import { parser, Strikethrough } from "@lezer/markdown";
import type * as Y from "yjs";

export const markers = { bold: "**", italic: "*", strike: "~~", code: "`" };
export type Style = keyof typeof markers;
const markdown = parser.configure(Strikethrough);
const marks = new Map<string, Style>([
  ["Emphasis", "italic"],
  ["StrongEmphasis", "bold"],
  ["Strikethrough", "strike"],
  ["InlineCode", "code"],
]);
type Span = {
  from: number;
  to: number;
  style?: string;
  hint?: string;
  outer?: { from: number; to: number };
};

// All offsets are UTF-16 positions in the original Y.Text. Only project
// recognized syntax. Nothing is serialized back on mount, blur or sync.
export function inlineLayout(value: string) {
  const ranges: Span[] = [];
  function hide(from: number, to: number) {
    if (from < to) ranges.push({ from, to });
  }
  if (!/[#>*_~`[+-]/.test(value) || value.startsWith("|")) return ranges;
  markdown.parse(value).iterate({
    enter(node) {
      const { name, from, to } = node;
      const mark = marks.get(name);
      if (mark) {
        const left = node.node.firstChild,
          right = node.node.lastChild;
        if (!left || !right || left.to >= right.from) return;
        hide(from, left.to);
        hide(right.from, to);
        ranges.push({
          from: left.to,
          to: right.from,
          style: mark,
          outer: { from, to },
        });
      } else if (name === "Link") {
        const url = node.node.getChild("URL");
        const close = node.node.getChildren("LinkMark")[1];
        if (url && close && close.from > from + 1) {
          hide(from, from + 1);
          hide(close.from, to);
          ranges.push({
            from: from + 1,
            to: close.from,
            style: "link",
            outer: { from, to },
            hint: value.slice(url.from, url.to),
          });
        }
      } else if (
        name === "HeaderMark" ||
        name === "QuoteMark" ||
        name === "ListMark"
      ) {
        if (to === value.length && value !== ">") return;
        const start = to + (value[to] === " " ? 1 : 0);
        const end = value.indexOf("\n", to);
        const last = end < 0 ? value.length : end;
        if (name === "ListMark" && !/^[*+-]$/.test(value.slice(from, to)))
          return;
        if (name === "HeaderMark" && from > 0 && value[from - 1] !== "\n")
          return;
        hide(from, start);
        ranges.push({
          from: start,
          to: last,
          style:
            name === "HeaderMark"
              ? "heading" + Math.min(3, to - from)
              : name === "ListMark"
                ? "bullet"
                : "quote",
        });
      }
    },
  });
  return ranges;
}

// Copy only the visible slice. A partial selection may start/end inside a
// formatted run, so parsing a detached substring loses its syntax context.
export function visibleSlice(
  raw: string,
  start = 0,
  end = raw.length,
  layout = inlineLayout(raw),
) {
  const hidden = layout.filter((r) => !r.style).sort((a, b) => a.from - b.from);
  let out = "",
    pos = start;
  for (const { from, to } of hidden) {
    if (from >= end) break;
    if (to <= pos) continue;
    if (from > pos) out += raw.slice(pos, from);
    pos = to;
  }
  return out + (pos < end ? raw.slice(pos, end) : "");
}

// Drop an empty inline run with its delimiters. Editing part of a run
// must leave its closing/opening marker intact even across a boundary.
// Return disjoint ranges to keep surviving Y.Text character identities.
export function erasedText(
  raw: string,
  from: number,
  to: number,
  replacing = false,
) {
  const ranges: { from: number; to: number }[] = [];
  const protect: { from: number; to: number }[] = [];
  const spans = inlineLayout(raw);
  let changed = false;
  for (const span of spans.reverse()) {
    const bounds = span.outer;
    if (!bounds || from >= bounds.to || to <= bounds.from) continue;
    if (
      from <= span.from &&
      to >= span.to &&
      !(replacing && from >= bounds.from && to <= bounds.to)
    ) {
      if (from > bounds.from || to < bounds.to) changed = true;
      from = Math.min(from, bounds.from);
      to = Math.max(to, bounds.to);
    } else {
      protect.push(
        { from: bounds.from, to: span.from },
        { from: span.to, to: bounds.to },
      );
    }
  }
  for (const token of protect.sort((a, b) => a.from - b.from)) {
    if (token.to <= from || token.from >= to) continue;
    if (token.from > from) ranges.push({ from, to: token.from });
    from = token.to;
    changed = true;
  }
  if (from < to) ranges.push({ from, to });
  return changed ? ranges : undefined;
}

function sameLabel(
  raw: string,
  spans: Span[],
  span: Span,
  start: number,
  end: number,
) {
  return (
    Math.max(start, span.from) < Math.min(end, span.to) &&
    !visibleSlice(
      raw,
      Math.min(start, span.from),
      Math.max(start, span.from),
      spans,
    ) &&
    !visibleSlice(raw, Math.min(end, span.to), Math.max(end, span.to), spans)
  );
}

export function styleKey(
  e: Pick<KeyboardEvent, "ctrlKey" | "metaKey" | "altKey" | "shiftKey" | "key">,
): Style | undefined {
  if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
  const key = e.key.toLowerCase();
  if (e.shiftKey) return key === "x" ? "strike" : undefined;
  if (key === "b") return "bold";
  if (key === "i") return "italic";
  if (key === "e") return "code";
}

// Change delimiters around the existing characters, never replace the
// selected span. Existing comments and concurrent insertions keep their IDs.
export function toggleStyle(
  text: Y.Text,
  undo: Y.UndoManager,
  start: number,
  end: number,
  style: Style,
) {
  if (!text.doc) return;
  const edit = styleEdit(text.toString(), start, end, style);
  if (!edit) return;
  undo.stopCapturing();
  text.doc.transact(() => {
    for (const change of edit.changes.slice().reverse()) {
      if (change.insert) text.insert(change.from, change.insert);
      else text.delete(change.from, change.to - change.from);
    }
  });
  undo.stopCapturing();
  return edit.range;
}

export function styleEdit(
  raw: string,
  start: number,
  end: number,
  style: Style,
) {
  if (start < 0 || end > raw.length || start >= end) return;
  const token = markers[style];
  const len = token.length;
  const spans = inlineLayout(raw);
  const target = spans.find(
    (r) => r.style === style && sameLabel(raw, spans, r, start, end),
  );
  if (target?.outer) {
    start = target.from;
    end = target.to;
  } else {
    const part = raw.slice(start, end);
    start += part.length - part.trimStart().length;
    end -= part.length - part.trimEnd().length;
    if (start >= end || part.includes("\n")) return;
    const proposed =
      raw.slice(0, start) +
      token +
      raw.slice(start, end) +
      token +
      raw.slice(end);
    const next = inlineLayout(proposed);
    if (
      !next.some(
        (r) =>
          r.style === style &&
          sameLabel(proposed, next, r, start + len, end + len),
      ) ||
      visibleSlice(proposed, 0, proposed.length, next) !==
        visibleSlice(raw, 0, raw.length, spans)
    )
      return;
  }
  const offset = target?.outer ? target.outer.from - start : len;
  const changes = target?.outer
    ? [
        { from: target.outer.from, to: start, insert: "" },
        { from: end, to: target.outer.to, insert: "" },
      ]
    : [
        { from: start, to: start, insert: token },
        { from: end, to: end, insert: token },
      ];
  return { changes, range: { start: start + offset, end: end + offset } };
}

// Enter inside formatted text closes the left span and opens its matching
// span on the right. At an edge move the cut outside the delimiters, so
// deleting a selection never creates empty runs of formatting punctuation.
export function formattedSplit(value: string, start: number, end: number) {
  const spans = inlineLayout(value)
    .filter((span) => span.outer)
    .map((span) => ({
      ...span,
      left: value.slice(span.outer!.from, span.from),
      right: value.slice(span.to, span.outer!.to),
    }));
  let close = "",
    open = "";
  for (const span of spans.slice().reverse()) {
    const { from, to, left, right } = span;
    if (start === from) start -= left.length;
    else if (start === to) start += right.length;
    else if (from < start && start < to) close += right;
    if (end === from) end -= left.length;
    else if (end === to) end += right.length;
    else if (from < end && end < to) open = left + open;
  }
  return { start, close, tail: open + value.slice(end), cursor: open.length };
}
