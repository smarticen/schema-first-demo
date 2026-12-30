import assert from "node:assert/strict";
import test from "node:test";
import { Code, ConnectError } from "@connectrpc/connect";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import {
  activeRead,
  retryInitialWorkspace,
  reviewRole,
  visibleData,
  workspaceKey,
} from "../src/data/queryAccess";

function snapshotChanged(code = Code.InvalidArgument) {
  return new ConnectError("a localized message", code, {
    "X-Error-Reason": "WORKSPACE_SNAPSHOT_CHANGED",
  });
}

test("a stale first read reloads membership and discards the entire earlier snapshot", async () => {
  const client = new QueryClient();
  const key = [...workspaceKey("user", "a"), "ask"];
  let reads = 0;
  try {
    const data = await client.fetchQuery({
      queryKey: key,
      retry: retryInitialWorkspace(client, key),
      retryDelay: 0,
      queryFn: async () => {
        const role = ++reads === 1 ? "owner" : "viewer";
        const sources = role === "owner" ? ["withdrawn"] : [];
        if (reads === 1) throw snapshotChanged();
        assert.equal(client.getQueryData(key), undefined);
        return { role, sources };
      },
    });
    assert.equal(reads, 2);
    assert.deepEqual(data, { role: "viewer", sources: [] });
    assert.equal(client.getQueryData(key), data);
    await assert.rejects(
      client.fetchQuery({
        queryKey: key,
        retry: retryInitialWorkspace(client, key),
        retryDelay: 0,
        queryFn: async () => {
          reads++;
          throw snapshotChanged();
        },
      }),
    );
    assert.equal(reads, 3);
  } finally {
    client.clear();
  }
});

test("only the first snapshot mismatch can retry and a failed retry exposes no data", async () => {
  const client = new QueryClient();
  try {
    for (const errors of [
      [snapshotChanged(), snapshotChanged()],
      [snapshotChanged(), new ConnectError("revoked", Code.PermissionDenied)],
      [snapshotChanged(Code.PermissionDenied)],
      [snapshotChanged(Code.Unauthenticated)],
      [snapshotChanged(Code.NotFound)],
      [snapshotChanged(Code.Unavailable)],
      [new ConnectError("资料或发布已变化，请重新查询", Code.InvalidArgument)],
    ]) {
      const key = [...workspaceKey("user", "a"), "ask"];
      let reads = 0;
      await assert.rejects(
        client.fetchQuery({
          queryKey: key,
          retry: retryInitialWorkspace(client, key),
          retryDelay: 0,
          queryFn: async () => {
            throw errors[reads++];
          },
        }),
        (error) => error === errors.at(-1),
      );
      assert.equal(reads, errors.length);
      assert.equal(client.getQueryData(key), undefined);
    }
  } finally {
    client.clear();
  }
});

test("a denied refetch keeps TanStack's previous value out of every visible projection", async () => {
  const client = new QueryClient();
  const old = { title: "previously visible" };
  let denied: Code | undefined;
  const observer = new QueryObserver(client, {
    ...activeRead,
    queryKey: ["current-space", "private-result"],
    queryFn: async () => {
      if (denied) throw new ConnectError("unavailable", denied);
      return old;
    },
  });
  try {
    const initial = await observer.refetch();
    assert.equal(visibleData(initial), old);
    assert.equal(visibleData(initial, false), undefined);
    assert.equal(
      visibleData({ ...initial, isPlaceholderData: true }),
      undefined,
    );
    for (denied of [Code.PermissionDenied, Code.NotFound, Code.Unavailable]) {
      const result = await observer.refetch();
      assert.equal(result.isRefetchError, true);
      assert.equal(result.data, old);
      assert.equal(visibleData(result), undefined);
    }
    denied = undefined;
    assert.equal(visibleData(await observer.refetch()), old);
  } finally {
    observer.destroy();
    client.clear();
  }
});

test("a role review projects only the selected membership and distinguishes offline failure from removal", async () => {
  const read = async () => ({
    spaces: [
      { id: "a", role: "owner" },
      { id: "b", role: "viewer" },
    ],
  });
  assert.equal(await reviewRole("b", read), "viewer");
  assert.equal(await reviewRole("removed", read), null);
  assert.equal(await reviewRole("a", async () => ({ spaces: [] })), null);
  assert.equal(
    await reviewRole("", async () => {
      throw new Error("must skip invalid scope");
    }),
    null,
  );
  assert.equal(
    await reviewRole("a", async () => ({ spaces: [{ id: "a", role: "" }] })),
    null,
  );
  for (const code of [
    Code.NotFound,
    Code.PermissionDenied,
    Code.Unauthenticated,
  ]) {
    assert.equal(
      await reviewRole("a", async () => {
        throw new ConnectError("removed", code);
      }),
      null,
    );
  }
  await assert.rejects(
    reviewRole("a", async () => {
      throw new ConnectError("offline", Code.Unavailable);
    }),
    /offline/,
  );
});

test("a successful late response from A cannot populate a new visit to A", async () => {
  const client = new QueryClient();
  const first = workspaceKey("user", "A");
  const next = workspaceKey("user", "B");
  const back = workspaceKey("user", "A");
  try {
    let complete!: (value: string) => void;
    const delayed = client.fetchQuery({
      queryKey: [...first, "library"],
      queryFn: () =>
        new Promise<string>((resolve) => {
          complete = resolve;
        }),
    });
    await client.fetchQuery({
      queryKey: [...next, "library"],
      queryFn: async () => "B",
    });
    await client.fetchQuery({
      queryKey: [...back, "library"],
      queryFn: async () => "new A",
    });
    complete("stale A");
    assert.equal(await delayed, "stale A");
    assert.equal(client.getQueryData([...back, "library"]), "new A");
    assert.equal(client.getQueryData([...next, "library"]), "B");
    await client.invalidateQueries({ queryKey: ["workspace", "user", "A"] });
    assert.equal(
      client.getQueryState([...back, "library"])?.isInvalidated,
      true,
    );
    assert.equal(
      client.getQueryState([...next, "library"])?.isInvalidated,
      false,
    );
  } finally {
    client.clear();
  }
});
