import assert from "node:assert/strict";
import test from "node:test";
import { Code, ConnectError } from "@connectrpc/connect";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import {
  activeRead,
  reviewRole,
  visibleData,
  workspaceKey,
} from "../src/data/queryAccess";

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
