import type {
  DescMessage,
  DescMethodUnary,
  MessageInitShape,
} from "@bufbuild/protobuf";
import {
  callUnaryMethod,
  createConnectQueryKey,
  useTransport,
} from "@connectrpc/connect-query";
import { useQueries } from "@tanstack/react-query";
import { Code, ConnectError } from "@connectrpc/connect";
import type { QueryClient, QueryKey } from "@tanstack/react-query";
import {
  activeReadOptions,
  errorReason,
  isAccessLostError,
  visibleQueryData,
} from "@client/sdk";

// Keep privileged results only for the mounted view. A background failure
// leaves the last successful data in TanStack Query, even after a denial.
export const pollingRead = {
  gcTime: activeReadOptions.gcTime,
  retry: activeReadOptions.retry,
  refetchInterval: 30_000,
} as const;
export const activeRead = { ...activeReadOptions, ...pollingRead };

// A → B → A is a new visit, even before the query cache has evicted A.
// Keep the first three components stable for explicit space invalidations.
export function workspaceKey(email: string, id: string) {
  return ["workspace", email, id, crypto.randomUUID()] as const;
}

// Retry the entire initial read, including the account and roster checks.
// Never retry a background refetch while a previous snapshot is cached.
export function retryInitialWorkspace(client: QueryClient, key: QueryKey) {
  return (failures: number, error: unknown) =>
    failures === 0 &&
    error instanceof ConnectError &&
    error.code === Code.InvalidArgument &&
    errorReason(error) === "WORKSPACE_SNAPSHOT_CHANGED" &&
    client.getQueryData(key) === undefined;
}

export const visibleData = visibleQueryData;
export const lostAccess = isAccessLostError;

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

// Lookups share Connect-Query's transport-aware keys. Only the signal
// crosses between the React Query and Connect Query core versions.
export function useLookups<I extends DescMessage, O extends DescMessage>(
  schema: DescMethodUnary<I, O>,
  inputs: MessageInitShape<I>[],
  options: {
    enabled?: boolean;
    refetchInterval?: number;
    refetchOnWindowFocus?: "always";
  } = {},
) {
  const transport = useTransport();
  return useQueries({
    queries: inputs.map((input) => ({
      queryKey: createConnectQueryKey({
        schema,
        input,
        transport,
        cardinality: "finite",
      }),
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        callUnaryMethod(transport, schema, input, { signal }),
      gcTime: 0,
      retry: false,
      ...options,
    })),
  });
}
