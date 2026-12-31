import {
  useEffectEvent,
  useLayoutEffect,
  useRef,
  type DependencyList,
} from "react";
import { Bold, Italic, Strikethrough, Code, MessageSquare } from "lucide-react";
import {
  Decoration,
  EditorView,
  WidgetType,
  type DecorationSet,
  type EditorViewConfig,
} from "@codemirror/view";
import { EditorState, StateEffect, StateField } from "@codemirror/state";
import { yCollab } from "y-codemirror.next";
import type * as Y from "yjs";
import {
  erasedText,
  visibleSlice,
  inlineLayout,
  markers,
  type Style,
} from "../data/inlineFormat";
import type { Caret } from "../data/collaboration";
import { composingKey } from "./capturedInput";
import { blockClass, type Block, readBlock } from "../data/blockEditing";
import "../styles/liveText.css";

const choices = [
  ["bold", "加粗", Bold, "B"],
  ["italic", "斜体", Italic, "I"],
  ["strike", "删除线", Strikethrough, "Shift+X"],
  ["code", "行内代码", Code, "E"],
] as const;

// Textareas expose selection offsets but no selection rectangle. The
// same non-interactive mirror used for remote cursors gives us wrapped
// line positions. Contenteditable blocks expose their range directly.
function selectedBounds(block: HTMLElement) {
  const mirror = block.querySelector(".selection-mirror span");
  if (mirror) return mirror.getBoundingClientRect();
  const selected = window.getSelection();
  if (!selected?.rangeCount || !block.contains(selected.anchorNode)) return;
  return selected.getRangeAt(0).getBoundingClientRect();
}

export function selectedStyles(
  syntax: ReturnType<typeof inlineLayout>,
  start: number,
  end: number,
) {
  const pressed: Style[] = [];
  for (const { style, outer } of syntax) {
    if (!style || !outer || outer.from > start || outer.to < end) continue;
    if (Object.hasOwn(markers, style)) pressed.push(style as Style);
  }
  return pressed;
}
export function SelectionTools({
  pressed,
  onStyle,
  onComment,
}: {
  pressed: Style[];
  onStyle: (style: Style) => void;
  onComment?: () => void;
}) {
  const root = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const tools = root.current,
      block = tools?.parentElement;
    if (!tools || !block) return;
    const place = () => {
      const bounds = block.getBoundingClientRect(),
        selection = selectedBounds(block);
      if (!selection?.height) return;
      const inset =
        selection.left -
        bounds.left +
        (selection.width - tools.offsetWidth) / 2;
      let left = Math.max(0, Math.min(inset, bounds.width - tools.offsetWidth));
      // Flip below the selection if it sits just below the app bar.
      const above = selection.top - tools.offsetHeight - 8;
      const y =
        above < 52 && selection.bottom + tools.offsetHeight + 8 <= innerHeight
          ? selection.bottom + 8
          : above;
      // Empty source lines may sit between a heading and the selection.
      // Check only preceding blocks that actually overlap the toolbar.
      for (
        let row = block.previousElementSibling;
        row && y === above;
        row = row.previousElementSibling
      ) {
        if (row.getBoundingClientRect().bottom <= y) break;
        const heading = row.querySelector('.cm-line[class*="cm-live-heading"]');
        if (!heading) continue;
        const text = document.createRange();
        text.selectNodeContents(heading);
        const title = text.getBoundingClientRect();
        const side = title.right - bounds.left + 12;
        if (
          title.bottom > y &&
          title.top < selection.top &&
          side + tools.offsetWidth <= bounds.width &&
          side <= selection.right - bounds.left
        )
          left = Math.max(left, side);
      }
      tools.style.left = Math.round(left) + "px";
      tools.style.top = Math.round(y - bounds.top) + "px";
    };
    place();
    const observer = new ResizeObserver(place);
    observer.observe(block);
    window.addEventListener("scroll", place, true);
    return () => {
      observer.disconnect();
      window.removeEventListener("scroll", place, true);
    };
  });
  return (
    <div
      ref={root}
      className="selection-tools"
      role="toolbar"
      aria-label="文字样式"
      onMouseDown={(e) => e.preventDefault()}
    >
      {choices.map(([style, label, Icon, key]) => (
        <button
          key={style}
          type="button"
          aria-label={label}
          aria-pressed={pressed.includes(style)}
          title={label + " · Ctrl / ⌘ + " + key}
          onClick={() => onStyle(style)}
        >
          <Icon size={16} />
        </button>
      ))}
      {onComment && (
        <button
          type="button"
          title="批注选中文字"
          aria-label="批注选中文字"
          onClick={onComment}
        >
          <MessageSquare size={15} />
        </button>
      )}
    </div>
  );
}

