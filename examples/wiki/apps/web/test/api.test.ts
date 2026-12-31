import {
  createSpace,
  deleteSpace,
  updateSpace,
  currentAccount,
  listDevLetters,
} from "@client/space/v1/space-SpaceService_connectquery";
import { callUnaryMethod } from "@connectrpc/connect-query";
import { create } from "@bufbuild/protobuf";
import { listSources } from "@client/source/v1/source-SourceService_connectquery";
import { listMetaSchemas } from "@client/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import { readers, views } from "@client/views";
import { AccountSchema, SpaceSchema } from "@client/space/v1/space_pb";
import { WikiPageSchema } from "@client/wiki/v1/wiki_pb";
import { validate } from "@client/pages/controls";
import { updateSpaceInput } from "@client/pages/Space";
import { updateWikiPageInput } from "@client/pages/WikiPage";
import {
  listLibrary,
  documentStatus,
  saveLibraryItem,
  updateWikiPage,
} from "@client/wiki/v1/wiki-WikiService_connectquery";
import assert from "node:assert/strict";
import test, { type TestContext } from "node:test";
import { createConnectRouter, Code, ConnectError } from "@connectrpc/connect";
import { createFetchHandler } from "@connectrpc/connect/protocol";
import { can, registerServices, type ServiceHandlers } from "@client/sdk";
import {
  transport,
  api,
  load,
  stamp,
  requireCurrentAccount,
} from "../src/data/api";
import { initial } from "../src/data/collaboration";
import { reviewRole } from "../src/data/queryAccess";
import { createVisit } from "../src/app/useViewDelivery";

// Exercise the real browser transport, generated service bindings and Connect codec.
function serve(t: TestContext, handlers: Partial<ServiceHandlers>) {
  const router = createConnectRouter();
  registerServices(router, handlers);
  t.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    const handler = router.handlers.find((h) => url === "/rpc" + h.requestPath);
    assert.ok(handler, url);
    const request = new Request(new URL(url, "http://localhost"), init);
    assert.equal(request.headers.get("Content-Type"), "application/proto");
    return createFetchHandler(handler)(request);
  });
}

test("page validation checks nested resource rules from the descriptor", async () => {
  const space = create(SpaceSchema, {
    id: "ec7b16b5-cb68-44f4-a711-4b925f927cd5",
    version: 4n,
  });
  await validate(updateSpace.input, updateSpaceInput(space, { name: "书架" }));
  await assert.rejects(
    validate(updateSpace.input, updateSpaceInput(space, { name: "   " })),
    /name/,
  );
  const page = create(WikiPageSchema, { id: space.id, spaceId: space.id });
  await assert.rejects(
    validate(
      updateWikiPage.input,
      updateWikiPageInput(page, { sourceRefs: [""] }),
    ),
    /source_refs/,
  );
});

test("generated update masks preserve cleared fields and full int64 versions", async (t) => {
  const version = 9007199254740993n;
  serve(t, {
    "space.v1.SpaceService": {
      updateSpace({ space, updateMask }) {
        assert.ok(space);
        assert.deepEqual(updateMask?.paths, ["description"]);
        assert.equal(space.description, "");
        assert.equal(space.version, version);
        return { ...space, version: space.version + 1n };
      },
    },
    "wiki.v1.WikiService": {
      updateWikiPage({ wikiPage, updateMask }) {
        assert.ok(wikiPage);
        assert.deepEqual(updateMask?.paths, ["source_refs"]);
        assert.equal(wikiPage.summary, "");
        assert.equal(wikiPage.pageKey, "");
        assert.equal(wikiPage.spaceId, "s");
        assert.equal(wikiPage.version, version);
        assert.deepEqual(wikiPage.sourceRefs, []);
        return wikiPage;
      },
    },
    "metaschema.v1.MetaSchemaService": {
      updateMetaSchema({ metaSchema, updateMask }) {
        assert.ok(metaSchema);
        assert.deepEqual(updateMask?.paths, ["properties", "instance_list"]);
        assert.equal(metaSchema.properties[0]?.required, false);
        assert.equal(metaSchema.instanceList, "");
        return metaSchema;
      },
    },
  });
  const space = await callUnaryMethod(
    transport,
    updateSpace,
    updateSpaceInput(create(SpaceSchema, { id: "s", version }), {
      description: "",
    }),
  );
  assert.equal(space.version, version + 1n);
  const page = create(WikiPageSchema, {
    id: "p",
    spaceId: "s",
    version,
    sourceRefs: ["old"],
  });
  const patch = { sourceRefs: [], summary: "readonly", pageKey: "immutable" };
  await callUnaryMethod(
    transport,
    updateWikiPage,
    updateWikiPageInput(page, patch),
  );
  const invalidated: string[] = [];
  await api.saveBlueprint(
    {
      id: "b",
      version,
      properties: [{ key: "k", required: false }],
      instanceList: "",
    },
    (view) => invalidated.push(view),
  );
  assert.deepEqual(invalidated, ["schemas"]);
});

