import type { PageListing } from "@client/wiki/v1/wiki_pb";

type Link = Pick<PageListing, "schemaId" | "topicId" | "archived" | "pageKey">;

// A user-entered title or alias is still a title, even if it matches one
// recent page. Only a topic ID or an exact known address can drive a picker.
export function linkedTopic(
  ref: string,
  target: string,
  recent: readonly Link[],
) {
  if (!ref) return "";
  const exact = recent.find((page) => page.topicId === ref);
  if (exact)
    return !exact.archived && exact.schemaId === target ? exact.topicId : "";
  if (/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(ref)) return ref;
  return (
    recent.find(
      (page) =>
        page.pageKey === ref && !page.archived && page.schemaId === target,
    )?.topicId || ""
  );
}

export function completeChoices(
  target: string,
  count: number,
  recent: readonly Link[],
) {
  if (count < 1 || count > 6 || count !== recent.length) return false;
  if (
    recent.some(
      (page) => page.schemaId !== target || !page.topicId || page.archived,
    )
  )
    return false;
  return new Set(recent.map((page) => page.topicId)).size === count;
}
