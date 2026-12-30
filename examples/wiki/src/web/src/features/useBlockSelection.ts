import { atBlock, orderedBlocks } from "../data/blockOrder";
import { liveTables } from "../data/liveTable";
import {
  useLayoutEffect,
  useRef,
  useState,
  type ClipboardEvent,
  type KeyboardEvent,
  type MouseEvent,
  type RefObject,
} from "react";
import {
  pasteLines,
  readBlock,
  replaceSelection,
  type Block,
  type Editing,
  type Focus,
} from "../data/blockEditing";

type Range = { anchor: Block; end: Block; nodes: Block[] };
type Options = Editing & {
  writable: boolean;
  focus: RefObject<Focus | null>;
  notify: (message: string) => void;
};

// A rectangular table occupies several source rows but only one visible
// block. Both selection boundaries and keyboard stepping follow that unit.
export function visualRange(
  all: Block[],
  anchor: Block,
  end: Block,
  step: -1 | 0 | 1 = 0,
): Range | undefined {
  const a = all.indexOf(anchor);
  let b = all.indexOf(end);
  if (a < 0 || b < 0) return;
  const tables = liveTables(all.map(readBlock));
  function edge(index: number, trailing: boolean) {
    for (const [first, table] of tables) {
      if (index >= first && index < first + table.length)
        return trailing ? first + table.length - 1 : first;
    }
    return index;
  }
  if (step) b = edge(b, step > 0) + step;
  if (b < 0 || b >= all.length) return;
  const first = edge(Math.min(a, b), false);
  const last = edge(Math.max(a, b), true);
  return { anchor, end: all[b]!, nodes: all.slice(first, last + 1) };
}

// Never widen an old selection on delivery of a remote change. A partial
// selection could otherwise become invisible but still delete source rows.
export function selectionVisible(all: Block[], range: Range) {
  const now = visualRange(all, range.anchor, range.end);
  return (
    now?.nodes.length === range.nodes.length &&
    range.nodes.every((node, i) => now.nodes[i] === node)
  );
}

function current(
  edit: Editing,
  box: HTMLTextAreaElement,
  includeCells = false,
) {
  if (includeCells && box.matches(".live-table textarea[data-cell]")) {
    const id = box.closest("tr")?.querySelector("textarea")?.id;
    return readBlock(
      orderedBlocks(edit.blocks).find((row) => "block-" + row.get("id") === id),
    );
  }
  const index = Number(box.dataset.blockIndex);
  if (!Number.isInteger(index) || index < 0 || index >= edit.blocks.length)
    return;
  const node = atBlock(edit.blocks, index);
  const entry = readBlock(node);
  if (entry && box.id === "block-" + entry.id) return entry;
}

