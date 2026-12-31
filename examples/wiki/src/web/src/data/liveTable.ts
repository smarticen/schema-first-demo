import { editBlocks, readBlock, type Editing } from "./blockEditing";
import { insertBlocks, orderedBlocks } from "./blockOrder";
import { block, patchText } from "./collaboration";

import { ambiguous, cellBudget, pipeTables, type PipeTable } from "./pipeTable";

type Entry = NonNullable<ReturnType<typeof readBlock>>;
export type LiveTableData = PipeTable<Entry>;
export const liveTables = pipeTables<Entry>;

type Editor = Editing & {
  writable: boolean;
  readTable?: (index: number) => LiveTableData | undefined;
};
// Include fences and adjacent pipe rows when revalidating a stale view.
// A changed cell in another column is fine. A replaced row is not.
function current(
  { blocks, writable, readTable }: Editor,
  table: LiveTableData,
) {
  if (!writable) return;
  const live = readTable
    ? readTable(table.index)
    : liveTables(orderedBlocks(blocks).map(readBlock)).get(table.index);
  if (live?.index !== table.index) return;
  if (live.length !== table.length || live.columns !== table.columns) return;
  const same = live.rows.every(({ node, text, id }, i) => {
    const prior = table.rows[i]!;
    return node === prior.node && text === prior.text && id === prior.id;
  });
  if (same) return live;
}

export function insertTableParagraph(
  editor: Editor,
  table: LiveTableData,
  side: "before" | "after",
) {
  const { blocks } = editor;
  if (blocks.length >= 20_000) return;
  const live = current(editor, table);
  if (!live) return;
  const at = live.index + (side === "after" ? live.length : 0);
  const fresh = block();
  editBlocks(editor, () => insertBlocks(blocks, at, [fresh]));
  if (fresh.doc) return readBlock(fresh)?.id;
}

export function updateCell(
  editor: Editor,
  table: LiveTableData,
  row: number,
  col: number,
  value: string,
) {
  if (row === 1 || ambiguous.test(value)) return false;
  const next = current(editor, table)?.rows[row];
  const cell = next?.cells[col];
  if (!next || !cell || cell.value !== table.rows[row]?.cells[col]?.value)
    return false;
  const raw = next.text.toString();
  if (cell.value !== value)
    patchText(
      editor.blocks.doc!,
      next.text,
      raw.slice(0, cell.start) + value + raw.slice(cell.end),
    );
  return true;
}

export type Resize = "addRow" | "addColumn" | "removeRow" | "removeColumn";
export function canResize(
  table: LiveTableData,
  action: Resize,
  blockCount: number,
) {
  const { rows, length, columns } = table;
  switch (action) {
    case "addRow":
      return blockCount < 20_000 && (length + 1) * columns <= cellBudget;
    case "addColumn":
      return (columns + 1) * length <= cellBudget;
    case "removeRow":
      return (
        length > 3 && rows.at(-1)!.cells.every((cell) => !cell.value.trim())
      );
    case "removeColumn":
      return (
        columns > 1 &&
        rows.every((row, i) => i === 1 || !row.cells.at(-1)!.value.trim())
      );
  }
}

// Retain every existing Y.Text, so earlier cell anchors keep their identity.
// Never delete a nonempty row or column based on an out-of-date preview.
export function resizeTable(
  editor: Editor,
  table: LiveTableData,
  action: Resize,
) {
  const live = current(editor, table);
  if (!live || !canResize(live, action, editor.blocks.length)) return false;
  const { rows, columns } = live;
  editBlocks(editor, () => {
    switch (action) {
      case "addRow":
        insertBlocks(editor.blocks, table.index + live.length, [
          block("段落", "|".repeat(columns + 1)),
        ]);
        break;
      case "removeRow": {
        // Removing the parent Y.Map would also discard any as-yet unseen
        // insertions. Clear only the observed separators and padding. The
        // same paragraph remains available for concurrent cell text.
        const { text } = rows.at(-1)!;
        text.delete(0, text.length);
        break;
      }
      case "addColumn":
        rows.forEach(({ text }, i) =>
          text.insert(text.length, i === 1 ? "---|" : "|"),
        );
        break;
      case "removeColumn":
        // Keep the pipe on the left. Unseen edits then remain *after* it,
        // making the row incomplete rather than changing the previous cell.
        for (const { text, cells } of rows) {
          const from = cells.at(-1)!.start;
          text.delete(from, text.length - from);
        }
        break;
    }
  });
  return true;
}
