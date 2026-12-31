import { ui } from "@client/pages/actions";
import { select } from "./draftFields";
import { PageTurns } from "../components/controls";
import { useMemo, useState } from "react";
import { Search, ZoomIn, ZoomOut } from "lucide-react";
import type { FileLocation } from "@client/retrieval/v1/retrieval_pb";
import {
  columnLabel,
  columnWindow,
  gridRows,
  rowWindow,
  sheetAddress,
  type sheetTarget,
} from "../data/sheetPreview";
import "../styles/filePreview.css";

type Move = { move: (anchor: string) => void };

export function SheetControls({
  target,
  move,
}: { target: ReturnType<typeof sheetTarget> } & Move) {
  const [address, setAddress] = useState(target.field);
  const [bad, invalid] = useState(false);
  function navigate(value: string) {
    const next = sheetAddress(target.sheet, value);
    invalid(next === undefined);
    if (next !== undefined) move(next);
  }
  return (
    <div className="stack">
      <form
        className="sheet-tools"
        onSubmit={(event) => {
          event.preventDefault();
          navigate(address);
        }}
      >
        {target.sheet &&
          select(
            "工作表",
            target.sheet,
            (name) => move(sheetAddress(name, "") ?? ""),
            target.sheets.map((id) => ({ id, label: id })),
            { inline: true },
          )}
        <input
          className="input"
          aria-label="单元格、区域或行号"
          value={address}
          placeholder="B2、B2:D8 或行号"
          onChange={(e) => {
            invalid(false);
            setAddress(e.target.value);
          }}
        />
        {ui.outline("定位", "submit", { icon: Search })}
        {target.field && ui.plain("全部行", () => navigate(""))}
      </form>
      {bad && <small role="alert">请输入 B2、B2:D8 或行号。</small>}
    </div>
  );
}

export function Cells({ content }: { content: string }) {
  const lines = useMemo(() => content.split(/\n+/).filter(Boolean), [content]);
  const [start, page] = useState(0),
    [col, shift] = useState(0);
  const grid = useMemo(() => gridRows(lines, start, col), [lines, start, col]);
  function pageAt(target: number) {
    if (target < 0 || target >= lines.length) return;
    return () => {
      page(target);
      shift(0);
    };
  }
  if (!grid.cols.length) return <div className="verbatim">{content}</div>;
  return (
    <>
      {(lines.length > rowWindow || grid.total > columnWindow) && (
        <nav className="row" aria-label="预览范围">
          {lines.length > rowWindow && (
            <PageTurns
              mode="rows"
              previous={pageAt(start - rowWindow)}
              next={pageAt(start + rowWindow)}
            >
              <small>
                第 {start + 1}–{start + grid.rows.length} 条，共 {lines.length}{" "}
                条
              </small>
            </PageTurns>
          )}
          {grid.total > columnWindow && (
            <>
              {ui.plain("前一组列", () => shift(col - columnWindow), {
                disabled: col === 0,
              })}
              {ui.plain("后一组列", () => shift(col + columnWindow), {
                disabled: col + columnWindow >= grid.total,
              })}
            </>
          )}
        </nav>
      )}
      <div className="sheet" tabIndex={0} role="region" aria-label="表格预览">
        <table>
          <thead>
            <tr>
              <th aria-label="行号" />
              {grid.cols.map((n) => (
                <th key={n} scope="col">
                  {columnLabel(n)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {grid.rows.map((row, index) => (
              <tr key={index}>
                <th scope="row">{grid.rowNumbers[index]}</th>
                {grid.cols.map((n) => {
                  const cell = row.get(n);
                  return (
                    <td key={n}>
                      {cell && <small>{cell.address}</small>}
                      {cell?.value}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

export function PageImage({
  locations,
  selected,
  move,
  label,
}: {
  locations: FileLocation[];
  selected: FileLocation;
  label: string;
} & Move) {
  const [status, setStatus] = useState<"loading" | "ok" | "failed">("loading");
  const [zoom, toggle] = useState(false);
  const index = locations.indexOf(selected);
  const prev = locations[index - 1],
    next = locations[index + 1];
  return (
    <figure className="min-w-zero m-zero">
      <figcaption className="row mb-control quiet-detail">
        <PageTurns
          mode="preview"
          previous={prev?.previewUrl ? () => move(prev.anchor) : undefined}
          next={next?.previewUrl ? () => move(next.anchor) : undefined}
        >
          <span>{label}</span>
        </PageTurns>
        {status === "ok" &&
          ui.plain(zoom ? "适合窗口" : "放大", () => toggle(!zoom), {
            icon: zoom ? ZoomOut : ZoomIn,
          })}
      </figcaption>
      {status === "loading" && <small role="status">正在加载原件预览…</small>}
      {status === "failed" ? (
        <p role="status">暂时无法显示原件版面，可查看下方摘录。</p>
      ) : (
        <div className={zoom ? "preview-paper enlarged" : "preview-paper"}>
          <img
            src={selected.previewUrl}
            decoding="async"
            alt={label + " 原件预览"}
            onLoad={() => setStatus("ok")}
            onError={() => setStatus("failed")}
          />
        </div>
      )}
    </figure>
  );
}