export function useBlockSelection(edit: Options) {
  const [range, select] = useState<Range>();
  const { blocks, writable, notify, focus } = edit;
  const visible = range && selectionVisible(orderedBlocks(blocks), range);
  const selected = new Set(visible ? range.nodes : undefined);
  const firstSelectAll = useRef<Block | null>(null);

  // A collapsed caret in an empty paragraph already covers all its text.
  // Only a second deliberate shortcut on the same unchanged block can
  // extend that selection to the document.
  function disarm() {
    firstSelectAll.current = null;
  }
  function reset() {
    disarm();
    select(undefined);
  }
  useLayoutEffect(() => {
    const doc = blocks.doc;
    reset();
    doc?.on("update", disarm);
    return () => doc?.off("update", disarm);
  }, [blocks, writable]);

  function choose(anchor: Block, end: Block, step: -1 | 0 | 1 = 0) {
    const next = visualRange(orderedBlocks(blocks), anchor, end, step);
    if (next || !step) select(next);
  }
  function confirmRange(value: Range) {
    if (visible && selectionVisible(orderedBlocks(blocks), value)) return true;
    notify("选中的段落已变化，请重新选择");
    reset();
    return false;
  }
  function replace(lines: string[]) {
    if (!range || !writable || !confirmRange(range)) return;
    const next = replaceSelection(edit, range.nodes, lines);
    if (next) focus.current = next;
    else notify("选中的段落已变化，请重新选择");
    select(undefined);
  }
  function copy(event: ClipboardEvent, cut: boolean) {
    if (!range || (cut && !writable)) return;
    event.preventDefault();
    if (!confirmRange(range)) return;
    const entries = range.nodes.map(readBlock);
    if (entries.some((item) => !item)) {
      notify("选中的段落已变化，请重新选择");
      return select(undefined);
    }
    event.clipboardData.setData(
      "text/plain",
      entries.map((item) => item!.text.toString()).join("\n"),
    );
    if (cut) replace([]);
  }
  function paste(event: ClipboardEvent) {
    const box = event.target;
    if (!writable || !(box instanceof HTMLTextAreaElement)) return;
    const entry = current(edit, box, !!range);
    const raw = event.clipboardData.getData("text/plain");
    if (!entry || !raw || (!range && entry.kind === "代码")) return;
    const lines = raw.split(/\r\n?|\n/);
    if (!range && lines.length === 1) return;
    event.preventDefault();
    if (blocks.length + lines.length - (range?.nodes.length ?? 1) > 20_000) {
      notify("粘贴后将超过 20,000 个区块，请分文档保存");
      return;
    }
    if (range) return replace(lines);
    const next = pasteLines(
      edit,
      entry.node,
      box.selectionStart,
      box.selectionEnd,
      lines,
    );
    if (next) focus.current = next;
  }
  function pointer(event: MouseEvent) {
    const box = event.target;
    const active = document.activeElement;
    if (
      event.shiftKey &&
      box instanceof HTMLTextAreaElement &&
      active instanceof HTMLTextAreaElement &&
      active !== box
    ) {
      const a = current(edit, active, true),
        b = current(edit, box, true);
      if (a && b) {
        event.preventDefault();
        choose(range?.anchor ?? a.node, b.node);
        return;
      }
    }
    select(undefined);
  }
  function keyboard(event: KeyboardEvent) {
    const box = event.target;
    if (
      !(box instanceof HTMLTextAreaElement) ||
      event.nativeEvent.isComposing ||
      event.nativeEvent.keyCode === 229
    ) {
      disarm();
      return;
    }
    const entry = current(edit, box, !!range);
    if (!entry) return disarm();
    const command = event.ctrlKey || event.metaKey;
    const key = event.key;
    if (
      command &&
      !event.altKey &&
      !event.shiftKey &&
      key.toLowerCase() === "a"
    ) {
      event.preventDefault();
      if (event.repeat) return;
      const allText =
        box.selectionStart === 0 && box.selectionEnd === box.value.length;
      if (!range && (!allText || firstSelectAll.current !== entry.node)) {
        firstSelectAll.current = entry.node;
        box.setSelectionRange(0, box.value.length);
        return;
      }
      disarm();
      box.setSelectionRange(0, 0);
      const all = orderedBlocks(blocks);
      choose(all[0]!, all[all.length - 1]!);
      return;
    }
    if (key !== "Control" && key !== "Meta") disarm();
    const up = key === "ArrowUp",
      down = key === "ArrowDown";
    const boundary = up
      ? box.selectionStart === 0
      : box.selectionEnd === box.value.length;
    if (!command && event.shiftKey && (up || down) && (range || boundary)) {
      event.preventDefault();
      event.stopPropagation();
      choose(
        range?.anchor ?? entry.node,
        range?.end ?? entry.node,
        up ? -1 : 1,
      );
      return;
    }
    if (!range) return;
    if (key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      select(undefined);
    } else if (
      writable &&
      (key === "Delete" || key === "Backspace" || key === "Enter")
    ) {
      event.preventDefault();
      event.stopPropagation();
      replace(key === "Enter" ? [""] : []);
    } else if (writable && !command && !event.altKey && key.length === 1) {
      event.preventDefault();
      replace([key]);
    } else if (
      key.startsWith("Arrow") ||
      (command && ["y", "z"].includes(key.toLowerCase()))
    ) {
      select(undefined);
    }
  }
  return {
    selected,
    handlers: {
      onPointerDownCapture: disarm,
      onCompositionStartCapture: reset,
      onInputCapture: reset,
      onMouseDown: pointer,
      onKeyDownCapture: keyboard,
      onCopy: (event: ClipboardEvent) => copy(event, false),
      onCut: (event: ClipboardEvent) => copy(event, true),
      onPaste: paste,
      onBlur: reset,
    },
  };
}
