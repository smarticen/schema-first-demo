import { pollingRead, visibleData, useLookups } from "./queryAccess";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import { browseDirectory } from "@client/wiki/v1/wiki-WikiService_connectquery";

// A stored favorite, a citation and a recently read page are identifiers,
// never evidence that the page is still readable in the active space.
export function keyBatches(keys: readonly string[]) {
  const ordered = [...new Set(keys.filter(Boolean))].sort();
  const batches: string[][] = [];
  for (let first = 0; first < ordered.length; first += 100)
    batches.push(ordered.slice(first, first + 100));
  return batches;
}

export function usePageTitleLookup(
  spaceId: string,
  keys: readonly string[],
  { poll = true } = {},
) {
  const batches = keyBatches(keys);
  const results = useLookups(
    browseDirectory,
    batches.map((pageKeys) => ({ spaceId, pageKeys })),
    poll
      ? { ...pollingRead, enabled: !!spaceId, refetchOnWindowFocus: "always" }
      : { enabled: !!spaceId },
  );
  const pages = new Map<string, PageListing>();
  for (const [index, result] of results.entries()) {
    const data = visibleData(result);
    if (!data) continue;
    const requested = new Set(batches[index]);
    for (const page of data.items)
      if (!page.archived && requested.has(page.pageKey))
        pages.set(page.pageKey, page);
  }
  return {
    pages,
    pending: results.some((result) => result.isPending),
    failed: results.some((result) => result.isError),
    refetch: () => results.forEach((result) => void result.refetch()),
  };
}

export function usePageTitles(spaceId: string, keys: readonly string[]) {
  return usePageTitleLookup(spaceId, keys).pages;
}

export function inKeyOrder<T>(
  keys: readonly string[],
  current: ReadonlyMap<string, T>,
) {
  return [...new Set(keys)].flatMap((key) => {
    const value = current.get(key);
    return value ? [value] : [];
  });
}
