import { capturedInput } from "./capturedInput";
import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import {
  ArrowDown,
  ArrowUp,
  Columns2,
  Ellipsis,
  Rows2,
  Minus,
} from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { trackSelection, type Editing, type Focus } from "../data/blockEditing";
import {
  commentAnchor,
  position,
  type CommentAnchor,
  type LivePeer,
  type connect,
} from "../data/collaboration";
import {
  canResize,
  insertTableParagraph,
  resizeTable,
  updateCell,
  type LiveTableData,
  type Resize,
} from "../data/liveTable";
import "../styles/liveTable.css";

type Props = Editing & {
  table: LiveTableData;
  paragraphFocus: RefObject<Focus | null>;
  writable: boolean;
  peer: Parameters<typeof connect>[3];
  peers?: LivePeer[];
  annotate?: (anchor: CommentAnchor) => void;
};
type Point = [row: number, column: number];
const actions = [
  ["addRow", "添加行", Rows2],
  ["addColumn", "添加列", Columns2],
  ["removeRow", "移除末尾空行", Minus],
  ["removeColumn", "移除末尾空列", Minus],
] as const;

export default function LiveTable(props: Props) {
  const { table, writable, blocks, peers, peer } = props;
  const root = useRef<HTMLTableElement>(null);
  const after = useRef<Point | null>(null);
  const [message, report] = useState("");
  const menuTable = useRef<LiveTableData | null>(null);
  const inserted = useRef(false);
  function insert(side: "before" | "after") {
    const observed = menuTable.current;
    if (!observed || !writable) return;
    const id = insertTableParagraph(props, observed, side);
    if (!id) {
      report(
        blocks.length >= 20_000
          ? "文档已达 20,000 个区块上限。"
          : "表格已变化，请核对后重试。",
      );
      return;
    }
    report("");
    inserted.current = true;
    props.paragraphFocus.current = { id, position: 0 };
  }
  function focus(row: number, column: number) {
    const input = root.current?.querySelector<HTMLTextAreaElement>(
      '[data-cell="' + row + "-" + column + '"]',
    );
    input?.focus();
  }
  useLayoutEffect(() => {
    if (after.current) focus(...after.current);
    after.current = null;
  });
  function resize(action: Resize, column = 0) {
    if (!resizeTable(props, table, action)) {
      report("表格已变化，请核对后重试。");
      return;
    }
    report("");
    if (action === "addRow") after.current = [table.length, column];
    if (action === "addColumn") after.current = [0, table.columns];
  }
  function rowAt(index: number) {
    const row = table.rows[index]!;
    const remote = (peers ?? []).flatMap((visitor) => {
      if (
        visitor.client === peer.client ||
        visitor.focus !== row.id ||
        !visitor.cursor
      )
        return [];
      const offset = position(blocks.doc!, row.text, visitor.cursor);
      return offset == null ? [] : [{ offset, name: visitor.author }];
    });
    const Tag = index ? "td" : "th";
    return (
      <tr key={row.id}>
        {row.cells.map((cell, column) => {
          const names = remote
            .filter(({ offset }) => offset >= cell.start && offset <= cell.end)
            .map(({ name }) => name)
            .join("、");
          return (
            <Tag
              key={column}
              scope={index ? undefined : "col"}
              data-peer={names || undefined}
            >
              <Cell
                editor={props}
                index={index}
                column={column}
                report={report}
                move={(target) => {
                  if (target === table.length && writable)
                    resize("addRow", column);
                  else focus(target, column);
                }}
              />
              {names && (
                <small className="cell-peer" title={names}>
                  {names}
                </small>
              )}
            </Tag>
          );
        })}
      </tr>
    );
  }
  return (
    <section className="live-table">
      <div className="live-table-scroll">
        <table
          ref={root}
          aria-label="协作表格"
          style={{ minWidth: table.columns * 102 }}
        >
          <thead>{rowAt(0)}</thead>
          <tbody>{table.rows.slice(2).map((_, i) => rowAt(i + 2))}</tbody>
        </table>
      </div>
      {writable && (
        <div className="live-table-tools">
          {actions.map(([action, label, Icon]) => (
            <button
              type="button"
              key={action}
              aria-label={label}
              title={label}
              disabled={!canResize(table, action, blocks.length)}
              onClick={() => resize(action)}
            >
              <Icon size={13} />
              {label}
            </button>
          ))}
          <DropdownMenu.Root
            modal={false}
            onOpenChange={(open) => {
              menuTable.current = open ? table : null;
            }}
          >
            <DropdownMenu.Trigger type="button">
              <Ellipsis size={15} aria-hidden="true" />
              表格操作
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content
                className="popup"
                align="start"
                sideOffset={5}
                collisionPadding={10}
                onCloseAutoFocus={(event) => {
                  if (inserted.current) event.preventDefault();
                  inserted.current = false;
                }}
              >
                <DropdownMenu.Item onSelect={() => insert("before")}>
                  <ArrowUp size={15} aria-hidden="true" />
                  上方插入段落
                </DropdownMenu.Item>
                <DropdownMenu.Item onSelect={() => insert("after")}>
                  <ArrowDown size={15} aria-hidden="true" />
                  下方插入段落
                </DropdownMenu.Item>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        </div>
      )}
      {writable && message && <small role="alert">{message}</small>}
    </section>
  );
}

