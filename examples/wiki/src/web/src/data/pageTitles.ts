import {
  callUnaryMethod,
  createConnectQueryKey,
  useTransport,
} from "@connectrpc/connect-query";
import { useQueries } from "@tanstack/react-query";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import { browseDirectory } from "@gen/wiki/v1/wiki-WikiService_connectquery";

// A stored favorite, a citation and a recently read page are identifiers,
// never evidence that the page is still readable in the active space.
export function keyBatches(keys: readonly string[]) {
  const ordered = [...new Set(keys.filter(Boolean))].sort();
  const batches: string[][] = [];
  for (let first = 0; first < ordered.length; first += 100)
    batches.push(ordered.slice(first, first + 100));
  return batches;
}

export function usePageTitleLookup(spaceId: string, keys: readonly string[]) {
  const transport = useTransport();
  const batches = keyBatches(keys);
  const results = useQueries({
    queries: batches.map((pageKeys) => {
      const input = { spaceId, pageKeys };
      return {
        queryKey: createConnectQueryKey({
          schema: browseDirectory,
          input,
          transport,
          cardinality: "finite",
        }),
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          callUnaryMethod(transport, browseDirectory, input, { signal }),
        enabled: !!spaceId,
        gcTime: 0,
        retry: false,
        refetchInterval: 30_000,
        refetchOnWindowFocus: "always" as const,
      };
    }),
  });
  const pages = new Map<string, PageListing>();
  for (const [index, result] of results.entries()) {
    if (!result.isSuccess || result.isPlaceholderData) continue;
    const requested = new Set(batches[index]);
    for (const page of result.data.items)
      if (!page.archived && requested.has(page.pageKey))
        pages.set(page.pageKey, page);
  }
  return {
    pages,
    pending: results.some((result) => result.isPending),
    failed: results.some((result) => result.isError),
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
