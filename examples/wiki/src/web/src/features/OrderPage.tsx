import { useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { orderedPage } from "../data/orderDraft";

// Keep the edit index absolute. A page change never truncates the draft.
export function useOrderPage<T>(rows: T[], label: string) {
  const [position, reveal] = useState(0);
  const { entries, start, end } = orderedPage(rows, position);
  const controls = (start > 0 || end < rows.length) && (
    <div className="owner-pagination" role="group" aria-label={label + "翻页"}>
      <small>
        {label} {start + 1}–{end} / {rows.length}
      </small>
      <button
        type="button"
        className="icon-btn"
        aria-label={"上一页" + label}
        disabled={!start}
        onClick={() => reveal(start - 1)}
      >
        <ChevronLeft size={16} />
      </button>
      <button
        type="button"
        className="icon-btn"
        aria-label={"下一页" + label}
        disabled={end === rows.length}
        onClick={() => reveal(end)}
      >
        <ChevronRight size={16} />
      </button>
    </div>
  );
  return { entries, controls, reveal };
}