function layout(state: EditorState) {
  const hidden = [];
  const visible = [];
  const syntax = inlineLayout(state.doc.toString());
  for (const { from, to, style, hint } of syntax) {
    if (!style) hidden.push(Decoration.replace({}).range(from, to));
    else if (/^(heading|quote|bullet)/.test(style))
      visible.push(
        Decoration.line({ class: "cm-live-" + style }).range(
          state.doc.lineAt(from).from,
        ),
      );
    else if (from < to)
      visible.push(
        Decoration.mark({
          class: "cm-live-" + style,
          attributes: hint ? { title: hint } : {},
        }).range(from, to),
      );
  }
  return {
    syntax,
    all: Decoration.set([...hidden, ...visible], true),
    hidden: Decoration.set(hidden, true),
  };
}

export const formatted = StateField.define({
  create: layout,
  update(value, tr) {
    return tr.docChanged ? layout(tr.state) : value;
  },
  provide(field) {
    return [
      EditorView.decorations.from(field, (v) => v.all),
      EditorView.atomicRanges.of((view) => view.state.field(field).hidden),
    ];
  },
});

// This filter is only for local user deletions and replacements. Never reinterpret Yjs
// transactions, IME composition, undo, or a programmatic block edit.
export const eraseEmptyRuns = EditorState.transactionFilter.of((tr) => {
  if (
    !tr.docChanged ||
    tr.isUserEvent("input.type.compose") ||
    !["delete", "input.type", "input.paste"].some((type) =>
      tr.isUserEvent(type),
    )
  )
    return tr;
  let ranges: ReturnType<typeof erasedText>;
  let changes = 0,
    replacement = "";
  tr.changes.iterChanges((from, to, _from, _to, insert) => {
    changes++;
    if (from < to) {
      replacement = insert.toString();
      ranges = erasedText(
        tr.startState.doc.toString(),
        from,
        to,
        !!replacement,
      );
    }
  });
  if (changes !== 1 || !ranges) return tr;
  if (!ranges.length) return [];
  return {
    changes: [{ ...ranges[0]!, insert: replacement }, ...ranges.slice(1)],
    selection: { anchor: ranges[0]!.from + replacement.length },
    scrollIntoView: true,
    userEvent: replacement ? "input.type" : "delete",
  };
});

class RemoteCaret extends WidgetType {
  constructor(readonly person: Caret) {
    super();
  }
  eq(other: RemoteCaret) {
    return (
      other.person.client === this.person.client &&
      other.person.author === this.person.author
    );
  }
  toDOM() {
    const caret = document.createElement("i");
    caret.className = "remote-caret";
    caret.setAttribute("aria-hidden", "true");
    const label = document.createElement("b");
    label.textContent = this.person.author;
    caret.append(label);
    return caret;
  }
}
const showPeers = StateEffect.define<DecorationSet>();
const carets = StateField.define({
  create: () => Decoration.none,
  update(value, tr) {
    for (const e of tr.effects) if (e.is(showPeers)) return e.value;
    return value.map(tr.changes);
  },
  provide: (field) => EditorView.decorations.from(field),
});