test("paged workspace views use the Connect methods and project only their collections", () => {
  assert.equal(views.sources.method, listSources);
  assert.equal(views.schemas.method, listMetaSchemas);
  const page = create(listMetaSchemas.output, {
    metaSchemas: [{ id: "type" }],
    nextPageToken: "more",
  });
  assert.deepEqual(views.schemas.select(page), {
    metaSchemas: page.metaSchemas,
  });
  assert.equal(page.nextPageToken, "more");
});

test("generated readers follow each page token without changing the caller's filters or signal", async (t) => {
  const tokens: string[] = [];
  serve(t, {
    "metaschema.v1.MetaSchemaService": {
      listMetaSchemas({ pageToken, pageSize, spaceId, filter }) {
        assert.deepEqual([pageSize, spaceId, filter], [2, "s", "active"]);
        tokens.push(pageToken);
        return pageToken
          ? { metaSchemas: [{ id: "c" }] }
          : { metaSchemas: [{ id: "a" }, { id: "b" }], nextPageToken: "more" };
      },
    },
  });
  const unary = t.mock.method(transport, "unary");
  const { signal } = new AbortController();
  const input = Object.freeze(
    create(listMetaSchemas.input, {
      spaceId: "s",
      filter: "active",
      pageSize: 2,
    }),
  );
  const rows = await readers.schemas(transport, input, { signal });
  assert.deepEqual(
    rows.map((row) => row.id),
    ["a", "b", "c"],
  );
  assert.deepEqual(tokens, ["", "more"]);
  assert.equal(input.pageToken, "");
  for (const call of unary.mock.calls) assert.equal(call.arguments[1], signal);
});

test("a cycle of page tokens stops before any page is requested twice", async (t) => {
  const tokens: string[] = [];
  serve(t, {
    "space.v1.SpaceService": {
      listSpaces({ pageToken }) {
        tokens.push(pageToken);
        return { nextPageToken: pageToken === "one" ? "two" : "one" };
      },
    },
  });
  await assert.rejects(readers.spaces(transport, {}), /repeated page token/);
  assert.deepEqual(tokens, ["", "one", "two"]);
});

test("disabled readers create isolated empty projections and skip the transport", async (t) => {
  assert.deepEqual(Object.keys(readers), Object.keys(views));
  const unary = t.mock.method(transport, "unary");
  const input = { spaceId: "s" };
  const disabled = { enabled: false };
  assert.deepEqual(await readers.sources(transport, input, disabled), []);
  const empty = await readers.directory(transport, input, disabled);
  assert.deepEqual(empty, { groups: [], frequentEntities: [], total: 0 });
  const again = await readers.directory(transport, input, disabled);
  assert.notEqual(empty.groups, again.groups);
  assert.equal(unary.mock.callCount(), 0);
});

