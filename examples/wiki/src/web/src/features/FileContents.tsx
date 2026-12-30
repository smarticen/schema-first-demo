import { useMemo, useState } from "react";
import {
  ChevronLeft,
  ChevronRight,
  Search,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import type { FileLocation } from "@gen/retrieval/v1/retrieval_pb";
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
    if (next === undefined) {
      invalid(true);
      return;
    }
    invalid(false);
    move(next);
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
        {target.sheet && (
          <select
            className="input"
            aria-label="工作表"
            value={target.sheet}
            onChange={(e) => move(sheetAddress(e.target.value, "") ?? "")}
          >
            {target.sheets.map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
          </select>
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
        <button className="btn btn-outline" type="submit">
          <Search size={15} />
          定位
        </button>
        {target.field && (
          <button
            className="plain-action"
            type="button"
            onClick={() => navigate("")}
          >
            全部行
          </button>
        )}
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
  const changePage = (target: number) => {
    page(target);
    shift(0);
  };
  if (!grid.cols.length) return <div className="verbatim">{content}</div>;
  return (
    <>
      {(lines.length > rowWindow || grid.total > columnWindow) && (
        <nav className="row" aria-label="预览范围">
          {lines.length > rowWindow && (
            <>
              <button
                className="plain-action"
                aria-label="上一组行"
                disabled={start === 0}
                onClick={() => changePage(start - rowWindow)}
              >
                <ChevronLeft size={14} />
              </button>
              <small>
                第 {start + 1}–{start + grid.rows.length} 条，共 {lines.length}{" "}
                条
              </small>
              <button
                className="plain-action"
                aria-label="下一组行"
                disabled={start + rowWindow >= lines.length}
                onClick={() => changePage(start + rowWindow)}
              >
                <ChevronRight size={14} />
              </button>
            </>
          )}
          {grid.total > columnWindow && (
            <>
              <button
                className="plain-action"
                disabled={col === 0}
                onClick={() => shift(col - columnWindow)}
              >
                前一组列
              </button>
              <button
                className="plain-action"
                disabled={col + columnWindow >= grid.total}
                onClick={() => shift(col + columnWindow)}
              >
                后一组列
              </button>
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
                      {cell && (
                        <>
                          <small>{cell.address}</small>
                          {cell.value}
                        </>
                      )}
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
    <figure className="preview-page">
      <figcaption className="row">
        <button
          className="plain-action"
          disabled={!prev?.previewUrl}
          aria-label="上一页"
          onClick={() => prev && move(prev.anchor)}
        >
          <ChevronLeft size={16} />
        </button>
        <span>{label}</span>
        <button
          className="plain-action"
          disabled={!next?.previewUrl}
          aria-label="下一页"
          onClick={() => next && move(next.anchor)}
        >
          <ChevronRight size={16} />
        </button>
        {status === "ok" && (
          <button className="plain-action" onClick={() => toggle(!zoom)}>
            {zoom ? <ZoomOut size={15} /> : <ZoomIn size={15} />}
            {zoom ? "适合窗口" : "放大"}
          </button>
        )}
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
