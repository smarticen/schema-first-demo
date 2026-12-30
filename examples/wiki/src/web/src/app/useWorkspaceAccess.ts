import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { callUnaryMethod } from "@connectrpc/connect-query";
import type { Account } from "@gen/space/v1/space_pb";
import { can } from "@gen/sdk";
import { mySpaces } from "@gen/space/v1/space-SpaceService_connectquery";
import { listLibrary } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { load, transport } from "../data/api";
import {
  activeRead,
  lostAccess,
  retryInitialWorkspace,
  reviewRole,
  workspaceKey,
} from "../data/queryAccess";

// The full snapshot already includes these values. Recheck them on focus,
// reconnect or timer without polling the roster, schemas or document bodies.
const monitor = {
  ...activeRead,
  staleTime: activeRead.refetchInterval,
  refetchOnMount: false,
};

export function useWorkspaceAccess(user: Account, id: string, section: string) {
  const [visit] = useState(() => workspaceKey(user.email, id));
  const requested = useRef(0);
  const client = useQueryClient();
  const key = [...visit, section];
  const workspace = useQuery({
    queryKey: key,
    queryFn: async ({ signal }) => ({
      // Number requests at dispatch. Finishing after a revocation does
      // not make a request started before that revocation authoritative.
      revision: ++requested.current,
      value: await load(user, id, signal, section),
    }),
    refetchOnWindowFocus: section !== "library",
    refetchOnReconnect: section !== "library",
    gcTime: 0,
    retry: retryInitialWorkspace(client, key),
  });
  const snapshot = workspace.data?.value;
  const revision = workspace.data?.revision;
  const member = !!snapshot?.id;
  const library =
    member && section === "library" && can(listLibrary, snapshot.principal, id);
  const role = useQuery({
    ...monitor,
    queryKey: ["current-space-role", ...visit, revision],
    queryFn: ({ signal }) =>
      reviewRole(id, () =>
        callUnaryMethod(transport, mySpaces, {}, { signal }),
      ),
    enabled: member,
    initialData: snapshot?.role ?? null,
  });
  const inventory = useQuery({
    ...monitor,
    queryKey: ["library-inventory", ...visit, revision],
    queryFn: async ({ signal }) =>
      (
        await callUnaryMethod(
          transport,
          listLibrary,
          { spaceId: id },
          { signal },
        )
      ).items,
    enabled: library,
    initialData: library ? snapshot.libraryDocs : undefined,
  });
  const changed = member && role.data !== snapshot.role;
  const principal =
    library && role.data
      ? { ...snapshot.principal, roles: [user.role, role.data] }
      : undefined;
  // Keep an editor mounted through a downgrade to reader. Its socket
  // checks the personal grant, not just the role, before replaying edits.
  const readable = principal && can(listLibrary, principal, id);
  const review =
    (changed && !readable) || (library && lostAccess(inventory.error));
  const denied = review || lostAccess(workspace.error);

  // After a denial even a later transient error or a matching role cannot
  // revive the old screen. Only another successful full load releases it.
  const [retired, hide] = useState(0);
  useEffect(() => {
    if (denied) hide(requested.current);
  }, [denied]);
  const { refetch } = workspace;
  useEffect(() => {
    if (review) void refetch();
  }, [review, refetch]);
  const blocked = denied || (!!revision && revision <= retired);
  const projected =
    library && readable && role.data
      ? {
          ...snapshot,
          principal,
          role: role.data,
          libraryDocs: inventory.data ?? snapshot.libraryDocs,
        }
      : snapshot;
  return {
    data: blocked ? undefined : projected,
    changed,
    blocked,
    retired,
    visit,
    refetch,
    refreshInventory: inventory.refetch,
    error: workspace.error ?? (library ? inventory.error : null),
    isFetching: workspace.isFetching,
    fetchingLibrary: workspace.isFetching || inventory.isFetching,
  };
}