test("workspace saves invalidate only committed views in the original visit", async (t) => {
  const visit = createVisit();
  const leave = visit.commit();
  const refreshed: string[] = [];
  const refresh = visit.present((view: string) => refreshed.push(view));
  const form = new FormData();
  form.set("name", "notes");
  serve(t, {
    "source.v1.SourceService": {
      createSource({ source }) {
        assert.equal(source?.spaceId, "a");
        return { ...source, id: "notes" };
      },
      updateSource({ source, updateMask }) {
        assert.ok(source);
        assert.deepEqual(updateMask?.paths, ["name", "config"]);
        if (source.name === "blocked")
          throw new ConnectError("blocked", Code.PermissionDenied);
        if (source.name === "renamed") leave();
        return source;
      },
    },
    "metaschema.v1.MetaSchemaService": {
      createMetaSchema: () => ({ id: "type" }),
    },
  });
  const item = await api.editSource("a", form, refresh);
  await api.editSource("a", form, refresh, item);
  await api.saveBlueprint({ spaceId: "a" }, refresh);
  assert.deepEqual(refreshed, ["sources", "sources", "schemas"]);
  form.set("name", "blocked");
  await assert.rejects(api.editSource("a", form, refresh, item), /blocked/);
  form.set("name", "renamed");
  const updated = await api.editSource("a", form, refresh, item);
  assert.equal(updated.name, "renamed");
  assert.deepEqual(refreshed, ["sources", "sources", "schemas"]);
});

test("a refresh error cannot reject a committed blueprint save", async (t) => {
  const report = t.mock.method(console, "error", () => {});
  let writes = 0;
  serve(t, {
    "metaschema.v1.MetaSchemaService": {
      createMetaSchema() {
        writes++;
        return { id: "saved" };
      },
    },
  });
  const failure = new Error("refresh failed");
  const saved = await api.saveBlueprint({ spaceId: "a" }, () => {
    throw failure;
  });
  assert.equal(saved.id, "saved");
  assert.equal(writes, 1);
  // Refresh failures are reported independently of the command result.
  await new Promise<void>((resolve) => setImmediate(resolve));
  assert.equal(report.mock.callCount(), 1);
  assert.equal(report.mock.calls[0]?.arguments.at(-1), failure);
});

test("roles inherit grants without bypassing explicit RPC restrictions", () => {
  const actor = { id: "test", scopes: ["a"] };
  const owner = { ...actor, roles: ["owner"] };
  const viewer = { ...actor, roles: ["viewer"] };
  const agent = { ...actor, permissions: ["wiki:read"] };
  assert.ok(can(deleteSpace, owner));
  assert.ok(!can(updateWikiPage, owner, "a"));
  assert.ok(can(saveLibraryItem, owner, "a"));
  assert.ok(can(listLibrary, owner, "a"));
  assert.ok(can(listLibrary, viewer, "a"));
  assert.ok(!can(listLibrary, agent, "a"));
  assert.ok(!can(listLibrary, owner, "b"));
  assert.ok(!can(deleteSpace, { ...actor, roles: ["unknown"] }));
});

