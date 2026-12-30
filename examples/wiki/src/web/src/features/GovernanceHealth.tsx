import { useMemo, useState } from "react";
import { CheckCircle2, ChevronRight, FileSearch, Search } from "lucide-react";
import {
  classifyDocument,
  updateSource,
} from "@gen/source/v1/source-SourceService_connectquery";
import { readRawSource } from "@gen/retrieval/v1/retrieval-RetrievalService_connectquery";
import { triggerRefresh } from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import type { WorkspaceProps } from "../app/workspace";
import {
  filterFindings,
  findingKinds,
  findingOriginal,
  findingOrder,
  indexFindings,
  type Finding,
  type FindingKind,
} from "../data/governanceHealth";
import { pendingSummary } from "./Blueprints";
import { editableOriginals, OriginalLink } from "./OriginalLink";
import { historicalDetail } from "../data/problemText";

type Filter = "all" | FindingKind;
const pageSize = 20;
const headline = new Set<FindingKind>([
  "conflict",
  "source_sync_failed",
  "parse_error",
  "stale",
  "pending_entity",
]);
const concerned = new Set<FindingKind>([
  "source_sync_failed",
  "parse_error",
  "refresh_error",
  "document_error",
]);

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
  const [label, hint] = findingKinds[kind];
  const canRead = info.can(readRawSource);
  const revise =
    source &&
    !parent &&
    source.sourceType === "markdown" &&
    info.can(updateSource);
  const classify =
    source?.syncCursor &&
    info.can(classifyDocument) &&
    (kind === "ambiguous_type" ||
      kind === "pending_entity" ||
      kind === "suggested_value");
  const docs = issue.evidence.length
    ? [...new Set(issue.evidence)]
    : classify && source
      ? [source.id + "@" + source.syncCursor]
      : [];
  const target = concerned.has(kind) && parent ? parent : source;
  const tone =
    kind === "conflict" || concerned.has(kind)
      ? "danger"
      : kind === "stale"
        ? "warn"
        : "accent";
  return (
    <article className="health-item">
      <div className={"health-tag " + tone}>{label}</div>
      <div className="health-body">
        <strong>{historicalDetail(issue.detail)}</strong>
        <p>{hint}</p>
        <div className="row">
          {issue.pageKey && (
            <button
              className="text-link"
              onClick={() => go("WikiPage", issue.pageKey)}
            >
              {page?.title || "打开页面"}
            </button>
          )}
          {canRead && docs.length > 0 && (
            <button
              className="plain-action"
              onClick={() => open({ kind: "来源", docs })}
            >
              <FileSearch size={15} />
              {docs.length > 1 ? "核对 " + docs.length + " 处原文" : "查看原文"}
            </button>
          )}
          {canRead && kind !== "conflict" && (
            <OriginalLink
              doc={findingOriginal(originals, info.id, source, issue.evidence)}
              spaceId={info.id}
            />
          )}
          {target && kind !== "conflict" && (
            <button
              className="plain-action"
              onClick={() => go("Source", target.id)}
            >
              {parent && target === parent ? "查看连接" : "定位来源"} ·{" "}
              {target.name}
            </button>
          )}
          {classify && source && (
            <button
              className="plain-action"
              onClick={() => open({ kind: "原稿归类", item: source })}
            >
              调整归类
            </button>
          )}
          {revise && source && kind !== "conflict" && (
            <button
              className="plain-action"
              onClick={() => edit("Source", source.id)}
            >
              修订原稿
            </button>
          )}
          {schema && (
            <button
              className="plain-action"
              onClick={() => go("blueprints", schema.id)}
            >
              页面蓝图 · {schema.title}
            </button>
          )}
        </div>
        {kind === "conflict" && documents.length > 0 && (
          <details>
            <summary>定位原稿 · {documents.length}</summary>
            {documents.map(({ item, label, refs }) => (
              <div className="row" key={item.id}>
                <button
                  className="plain-action"
                  onClick={() => go("Source", item.id)}
                >
                  {label}
                </button>
                {canRead && (
                  <OriginalLink
                    doc={findingOriginal(originals, info.id, item, refs)}
                    spaceId={info.id}
                  />
                )}
                {info.can(updateSource) &&
                  item.sourceType === "markdown" &&
                  !item.config["@parent"] && (
                    <button
                      className="text-link"
                      onClick={() => edit("Source", item.id)}
                    >
                      修订原稿
                    </button>
                  )}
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
  const { pending } = info.governance;
  const [filter, select] = useState<Filter>("all");
  const [query, search] = useState("");
  const [limit, show] = useState(pageSize);
  const originals = useMemo(() => editableOriginals(info), [info]);
  const rows = useMemo(() => indexFindings(info), [info]);
  const { counts, total, results } = useMemo(
    () => filterFindings(rows, filter, query),
    [rows, filter, query],
  );
  function change(kind: Filter) {
    select(kind);
    show(pageSize);
  }
  return (
    <>
      <div className="bar">
        <h2>需要处理的事项 · {rows.length}</h2>
        {info.can(triggerRefresh) && (
          <button className="plain-action" onClick={() => go("refresh")}>
            {pending.length ? pendingSummary(pending) : "查看更新记录"}
            <ChevronRight size={15} />
          </button>
        )}
      </div>
      <div className="health-tools">
        <div
          className="health-filters"
          role="group"
          aria-label="按治理事项筛选"
        >
          <button aria-pressed={filter === "all"} onClick={() => change("all")}>
            全部 <span>{total}</span>
          </button>
          {findingOrder
            .filter((k) => headline.has(k) || counts.has(k) || filter === k)
            .map((k) => (
              <button
                key={k}
                aria-pressed={filter === k}
                onClick={() => change(k)}
              >
                {findingKinds[k][0]} <span>{counts.get(k) ?? 0}</span>
              </button>
            ))}
        </div>
        <label className="shelf-find">
          <Search size={15} />
          <input
            aria-label="查找治理事项"
            type="search"
            placeholder="查找页面、原稿或问题"
            value={query}
            onChange={(e) => {
              search(e.target.value);
              show(pageSize);
            }}
          />
        </label>
      </div>
      {!rows.length ? (
        <div className="health-empty" role="status">
          <CheckCircle2 size={18} />
          当前没有已记录的治理问题。
        </div>
      ) : !results.length ? (
        <div className="health-empty" role="status">
          没有符合条件的事项。
          <button
            className="text-link"
            onClick={() => {
              search("");
              change("all");
            }}
          >
            清除筛选
          </button>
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
          {results.length > limit && (
            <button
              className="plain-action"
              onClick={() => show(limit + pageSize)}
            >
              显示更多 · 还剩 {results.length - limit} 项
            </button>
          )}
        </section>
      )}
    </>
  );
}
