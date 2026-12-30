import { useEffect } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { callUnaryMethod } from "@connectrpc/connect-query";
import { listRefreshRuns } from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import { can } from "@gen/sdk";
import { transport, load } from "../data/api";
import { visibleData, type workspaceKey } from "../data/queryAccess";

type WorkspaceData = Awaited<ReturnType<typeof load>>;

// Poll the compact history. When the run settles, refresh the dependent
// directory, schema, governance panel and open page in this space once.
export function useRunProgress(
  data: WorkspaceData | undefined,
  visit: ReturnType<typeof workspaceKey>,
  viewing: boolean,
) {
  const [, email, id] = visit;
  const cache = useQueryClient();
  const initial = data?.runs;
  const first = initial?.[0];
  const live = first?.state === "running";
  const watching =
    !!data?.id &&
    data.id === id &&
    can(listRefreshRuns, data.principal, id) &&
    (live || viewing);
  const tracker = useQuery({
    queryKey: ["run-progress", ...visit, first?.id, first?.state, watching],
    queryFn: ({ signal }) =>
      callUnaryMethod(
        transport,
        listRefreshRuns,
        { spaceId: id },
        { signal },
      ).then((response) => response.runs),
    enabled: watching,
    initialData: initial,
    refetchInterval: live ? 1800 : 20000,
    retry: false,
    gcTime: 0,
  });
  const observed = visibleData(tracker);
  const current = observed?.[0];
  useEffect(() => {
    if (
      !watching ||
      !current ||
      (current.id === first?.id && current.state === first?.state)
    )
      return;
    void cache.invalidateQueries({ queryKey: ["workspace", email, id] });
  }, [
    watching,
    current?.id,
    current?.state,
    first?.id,
    first?.state,
    cache,
    email,
    id,
  ]);
  return {
    runs: watching ? (observed ?? []) : initial,
    error: watching ? tracker.error : undefined,
    reload: () => {
      if (watching) void tracker.refetch();
    },
  };
}