test("workspace follows page tokens and does not load restricted sources for viewers", async (t) => {
  const unary = t.mock.method(transport, "unary");
  const { signal } = new AbortController();
  serve(t, {
    "space.v1.SpaceService": {
      listSpaces({ pageToken, pageSize }) {
        assert.equal(pageSize, 50);
        return pageToken === ""
          ? { spaces: [{ id: "first" }], nextPageToken: "more" }
          : { spaces: [{ id: "second" }] };
      },
      listMembers: () => ({
        role: "viewer",
      }),
    },
    "wiki.v1.WikiService": {
      listLibrary: () => ({}),
      browseDirectory({ spaceId, includeRecent, nodeType }) {
        assert.equal(spaceId, "second");
        assert.equal(nodeType, "");
        assert.equal(includeRecent, true);
        return {
          total: 10000,
          groups: [
            {
              schemaId: "t",
              count: 10000,
              recent: [
                { id: "p1", pageKey: "a/1", schemaId: "t" },
                { id: "p2", pageKey: "a/2", schemaId: "t" },
              ],
            },
          ],
        };
      },
    },
    "metaschema.v1.MetaSchemaService": {
      inspectGovernance: () => ({}),
      listMetaSchemas: () => ({ metaSchemas: [{ id: "t", schemaKey: "a" }] }),
    },
    "refresh.v1.RefreshService": {
      listRefreshRuns: () => ({
        runs: [{ startedAt: { seconds: 1700000000n } }],
      }),
    },
  });
  const workspace = await load(
    create(AccountSchema, {
      email: "viewer@example.test",
      role: "account",
    }),
    "second",
    signal,
  );
  assert.deepEqual(
    unary.mock.calls.slice(0, 3).map((call) => call.arguments[0].name),
    ["ListSpaces", "ListSpaces", "ListMembers"],
  );
  for (const call of unary.mock.calls) assert.equal(call.arguments[1], signal);
  assert.ok(workspace.pages);
  assert.equal(workspace.directory.total, 10000);
  assert.deepEqual(
    workspace.pages.map((p) => [p.id, p.typeId]),
    [
      ["p1", "t"],
      ["p2", "t"],
    ],
  );
  assert.deepEqual(workspace.sources, []);
  assert.ok(can(createSpace, workspace.principal));
  assert.ok(!can(deleteSpace, workspace.principal));
  assert.ok(!can(updateWikiPage, workspace.principal, "second"));
  assert.equal(
    stamp(workspace.runs[0]?.startedAt),
    new Date(1700000000000).toLocaleString("zh-CN", { hour12: false }),
  );
});

test("a revoked membership blocks scoped reads and a pending invitation cannot restore it", async (t) => {
  const unary = t.mock.method(transport, "unary");
  let member = true;
  serve(t, {
    "space.v1.SpaceService": {
      listSpaces: () => ({ spaces: [{ id: "a" }] }),
      listMembers() {
        member = false;
        throw new ConnectError("revoked", Code.PermissionDenied);
      },
      mySpaces: () => ({
        spaces: member ? [{ id: "a", role: "admin" }] : [],
        invitations: [{ id: "a", role: "owner" }],
      }),
    },
  });
  const { signal } = new AbortController();
  const account = create(AccountSchema, {
    email: "member@example.test",
    role: "account",
  });
  const review = () =>
    reviewRole("a", () => readers.home(transport, {}, { signal }));
  assert.equal(await review(), "admin");
  await assert.rejects(load(account, "a", signal), /revoked/);
  assert.equal(await review(), null);
  assert.deepEqual(
    unary.mock.calls.map((call) => call.arguments[0].name),
    ["MySpaces", "ListSpaces", "ListMembers", "MySpaces"],
  );
  for (const call of unary.mock.calls) assert.equal(call.arguments[1], signal);
});

test("workspace grants require both the active membership and the RPC policy", async (t) => {
  let rosterCalls = 0;
  serve(t, {
    "space.v1.SpaceService": {
      listSpaces: () => ({ spaces: [{ id: "a" }, { id: "b" }] }),
      listMembers({ spaceId }) {
        rosterCalls++;
        return { role: spaceId === "a" ? "admin" : "viewer" };
      },
    },
    "wiki.v1.WikiService": {
      browseDirectory: () => ({}),
      listLibrary: () => ({}),
    },
    "source.v1.SourceService": {
      listSources({ spaceId }) {
        assert.equal(spaceId, "a");
        return {};
      },
    },
    "metaschema.v1.MetaSchemaService": {
      listMetaSchemas: () => ({}),
      inspectGovernance: () => ({}),
    },
    "refresh.v1.RefreshService": { listRefreshRuns: () => ({}) },
  });
  const account = create(AccountSchema, { email: "user@example.test" });
  await assert.rejects(load(account, "a"), /无权访问/);
  account.role = "account";
  const unknown = await load(account, "outside");
  assert.equal(unknown.id, undefined);
  assert.equal(rosterCalls, 0);
  const a = await load(account, "a", undefined, "Source");
  const b = await load(account, "b");
  assert.ok(a.principal && b.principal);
  assert.equal(rosterCalls, 2);
  assert.ok(can(updateSpace, a.principal));
  assert.ok(!can(deleteSpace, a.principal));
  assert.ok(can(listSources, a.principal, "a"));
  assert.ok(!can(listSources, b.principal, "b"));
  assert.ok(!can(updateWikiPage, a.principal, "a"));
  assert.ok(can(saveLibraryItem, a.principal, "a"));
  assert.ok(!can(saveLibraryItem, a.principal, "b"));
  assert.ok(!can(saveLibraryItem, b.principal, "b"));
  assert.ok(!can(updateWikiPage, a.principal, "b"));
  assert.ok(!can(updateWikiPage, b.principal, "b"));
  assert.ok(can(createSpace, b.principal));
});

