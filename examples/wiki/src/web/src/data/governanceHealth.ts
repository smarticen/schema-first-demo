import type { LibraryItem } from "@gen/wiki/v1/wiki_pb";
import type { WorkspaceInfo } from "../app/workspace";
import { choiceTitles } from "./questionTitle";

export const findingKinds = {
  conflict: ["来源冲突", "对照分歧双方的原文，在来源中修订后重新同步。"],
  source_sync_failed: ["同步失败", "检查来源内容、连接权限和同步范围后重试。"],
  parse_error: [
    "解析异常",
    "核对原始文件格式、内容和结构化声明，修正后重新同步。",
  ],
  stale: ["陈旧页面", "核对原文是否仍然适用。超过时限只提醒复查。"],
  pending_entity: [
    "待确认实体",
    "核对实体和别名，在页面蓝图中维护实体清单，或修正原稿归类。",
  ],
  suggested_value: ["待确认选项", "确认原值后补充字段选项，或修正原稿的属性。"],
  ambiguous_type: ["归类待定", "多个页面类型匹配了这份原稿，请指定归类。"],
  document_error: [
    "原件异常",
    "早期记录没有区分下载与解析失败，请检查该原件后重试。",
  ],
  refresh_error: ["更新受阻", "查看更新记录，核对原稿和当前页面蓝图。"],
  other: ["其他事项", "核对原文与页面蓝图。"],
} as const;
export type FindingKind = keyof typeof findingKinds;
export const findingOrder = Object.keys(findingKinds) as FindingKind[];
export const headline = new Set<FindingKind>([
  "conflict",
  "source_sync_failed",
  "parse_error",
  "stale",
  "pending_entity",
]);
export const concerned = new Set<FindingKind>([
  "source_sync_failed",
  "parse_error",
  "refresh_error",
  "document_error",
]);
export function findingTone(kind: FindingKind) {
  if (kind === "conflict" || concerned.has(kind)) return "danger";
  return kind === "stale" ? "warn" : "accent";
}

export function findingKind(kind: string): FindingKind {
  return Object.hasOwn(findingKinds, kind) ? (kind as FindingKind) : "other";
}

const priority = new Map(findingOrder.map((k, i) => [k, i]));
type HealthData = Pick<
  WorkspaceInfo,
  "sources" | "schemas" | "governance" | "pages"
>;

export function indexFindings(info: HealthData) {
  const sources = new Map(info.sources.map((s) => [s.id, s]));
  const namesById = choiceTitles(
    info.sources.map((s) => ({ key: s.id, label: s.name })),
  );
  const pages = new Map(info.pages.map((p) => [p.pageKey, p]));
  const schemas = new Map(info.schemas.map((s) => [s.id, s]));
  const rows = info.governance.issues.map((issue) => {
    const kind = findingKind(issue.kind);
    const source = sources.get(issue.sourceId);
    const parent = sources.get(source?.config["@parent"] || "");
    const page = pages.get(issue.pageKey);
    const schema = schemas.get(issue.schemaId);
    const bySource = new Map<string, string[]>();
    for (const ref of issue.evidence) {
      const id = ref.split("@", 1)[0]!;
      const refs = bySource.get(id);
      if (refs) refs.push(ref);
      else bySource.set(id, [ref]);
    }
    const documents = Array.from(bySource).flatMap(([id, refs]) => {
      const item = sources.get(id);
      return item
        ? [{ item, refs, label: namesById.get(id) || item.name }]
        : [];
    });
    const names = documents.map((doc) => doc.label);
    const text = [
      findingKinds[kind][0],
      issue.detail,
      source?.name,
      page?.title,
      schema?.title,
      issue.pageKey,
      parent?.name,
      ...names,
    ]
      .join(" ")
      .toLowerCase();
    return { kind, issue, source, parent, page, schema, documents, text };
  });
  return rows.sort(
    (a, b) => (priority.get(a.kind) ?? 0) - (priority.get(b.kind) ?? 0),
  );
}
export type Finding = ReturnType<typeof indexFindings>[number];

// Parse failures can cite a complete revision without an anchor. For
// conflicts, check all references to each side before offering its editor.
export function findingOriginal(
  originals: ReadonlyMap<string, LibraryItem>,
  space: string,
  source: Finding["source"],
  refs: readonly string[],
) {
  if (
    source?.sourceType !== "library" ||
    source.spaceId !== space ||
    !source.syncCursor ||
    !refs.length
  )
    return;
  const key = source.id + "@" + source.syncCursor;
  if (
    refs.every(
      (ref) =>
        ref === key ||
        (ref.startsWith(key + "#") && ref.length > key.length + 1),
    )
  )
    return originals.get(key);
}

export function filterFindings<T extends Pick<Finding, "kind" | "text">>(
  rows: readonly T[],
  filter: FindingKind | "all",
  search: string,
) {
  const needle = search.trim().toLowerCase();
  const matches = rows.filter((row) => row.text.includes(needle));
  const counts = new Map<FindingKind, number>();
  for (const row of matches)
    counts.set(row.kind, (counts.get(row.kind) ?? 0) + 1);
  return {
    counts,
    total: matches.length,
    results:
      filter === "all" ? matches : matches.filter((row) => row.kind === filter),
  };
}