// Keep one view per mounted document. Only collaborative blocks are bound
// to Y.Text. The source editor supplies its own history and line separator.
export function useProse(
  configure: () => EditorViewConfig,
  dependencies: DependencyList,
) {
  const root = useRef<HTMLDivElement>(null);
  const editor = useRef<EditorView | null>(null);
  useLayoutEffect(() => {
    const { extensions = [], ...config } = configure();
    const view = new EditorView({
      ...config,
      parent: root.current!,
      extensions: [
        EditorView.lineWrapping,
        formatted,
        eraseEmptyRuns,
        EditorView.clipboardOutputFilter.of((value, state) => {
          const { from, to } = state.selection.main;
          return from !== to && state.sliceDoc(from, to) === value
            ? visibleSlice(
                state.doc.toString(),
                from,
                to,
                state.field(formatted).syntax,
              )
            : value;
        }),
        extensions,
      ],
    });
    editor.current = view;
    return () => {
      editor.current = null;
      view.destroy();
    };
  }, dependencies);
  return { root, editor };
}

type Options = {
  id: string;
  kind: string;
  text: Y.Text;
  undo: Y.UndoManager;
  writable: boolean;
  index: number;
  peers: Caret[];
  select: (start: number, end: number) => void;
  blur: () => void;
  keyboard: (event: KeyboardEvent, start: number, end: number) => boolean;
};
export function LiveText(props: Options) {
  const { text, id, writable, undo, peers, index } = props;
  const keyboard = useEffectEvent(props.keyboard);
  const blur = useEffectEvent(props.blur);
  const select = useEffectEvent(props.select);
  const { root, editor } = useProse(
    () => ({
      doc: text.toString(),
      extensions: [
        EditorState.readOnly.of(!writable),
        EditorView.editable.of(writable),
        EditorView.contentAttributes.of({
          id: "block-" + id,
          role: "textbox",
          "aria-readonly": String(!writable),
          tabindex: "0",
        }),
        carets,
        // Use the existing block, Yjs history and websocket room. Presence
        // uses the same document-relative anchors as unformatted blocks.
        yCollab(text, null, { undoManager: writable ? undo : false }),
        EditorView.domEventHandlers({
          keydown(e, v) {
            if (composingKey(e)) return false;
            const { from, to } = v.state.selection.main;
            return keyboard(e, from, to);
          },
          blur,
        }),
        EditorView.updateListener.of((update) => {
          if (
            update.view.hasFocus &&
            (update.selectionSet || update.focusChanged || update.docChanged)
          ) {
            const { from, to } = update.state.selection.main;
            select(from, to);
          }
        }),
      ],
    }),
    [text, id, writable, undo],
  );

  useLayoutEffect(() => {
    const view = editor.current;
    if (!view) return;
    view.contentDOM.setAttribute("aria-label", "正文 " + (index + 1));
    view.contentDOM.dataset.blockIndex = String(index);
    const widgets = peers
      .filter((p) => p.offset <= view.state.doc.length)
      .map((p) =>
        Decoration.widget({ widget: new RemoteCaret(p), side: 1 }).range(
          p.offset,
        ),
      );
    if (widgets.length || view.state.field(carets).size)
      view.dispatch({ effects: showPeers.of(Decoration.set(widgets, true)) });
  });
  return (
    <div
      className={["live-prose", blockClass(props.kind)]
        .filter(Boolean)
        .join(" ")}
      ref={root}
    />
  );
}

export function focusRow(node: Block | undefined, atEnd: boolean) {
  const row = readBlock(node);
  if (!row) return false;
  const control = document.getElementById("block-" + row.id);
  return focusBlock(control, atEnd ? row.text.length : 0);
}

// Programmatic moves, comments and keyboard navigation keep using source
// offsets, even when the selected content includes hidden formatting marks.
export function focusBlock(
  control: HTMLElement | null,
  start: number,
  end = start,
) {
  if (!control?.isConnected) return false;
  if (
    control instanceof HTMLTextAreaElement ||
    control instanceof HTMLInputElement
  ) {
    control.focus();
    control.setSelectionRange(start, end);
    return true;
  }
  const view = EditorView.findFromDOM(control);
  if (!view) return false;
  const size = view.state.doc.length;
  view.focus();
  view.dispatch({
    selection: { anchor: Math.min(start, size), head: Math.min(end, size) },
    scrollIntoView: true,
  });
  return true;
}