test("Yjs bytes and the local mailbox header reach the generated RPCs", async (t) => {
  const bytes = initial("# 文档");
  serve(t, {
    "wiki.v1.WikiService": {
      saveLibraryItem(req) {
        assert.deepEqual(req.initial, bytes);
        return { id: "doc" };
      },
    },
    "space.v1.SpaceService": {
      listDevLetters(_, { requestHeader: headers }) {
        assert.equal(headers.get("X-Wiki-Dev"), "local");
        return { letters: [{ subject: "hello" }] };
      },
    },
  });
  assert.equal(
    (
      await callUnaryMethod(transport, saveLibraryItem, {
        spaceId: "s",
        item: { title: "title" },
        initial: bytes,
      })
    ).id,
    "doc",
  );
  assert.equal(
    (await callUnaryMethod(transport, listDevLetters, {})).letters[0]?.subject,
    "hello",
  );
});

test("document discovery returns y-websocket location and a durable snapshot", async (t) => {
  const persisted = Uint8Array.of(0, 0);
  serve(t, {
    "wiki.v1.WikiService": {
      documentStatus({ spaceId, id }) {
        assert.deepEqual([spaceId, id], ["s", "doc"]);
        return {
          room: "s.doc",
          serverPath: "/live",
          persisted,
          sequence: 9007199254740993n,
          role: "viewer",
        };
      },
    },
  });
  const ready = await callUnaryMethod(transport, documentStatus, {
    spaceId: "s",
    id: "doc",
  });
  assert.equal(ready.room, "s.doc");
  assert.equal(ready.sequence, 9007199254740993n);
  assert.deepEqual(ready.persisted, persisted);
  assert(!("publish" in api));
});

test("the SDK applies idempotency only where the proto requests it", async (t) => {
  const keys = new Set();
  serve(t, {
    "space.v1.SpaceService": {
      createSpace({ space }, { requestHeader: headers }) {
        assert.ok(space);
        const key = headers.get("Idempotency-Key");
        assert.ok(key);
        keys.add(key);
        return space;
      },
      currentAccount(_, { requestHeader: headers }) {
        assert.equal(headers.has("Idempotency-Key"), false);
        return {};
      },
    },
  });
  await callUnaryMethod(transport, createSpace, { space: { name: "First" } });
  await callUnaryMethod(transport, createSpace, { space: { name: "Second" } });
  assert.equal(keys.size, 2);
  await callUnaryMethod(transport, currentAccount, {});
});

function countExpiry(t: TestContext) {
  const events = new EventTarget();
  Object.assign(globalThis, { window: events });
  t.after(() => {
    Reflect.deleteProperty(globalThis, "window");
  });
  let expired = 0;
  events.addEventListener("expired", () => expired++);
  return () => expired;
}

test("reconnecting a stale tab checks the login, even for identical display names", async (t) => {
  const expired = countExpiry(t);
  let email = "alice@example.org";
  serve(t, {
    "space.v1.SpaceService": {
      currentAccount() {
        return { account: { name: "记录员", email } };
      },
    },
  });
  await requireCurrentAccount(email);
  assert.equal(expired(), 0);
  email = "bob@example.org";
  await assert.rejects(
    requireCurrentAccount("alice@example.org"),
    (error) => ConnectError.from(error).code === Code.Unauthenticated,
  );
  assert.equal(expired(), 1);
});

