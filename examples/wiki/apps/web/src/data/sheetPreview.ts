export type SheetMark = { anchor: string; locator: string };
export type Cell = { address: string; value: string; col: number; row: number };

export function sheetTarget(marks: readonly SheetMark[], focus: string) {
  const byKey = marks.find((mark) => mark.anchor === focus);
  const locator = byKey?.locator ?? focus;
  const ranges = new URLSearchParams(locator.replace(/^#/, ""));
  const sheets = Array.from(
    new Set(
      marks.map((mark) => new URLSearchParams(mark.locator).get("sheet") ?? ""),
    ),
  );
  const sheet = ranges.get("sheet") ?? sheets[0] ?? "";
  // A CSV is one unnamed sheet. XLSX always keeps the sheet in the
  // address so identical coordinates in a second sheet never bleed in.
  const anchor = focus || sheetAddress(sheet, "") || "";
  const field =
    ranges.get("cell") ?? ranges.get("range") ?? ranges.get("row") ?? "";
  return { sheets, sheet, anchor, field, merges: ranges.getAll("merge") };
}

function column(name: string) {
  let n = 0;
  for (const letter of name) n = n * 26 + letter.charCodeAt(0) - 64;
  return n;
}

export function columnLabel(n: number) {
  let text = "";
  while (n > 0) {
    text = String.fromCharCode(65 + ((n - 1) % 26)) + text;
    n = Math.floor((n - 1) / 26);
  }
  return text;
}

function coordinate(value: string) {
  const [, name, i] = /^([A-Z]{1,3})([1-9]\d{0,6})$/.exec(value) ?? [];
  if (!name || !i) return;
  const col = column(name),
    row = Number(i);
  if (col > 16384 || row > 1048576) return;
  return { col, row };
}

export function sheetAddress(sheet: string, value: string) {
  const position = new URLSearchParams();
  if (sheet) position.set("sheet", sheet);
  const input = value.trim().toUpperCase();
  if (!input) return position.toString();
  if (/^[1-9]\d{0,6}$/.test(input) && Number(input) <= 1048576) {
    position.set("row", input);
    return position.toString();
  }
  const [first, last, extra] = input.split(":");
  const start = coordinate(first ?? ""),
    end = coordinate(last ?? first ?? "");
  if (
    extra !== undefined ||
    !start ||
    !end ||
    start.col > end.col ||
    start.row > end.row
  )
    return;
  position.set(last ? "range" : "cell", input);
  return position.toString();
}

// Only split on the first delimiter. Formulae, hyperlinks and further
// equals signs remain inert text in the source's actual cell.
export function readCell(source: string): Cell | undefined {
  const at = source.indexOf("=");
  if (at < 0) return;
  const address = source.slice(0, at),
    location = coordinate(address);
  if (!location) return;
  return { ...location, address, value: source.slice(at + 1) };
}

export const rowWindow = 50,
  columnWindow = 24;

export function gridRows(rows: string[], rowOffset: number, colOffset: number) {
  const window = rows.slice(rowOffset, rowOffset + rowWindow);
  const columns = new Set<number>();
  // Merged cells or a range selection can leave gaps. Don't shift
  // later cells to a different column to fill in those gaps.
  const rowNumbers = window.map((line) => {
    let row: number | undefined;
    for (const match of line.matchAll(/(?:^|\t)([A-Z]{1,3})([1-9]\d{0,6})=/g)) {
      const n = column(match[1] ?? "");
      if (n < 1 || n > 16384 || Number(match[2]) > 1048576) continue;
      row ??= Number(match[2]);
      columns.add(n);
    }
    return row;
  });
  const sorted = Array.from(columns).sort((a, b) => a - b);
  const cols = sorted.slice(colOffset, colOffset + columnWindow);
  const visible = new Set(cols);
  // A valid sheet may contain 16,384 columns. Retain only the cells
  // being displayed instead of keeping all of them alive in React.
  const parsed = window.map((line) => {
    const row = new Map<number, Cell>();
    for (const field of line.split("\t")) {
      if (row.size === cols.length) break;
      const cell = readCell(field);
      if (cell && visible.has(cell.col)) row.set(cell.col, cell);
    }
    return row;
  });
  return {
    rows: parsed,
    rowNumbers,
    total: sorted.length,
    cols,
  };
}