function Cell({
  editor,
  index,
  column,
  report,
  move,
}: {
  editor: Props;
  index: number;
  column: number;
  report: (message: string) => void;
  move: (target: number) => void;
}) {
  const { table, peer, writable, undo, annotate } = editor;
  const { text, id, cells } = table.rows[index]!;
  const cell = cells[column]!;
  const input = useRef<HTMLTextAreaElement>(null);
  const selection = useRef<ReturnType<typeof trackSelection> | null>(null);
  const composing = useRef<LiveTableData | null>(null);
  const [draft, setDraft] = useState<string>();
  const label =
    (index ? "第 " + (index - 1) + " 行" : "表头") +
    "第 " +
    (column + 1) +
    " 列";

  // Only the focused control subscribes to Yjs. Relative positions live in
  // the entire row, while DOM offsets are local to the current cell.
  function stop() {
    selection.current?.destroy();
    selection.current = null;
  }
  useLayoutEffect(() => stop, [text]);
  useLayoutEffect(() => {
    const box = input.current;
    const range = selection.current?.consume();
    if (box && range && box === document.activeElement && !composing.current) {
      box.setSelectionRange(
        Math.max(0, range.start - cell.start),
        Math.max(0, range.end - cell.start),
        range.direction,
      );
    }
    if (!writable) {
      composing.current = null;
      setDraft(undefined);
    }
  }, [text, cell, writable]);

  function commit(value: string, snapshot = table) {
    if (!writable || value === cell.value) return;
    if (/[|\\`\r\n]/.test(value)) {
      report("单元格仅接受单行文本。请使用全角竖线、反斜线或引号。");
      return;
    }
    if (!updateCell(editor, snapshot, index, column, value)) {
      report("该单元格已变化，请核对后重新输入。");
      return;
    }
    report("");
  }
  return (
    <textarea
      ref={input}
      id={column ? undefined : "block-" + id}
      rows={1}
      aria-label={label}
      data-cell={index + "-" + column}
      data-cell-start={cell.start}
      data-cell-end={cell.end}
      readOnly={!writable}
      value={writable ? (draft ?? cell.value) : cell.value}
      placeholder={index ? undefined : "列 " + (column + 1)}
      onFocus={({ currentTarget: box }) => {
        stop();
        selection.current = trackSelection(text, () => {
          const start = Number(box.dataset.cellStart);
          return composing.current
            ? undefined
            : {
                start: start + box.selectionStart,
                end: start + box.selectionEnd,
                direction: box.selectionDirection,
              };
        });
        peer.point?.(id, text, cell.start + box.selectionStart);
      }}
      onSelect={({ currentTarget: box }) =>
        peer.point?.(id, text, cell.start + box.selectionStart)
      }
      onBlur={() => {
        stop();
        undo.stopCapturing();
        peer.point?.("");
      }}
      onCompositionStart={() => {
        if (writable) composing.current = table;
      }}
      onCompositionEnd={({ currentTarget: box }) => {
        const pending = composing.current;
        composing.current = null;
        setDraft(undefined);
        if (pending) commit(box.value, pending);
      }}
      {...capturedInput(({ currentTarget: box }) => {
        if (!writable) return;
        if (composing.current) setDraft(box.value);
        else commit(box.value);
      })}
      onKeyDown={(event) => {
        if (
          event.nativeEvent.isComposing ||
          event.nativeEvent.keyCode === 229 ||
          composing.current
        )
          return;
        const command = event.metaKey || event.ctrlKey;
        if (event.key === "Enter" && !command && !event.altKey) {
          event.preventDefault();
          move(
            event.shiftKey
              ? index === 2
                ? 0
                : index - 1
              : index === 0
                ? 2
                : index + 1,
          );
        } else if (
          command &&
          event.altKey &&
          event.code === "KeyM" &&
          writable &&
          annotate
        ) {
          event.preventDefault();
          const box = event.currentTarget;
          annotate(
            commentAnchor(
              id,
              text,
              cell.start + box.selectionStart,
              cell.start + box.selectionEnd,
            ),
          );
        }
      }}
    />
  );
}
