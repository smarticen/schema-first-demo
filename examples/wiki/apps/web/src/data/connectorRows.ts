import type { ConnectorItem, Source } from "@client/source/v1/source_pb";

// Provider revisions are opaque and can be shared by many documents. Only
// the local source cursor identifies the original accepted by this space.
export function connectorRows(
  parent: string,
  sources: Source[],
  items: ConnectorItem[],
) {
  const children = new Map(
    sources.filter((s) => s.config["@parent"] === parent).map((s) => [s.id, s]),
  );
  return items.flatMap((item) => {
    const child = children.get(item.sourceId);
    if (item.state !== "active" || !child) return [];
    return [
      {
        id: child.id,
        ref: child.syncCursor ? child.id + "@" + child.syncCursor : "",
        title: child.name,
        label: [item.container, item.externalId].filter(Boolean).join(" · "),
      },
    ];
  });
}
