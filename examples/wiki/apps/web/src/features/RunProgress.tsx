import { catalog } from "@client/wiki/rules";
import { useState } from "react";
import { useLookups, visibleData } from "../data/queryAccess";
import { getSource } from "@client/source/v1/source-SourceService_connectquery";
import type { RefreshRun } from "@client/refresh/v1/refresh_pb";
import type { WorkspaceInfo } from "../app/workspace";

const { refresh: states, phase: phases } = catalog;

export function runState(run: RefreshRun) {
  if (run.unchanged) return "无变化";
  if (run.state === "running" && run.phase === "queued") return "已排队";
  if (run.state === "running" && phases[run.phase])
    return "正在" + phases[run.phase];
  return states[run.state] ?? run.state;
}

export function RunProgress({
  run,
  info,
}: {
  run: RefreshRun;
  info: WorkspaceInfo;
}) {
  const [open, setOpen] = useState(false);
  // Resolve only expanded, permitted rows. A stored ID is not a grant.
  const { sources } = run;
  const visible = open && info.can(getSource) ? sources : [];
  const ids = new Set(visible.map((s) => s.sourceId).filter(Boolean));
  const names = new Map<string, string>();
  const lookups = useLookups(
    getSource,
    Array.from(ids, (id) => ({ id })),
  );
  for (const result of lookups) {
    const source = visibleData(result);
    if (source) names.set(source.id, source.name);
  }
  if (!sources.length) return null;
  const done = sources.filter((s) => s.state !== "running").length;
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>
        外部来源 · 已处理 {done}/{sources.length}
      </summary>
      {open &&
        sources.map(({ sourceId, state }, index) => (
          <div className="bar" key={sourceId || index}>
            <span>{names.get(sourceId) || "来源 " + (index + 1)}</span>
            <span className="muted">{states[state] ?? state}</span>
          </div>
        ))}
    </details>
  );
}
