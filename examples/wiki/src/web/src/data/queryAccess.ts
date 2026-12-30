import { Code, ConnectError } from "@connectrpc/connect";

// Keep privileged results only for the mounted view. A background failure
// leaves the last successful data in TanStack Query, even after a denial.
export const activeRead = {
  gcTime: 0,
  retry: false,
  refetchOnWindowFocus: "always",
  refetchOnReconnect: "always",
  refetchInterval: 30_000,
} as const;

// A → B → A is a new visit, even before the query cache has evicted A.
// Keep the first three components stable for explicit space invalidations.
export function workspaceKey(email: string, id: string) {
  return ["workspace", email, id, crypto.randomUUID()] as const;
}

export function visibleData<T>(
  result: {
    data: T | undefined;
    isSuccess: boolean;
    isPlaceholderData: boolean;
  },
  matches = true,
) {
  return matches && result.isSuccess && !result.isPlaceholderData
    ? result.data
    : undefined;
}

export function lostAccess(error: unknown) {
  return (
    !!error &&
    [Code.PermissionDenied, Code.Unauthenticated, Code.NotFound].includes(
      ConnectError.from(error).code,
    )
  );
}

// The home response has one role for the signed-in user in each space.
// Retain just the current one and discard all unrelated summaries.
export async function reviewRole(
  id: string,
  read: () => Promise<{ spaces: { id: string; role: string }[] }>,
) {
  if (!id) return null;
  try {
    const { spaces } = await read();
    return spaces.find((space) => space.id === id)?.role || null;
  } catch (error) {
    if (lostAccess(error)) return null;
    throw error;
  }
}
