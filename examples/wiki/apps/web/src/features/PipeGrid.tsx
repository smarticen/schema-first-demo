import type { ReactNode, Ref } from "react";
import type { PipeTable } from "../data/pipeTable";
import type { Caret } from "../data/collaboration";

// Row one is the Markdown delimiter. Keep the original row indexes and
// character ranges for edits, remote carets and keyboard navigation.
export function PipeGrid<T>({
  table,
  label,
  ref,
  carets,
  render,
}: {
  table: PipeTable<T>;
  label: string;
  ref?: Ref<HTMLTableElement>;
  carets?: (row: T) => Caret[];
  render?: (
    row: PipeTable<T>["rows"][number],
    index: number,
    column: number,
  ) => ReactNode;
}) {
  function rowAt(index: number) {
    const row = table.rows[index]!;
    const remote = carets?.(row);
    const Tag = index ? "td" : "th";
    return (
      <tr key={"id" in row && typeof row.id === "string" ? row.id : index}>
        {row.cells.map((cell, column) => {
          const names = remote
            ?.filter(({ offset }) => offset >= cell.start && offset <= cell.end)
            .map(({ author }) => author)
            .join("、");
          return (
            <Tag
              key={column}
              scope={index ? undefined : "col"}
              data-peer={names || undefined}
            >
              {render ? render(row, index, column) : cell.value.trim()}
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
    <div className={render ? "live-table-scroll" : "sheet"}>
      <table
        ref={ref}
        aria-label={label}
        style={render && { minWidth: table.columns * 102 }}
      >
        <thead>{rowAt(0)}</thead>
        <tbody>{table.rows.slice(2).map((_, i) => rowAt(i + 2))}</tbody>
      </table>
    </div>
  );
}

export function cellLabel(index: number, column: number) {
  const row = index ? "第 " + (index - 1) + " 行" : "表头";
  return row + "第 " + (column + 1) + " 列";
}
