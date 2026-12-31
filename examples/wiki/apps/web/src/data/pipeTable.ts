type Line = { kind: string; text: { toString(): string } };
type Cell = { start: number; end: number; value: string };
type Row<T> = T & { cells: Cell[] };
export type PipeTable<T> = {
  length: number;
  columns: number;
  index: number;
  rows: Row<T>[];
};

// A pipe run must be rectangular in its entirety. Neither fill blank cells
// nor discard excess fields like a permissive Markdown renderer. Row text
// and offsets (including whitespace) refer to the original string or Y.Text.
export const cellBudget = 20_000;
export const ambiguous = /[|\\`\r\n]/;
const divider = /^:?-{3,}:?$/;

function readRow<T extends Line>(entry: T, limit: number): Row<T> | undefined {
  const raw = entry.text.toString();
  if (!/^\|.*\|$/.test(raw)) return;
  const cells: Cell[] = [];
  let start = 1;
  for (let end = 1; end < raw.length; end++) {
    if (raw[end] !== "|") continue;
    if (cells.length >= limit) return;
    const value = raw.slice(start, end);
    if (ambiguous.test(value)) return;
    cells.push({ start, end, value });
    start = end + 1;
  }
  return { ...entry, cells };
}

export function isPipe(entry: Line | undefined) {
  return entry?.kind === "段落" && entry.text.toString().startsWith("|");
}

export function pipeTables<T extends Line>(
  entries: (T | undefined)[],
  budget = cellBudget,
) {
  const result = new Map<number, PipeTable<T>>();
  let fence = "";
  for (let index = 0; index < entries.length;) {
    const first = entries[index];
    const line = first?.kind === "段落" ? first.text.toString().trim() : "";
    const marker = line.match(/^(`{3,}|~{3,})/)?.[1];
    if (marker && !fence) fence = marker;
    else if (marker && marker.startsWith(fence) && line === marker) fence = "";
    if (fence || !isPipe(first)) {
      index++;
      continue;
    }
    let end = index + 1;
    while (isPipe(entries[end])) end++;
    const rows: Row<T>[] = [];
    for (let i = index; i < end; i++) {
      const row = readRow(
        entries[i]!,
        rows[0]?.cells.length ?? Math.floor(budget / (end - index)),
      );
      if (!row || (i !== index && row.cells.length !== rows[0]!.cells.length))
        break;
      if (
        i === index + 1 &&
        !row.cells.every((cell) => divider.test(cell.value.trim()))
      )
        break;
      rows.push(row);
    }
    if (rows.length >= 3 && rows.length === end - index) {
      result.set(index, {
        index,
        rows,
        length: rows.length,
        columns: rows[0]!.cells.length,
      });
    }
    index = end;
  }
  return result;
}
