import { useState } from "react";
import { useQuery } from "@connectrpc/connect-query";
import { getSource } from "@gen/source/v1/source-SourceService_connectquery";
import type { RefreshRun } from "@gen/refresh/v1/refresh_pb";
import type { WorkspaceInfo } from "../app/workspace";

const states: Record<string, string> = {
  failed: "失败",
  succeeded: "已完成",
  partial: "部分完成",
  running: "正在更新",
  interrupted: "已中断",
};
const phases: Record<string, string> = {
  sync: "同步原稿",
  compile: "编译知识",
  publish: "发布 Wiki",
};

export function runState(run: RefreshRun) {
  if (run.unchanged) return "无变化";
  if (run.state === "running" && run.phase === "queued") return "已排队";
  if (run.state === "running" && phases[run.phase])
    return "正在" + phases[run.phase];
  return states[run.state] ?? run.state;
}

// A stored ID is not a grant. Read each current name through the source
// service only when the user expands a row, respecting current permissions.
function SourceName({ id, number }: { id: string; number: number }) {
  const { data, error } = useQuery(
    getSource,
    { id },
    { retry: false, gcTime: 0 },
  );
  return <span>{(!error && data?.name) || "来源 " + number}</span>;
}

export function RunProgress({
  run,
  info,
}: {
  run: RefreshRun;
  info: WorkspaceInfo;
}) {
  const [open, setOpen] = useState(false);
  const done = run.sources.filter((s) => s.state !== "running").length;
  if (!run.sources.length) return null;
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>
        外部来源 · 已处理 {done}/{run.sources.length}
      </summary>
      {open &&
        run.sources.map((source, index) => (
          <div className="bar" key={source.sourceId}>
            {info.can(getSource) && source.sourceId ? (
              <SourceName id={source.sourceId} number={index + 1} />
            ) : (
              <span>来源 {index + 1}</span>
            )}
            <span className="muted">
              {states[source.state] ?? source.state}
            </span>
          </div>
        ))}
    </details>
  );
}
