import { catalog } from "@client/wiki/rules";
import type { SpaceGraphResponse } from "@client/wiki/v1/wiki_pb";

export const graphHighlights = new Map(
  Object.entries(catalog.highlights).map(([id, label]) => [label, id]),
);

type Selection = {
  focus: string;
  hidden: readonly string[];
  query: string;
  hops: number;
  more: number;
  highlight: string;
};

export function graphRequest(spaceId: string, opts: Selection) {
  return {
    spaceId,
    centerId: opts.focus,
    query: opts.query.trim(),
    hiddenTypes: [...opts.hidden].sort(),
    hops: opts.focus ? opts.hops : 0,
    limit: Math.min(300, (opts.focus ? 30 : 120) + opts.more),
    highlight: graphHighlights.get(opts.highlight) ?? "",
  };
}

// Connectivity, hidden intermediates, degree and ranking are computed in
// the same read transaction. A client cannot infer them from a cut window.
export function graphView(data?: SpaceGraphResponse) {
  const pages = (data?.nodes ?? []).map(
    ({ id, title, schemaId, pageKey, highlighted }) => ({
      id,
      title,
      typeId: schemaId || "sources",
      pageKey,
      highlighted,
    }),
  );
  const keys = new Map(pages.map((page) => [page.pageKey, page.id]));
  const edges: [string, string, string][] = [];
  for (const edge of data?.edges ?? []) {
    const from = keys.get(edge.fromPageKey);
    const to = keys.get(edge.toPageKey);
    if (from && to && from !== to) edges.push([from, to, edge.relation]);
  }
  return {
    pages,
    edges,
    matching: data?.matching ?? 0,
    highlighted: data?.highlighted ?? 0,
  };
}
