import { item } from "@client/pages/actions";
import { cellLabel, PipeGrid } from "./PipeGrid";
import { editorPopup } from "./BlockTools";
import { capturedInput, composingKey, useTextSelection } from "./capturedInput";
import { useLayoutEffect, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  Columns2,
  Ellipsis,
  Rows2,
  Minus,
} from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { commentAnchor } from "../data/collaboration";
import type { LiveEditor } from "./Collaborative";
import {
  canResize,
  insertTableParagraph,
  resizeTable,
  updateCell,
  type LiveTableData,
  type Resize,
} from "../data/liveTable";
import { ambiguous } from "../data/pipeTable";
import "../styles/liveTable.css";

type Props = LiveEditor & { table: LiveTableData };
type Point = [row: number, column: number];
const actions = [
  ["addRow", "添加行", Rows2],
  ["addColumn", "添加列", Columns2],
  ["removeRow", "移除末尾空行", Minus],
  ["removeColumn", "移除末尾空列", Minus],
] as const;

export default function LiveTable(props: Props) {
  const { table, writable, blocks, carets } = props;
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
    props.focus.current = { id, position: 0 };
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
  return (
    <section className="live-table">
      <PipeGrid
        {...{ table, carets }}
        ref={root}
        label="协作表格"
        render={(_, index, column) => (
          <Cell
            editor={props}
            {...{ index, column, report }}
            move={(target) => {
              if (target === table.length && writable) resize("addRow", column);
              else focus(target, column);
            }}
          />
        )}
      />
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
                {...editorPopup(inserted)}
              >
                {item("上方插入段落", () => insert("before"), {
                  icon: ArrowUp,
                })}
                {item("下方插入段落", () => insert("after"), {
                  icon: ArrowDown,
                })}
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
  const composing = useRef<LiveTableData | null>(null);
  const input = useTextSelection(text, composing);
  const [draft, setDraft] = useState<string>();
  function point({ currentTarget }: React.SyntheticEvent<HTMLTextAreaElement>) {
    peer.point?.(id, text, cell.start + currentTarget.selectionStart);
  }

  useLayoutEffect(() => {
    if (!writable) {
      composing.current = null;
      setDraft(undefined);
    }
  }, [writable]);

  function commit(value: string, snapshot = table) {
    if (!writable || value === cell.value) return;
    if (ambiguous.test(value)) {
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
      {...input}
      id={column ? undefined : "block-" + id}
      rows={1}
      aria-label={cellLabel(index, column)}
      data-row-index={table.index + index}
      data-row-id={"block-" + id}
      data-cell={index + "-" + column}
      data-cell-start={cell.start}
      data-cell-end={cell.end}
      readOnly={!writable}
      value={writable ? (draft ?? cell.value) : cell.value}
      placeholder={index ? undefined : "列 " + (column + 1)}
      onFocus={point}
      onSelect={point}
      onBlur={() => {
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
        if (composingKey(event.nativeEvent) || composing.current) return;
        const command = event.metaKey || event.ctrlKey;
        if (event.key === "Enter" && !command && !event.altKey) {
          event.preventDefault();
          // Source row 1 is the hidden Markdown delimiter.
          const step = event.shiftKey ? -1 : 1;
          const next = index + step;
          move(next === 1 ? next + step : next);
        } else if (
          command &&
          event.altKey &&
          event.code === "KeyM" &&
          writable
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