test("only unauthenticated RPCs expire the session", async (t) => {
  const expired = countExpiry(t);
  let code = Code.PermissionDenied;
  serve(t, {
    "space.v1.SpaceService": {
      currentAccount() {
        throw new ConnectError("denied", code);
      },
    },
  });
  await assert.rejects(callUnaryMethod(transport, currentAccount, {}));
  assert.equal(expired(), 0);
  code = Code.Unauthenticated;
  await assert.rejects(callUnaryMethod(transport, currentAccount, {}));
  assert.equal(expired(), 1);
});

test("opening a graph fetches a compact sidebar without crawling a 10,000 page directory", async (t) => {
  let calls = 0;
  serve(t, {
    "space.v1.SpaceService": {
      listSpaces: () => ({ spaces: [{ id: "library" }] }),
      listMembers: () => ({ role: "viewer" }),
    },
    "wiki.v1.WikiService": {
      browseDirectory({ spaceId, cursor, nodeType, includeRecent }) {
        calls++;
        assert.equal(spaceId, "library");
        assert.equal(cursor, "");
        assert.equal(nodeType, "");
        assert.equal(includeRecent, true);
        return {
          total: 10000,
          groups: [
            { schemaId: "guide", count: 10000, recent: [{ id: "latest" }] },
          ],
        };
      },
    },
    "refresh.v1.RefreshService": { listRefreshRuns: () => ({}) },
  });
  const actor = create(AccountSchema, {
    email: "reader@example.test",
    role: "account",
  });
  const graph = await load(actor, "library", undefined, "graph");
  assert.equal(calls, 1);
  assert.equal(graph.directory?.total, 10000);
  assert.deepEqual(
    graph.pages?.map((page) => page.id),
    ["latest"],
  );
  assert.deepEqual(graph.libraryDocs, []);
  assert.deepEqual(graph.schemas, []);
});

test("workspace read plan skips graph inventory and follows only authorized pages", async (t) => {
  const calls: string[] = [];
  let role = "owner";
  serve(t, {
    "space.v1.SpaceService": {
      listSpaces: () => ({ spaces: [{ id: "a" }] }),
      listMembers: () => ({ role }),
    },
    "wiki.v1.WikiService": {
      browseDirectory({ includeRecent }) {
        assert.equal(includeRecent, true);
        calls.push("directory");
        return {};
      },
      listLibrary() {
        calls.push("library");
        return {};
      },
    },
    "source.v1.SourceService": {
      listSources({ spaceId, pageToken, pageSize }) {
        assert.equal(spaceId, "a");
        assert.equal(pageSize, 50);
        calls.push("sources:" + pageToken);
        return {
          sources: [{ id: pageToken || "first" }],
          nextPageToken: pageToken ? "" : "second",
        };
      },
    },
    "metaschema.v1.MetaSchemaService": {
      listMetaSchemas() {
        calls.push("schemas");
        return {};
      },
      inspectGovernance() {
        calls.push("governance");
        return {};
      },
    },
    "refresh.v1.RefreshService": {
      listRefreshRuns() {
        calls.push("history");
        return {};
      },
    },
  });
  const account = create(AccountSchema, {
    email: "e@example.test",
    role: "account",
  });
  const read = (section: string) => load(account, "a", undefined, section);
  const graph = await read("graph");
  assert.deepEqual(calls.sort(), ["directory", "history"]);
  assert.deepEqual(graph.schemas, []);
  assert.deepEqual(graph.libraryDocs, []);
  calls.length = 0;
  const ask = await read("ask");
  assert.deepEqual(
    ask.sources?.map((s) => s.id),
    ["first", "second"],
  );
  assert.deepEqual(calls.sort(), [
    "directory",
    "governance",
    "history",
    "library",
    "schemas",
    "sources:",
    "sources:second",
  ]);
  calls.length = 0;
  role = "viewer";
  assert.deepEqual((await read("Source")).sources, []);
  assert.ok(!calls.some((name) => name.startsWith("sources:")));
});
