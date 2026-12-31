import { groupByKey } from "./groupBy";
import type { LibraryItem } from "@client/wiki/v1/wiki_pb";
import type { WorkspaceInfo } from "../app/workspace";
import { choiceTitles } from "./questionTitle";

import { findings, findingOrder, type FindingKind } from "@client/wiki/rules";

export function findingKind(kind: string): FindingKind {
  return Object.hasOwn(findings, kind) ? (kind as FindingKind) : "other";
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
    const bySource = groupByKey(issue.evidence, (ref) => ref.split("@", 1)[0]!);
    const documents = Array.from(bySource).flatMap(([id, refs]) => {
      const item = sources.get(id);
      return item
        ? [{ item, refs, label: namesById.get(id) || item.name }]
        : [];
    });
    const names = documents.map((doc) => doc.label);
    const text = [
      findings[kind].label,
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
