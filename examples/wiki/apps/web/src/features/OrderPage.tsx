import { useState } from "react";
import { PageTurns } from "../components/controls";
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
      <PageTurns
        label={label}
        previous={start ? () => reveal(start - 1) : undefined}
        next={end === rows.length ? undefined : () => reveal(end)}
      />
    </div>
  );
  return { entries, controls, reveal };
}
