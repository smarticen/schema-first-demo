import { findings, findingOrder, type FindingKind } from "@client/wiki/rules";
import { guarded, ui } from "@client/pages/actions";
import { useMemo, useState } from "react";
import { CheckCircle2, ChevronRight, FileSearch } from "lucide-react";
import { updateSource } from "@client/source/v1/source-SourceService_connectquery";
import { readRawSource } from "@client/retrieval/v1/retrieval-RetrievalService_connectquery";
import { triggerRefresh } from "@client/refresh/v1/refresh-RefreshService_connectquery";
import type { WorkspaceProps } from "../app/workspace";
import {
  filterFindings,
  findingOriginal,
  indexFindings,
  type Finding,
} from "../data/governanceHealth";
import { shelfFind } from "./Home";
import { pendingSummary } from "./Blueprints";
import { editableOriginals, OriginalLink } from "./OriginalLink";
import { historicalDetail } from "../data/problemText";

type Filter = "all" | FindingKind;
const pageSize = 20;

function FindingRow({
  row,
  actions,
  originals,
}: {
  row: Finding;
  actions: WorkspaceProps;
  originals: ReturnType<typeof editableOriginals>;
}) {
  const { info, edit, open, go } = actions;
  const { issue, kind, source, parent, schema, page, documents } = row;
  const { label, hint, tone } = findings[kind];
  const canRead = info.can(readRawSource);
  const conflict = kind === "conflict";
  const classify =
    source?.syncCursor &&
    ["ambiguous_type", "pending_entity", "suggested_value"].includes(kind) &&
    guarded.classify(info, () => open({ kind: "原稿归类", item: source }), {
      label: "调整归类",
    });
  function original(item: Finding["source"], refs: string[]) {
    if (!canRead) return null;
    return (
      <OriginalLink
        doc={findingOriginal(originals, info.id, item, refs)}
        spaceId={info.id}
      />
    );
  }
  function revise(item: Finding["source"]) {
    if (item?.sourceType !== "markdown" || !info.can(updateSource)) return null;
    if (conflict ? item.config["@parent"] : parent) return null;
    const button = conflict ? ui.link : ui.plain;
    return button("修订原稿", () => edit("Source", item.id));
  }
  const docs = issue.evidence.length
    ? [...new Set(issue.evidence)]
    : classify && source
      ? [source.id + "@" + source.syncCursor]
      : [];
  const target = findings[kind].parent && parent ? parent : source;
  const targetLabel = target === parent ? "查看连接" : "定位来源";
  return (
    <article className="health-item">
      <div className={"health-tag " + tone}>{label}</div>
      <div className="health-body">
        <strong>{historicalDetail(issue.detail)}</strong>
        <p>{hint}</p>
        <div className="row">
          {issue.pageKey &&
            ui.link(page?.title || "打开页面", () =>
              go("WikiPage", issue.pageKey),
            )}
          {canRead &&
            docs.length > 0 &&
            ui.plain(
              docs.length > 1 ? "核对 " + docs.length + " 处原文" : "查看原文",
              () => open({ kind: "来源", docs }),
              { icon: FileSearch },
            )}
          {!conflict && original(source, issue.evidence)}
          {target &&
            !conflict &&
            ui.plain(`${targetLabel} · ${target.name}`, () =>
              go("Source", target.id),
            )}
          {classify}
          {!conflict && revise(source)}
          {schema &&
            ui.plain(`页面蓝图 · ${schema.title}`, () =>
              go("blueprints", schema.id),
            )}
        </div>
        {conflict && documents.length > 0 && (
          <details>
            <summary>定位原稿 · {documents.length}</summary>
            {documents.map(({ item, label, refs }) => (
              <div className="row" key={item.id}>
                {ui.plain(label, () => go("Source", item.id))}
                {original(item, refs)}
                {revise(item)}
              </div>
            ))}
          </details>
        )}
      </div>
    </article>
  );
}

export default function GovernanceHealth(props: WorkspaceProps) {
  const { info, go } = props;
  const { governance, sources, schemas, pages } = info;
  const { pending } = governance;
  const [filter, select] = useState<Filter>("all");
  const [query, search] = useState("");
  const [limit, show] = useState(pageSize);
  const originals = useMemo(() => editableOriginals(info), [info]);
  const rows = useMemo(
    () => indexFindings({ governance, sources, schemas, pages }),
    [governance, sources, schemas, pages],
  );
  const { counts, total, results } = useMemo(
    () => filterFindings(rows, filter, query),
    [rows, filter, query],
  );
  function change(kind: Filter, text = query) {
    select(kind);
    search(text);
    show(pageSize);
  }
  function filterButton(kind: Filter, label: string, count = 0) {
    return (
      <button
        key={kind}
        aria-pressed={kind === filter}
        onClick={() => change(kind)}
      >
        {label} <span>{count}</span>
      </button>
    );
  }
  return (
    <>
      <div className="bar">
        <h2>需要处理的事项 · {rows.length}</h2>
        {info.can(triggerRefresh) &&
          ui.plain(
            <>
              {pending.length ? pendingSummary(pending) : "查看更新记录"}
              <ChevronRight size={15} />
            </>,
            () => go("refresh"),
          )}
      </div>
      <div className="health-tools">
        <div
          className="health-filters"
          role="group"
          aria-label="按治理事项筛选"
        >
          {filterButton("all", "全部", total)}
          {findingOrder
            .filter(
              (k) => findings[k].headline || counts.has(k) || filter === k,
            )
            .map((k) => filterButton(k, findings[k].label, counts.get(k)))}
        </div>
        {shelfFind(
          "查找治理事项",
          query,
          (text) => change(filter, text),
          "search",
          "查找页面、原稿或问题",
        )}
      </div>
      {!rows.length ? (
        <div className="health-empty" role="status">
          <CheckCircle2 size={18} />
          当前没有已记录的治理问题。
        </div>
      ) : !results.length ? (
        <div className="health-empty" role="status">
          没有符合条件的事项。
          {ui.link("清除筛选", () => change("all", ""))}
        </div>
      ) : (
        <section aria-label="治理事项">
          {results.slice(0, limit).map((row, i) => (
            <FindingRow
              key={i}
              row={row}
              actions={props}
              originals={originals}
            />
          ))}
          {results.length > limit &&
            ui.plain(`显示更多 · 还剩 ${results.length - limit} 项`, () =>
              show(limit + pageSize),
            )}
        </section>
      )}
    </>
  );
}
