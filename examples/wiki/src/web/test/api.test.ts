import {
  createSpace,
  deleteSpace,
  updateSpace,
  currentAccount,
  listDevLetters,
} from "@gen/space/v1/space-SpaceService_connectquery";
import { callUnaryMethod } from "@connectrpc/connect-query";
import { create } from "@bufbuild/protobuf";
import { listSources } from "@gen/source/v1/source-SourceService_connectquery";
import { AccountSchema, SpaceSchema } from "@gen/space/v1/space_pb";
import { WikiPageSchema } from "@gen/wiki/v1/wiki_pb";
import { validate } from "@gen/pages/controls";
import { updateSpaceInput } from "@gen/pages/Space";
import { updateWikiPageInput } from "@gen/pages/WikiPage";
import {
  listLibrary,
  saveLibraryItem,
  updateWikiPage,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import assert from "node:assert/strict";
import test, { type TestContext } from "node:test";
import { createConnectRouter, Code, ConnectError } from "@connectrpc/connect";
import { createFetchHandler } from "@connectrpc/connect/protocol";
import { can, registerServices, type ServiceHandlers } from "@gen/sdk";
import { transport, api, load, stamp } from "../src/data/api";
import { initial } from "../src/data/collaboration";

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
  await api.saveBlueprint({
    id: "b",
    version,
    properties: [{ key: "k", required: false }],
    instanceList: "",
  });
});

test("roles inherit grants without bypassing explicit RPC restrictions", () => {
  const actor = { id: "test", scopes: ["a"] };
  const owner = { ...actor, roles: ["owner"] };
  const viewer = { ...actor, roles: ["viewer"] };
  const agent = { ...actor, permissions: ["wiki:read"] };
  assert.ok(can(deleteSpace, owner));
  assert.ok(can(updateWikiPage, owner, "a"));
  assert.ok(can(listLibrary, owner, "a"));
  assert.ok(can(listLibrary, viewer, "a"));
  assert.ok(!can(listLibrary, agent, "a"));
  assert.ok(!can(listLibrary, owner, "b"));
  assert.ok(!can(deleteSpace, { ...actor, roles: ["unknown"] }));
});

test("workspace follows page tokens and does not load restricted sources for viewers", async (t) => {
  serve(t, {
    "space.v1.SpaceService": {
      listSpaces: ({ pageToken }) =>
        pageToken === ""
          ? { spaces: [{ id: "first" }], nextPageToken: "more" }
          : { spaces: [{ id: "second" }] },
      listMembers: () => ({
        role: "viewer",
      }),
    },
    "wiki.v1.WikiService": {
      listLibrary: () => ({}),
      listWikiPages({ spaceId, pageToken }) {
        assert.equal(spaceId, "second");
        return pageToken === ""
          ? { wikiPages: [{ id: "p1", pageKey: "a/1" }], nextPageToken: "next" }
          : { wikiPages: [{ id: "p2", pageKey: "a/2" }] };
      },
    },
    "metaschema.v1.MetaSchemaService": {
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
  );
  assert.ok(workspace.pages);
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
      listWikiPages: () => ({}),
      listLibrary: () => ({}),
    },
    "source.v1.SourceService": {
      listSources({ spaceId }) {
        assert.equal(spaceId, "a");
        return {};
      },
    },
    "metaschema.v1.MetaSchemaService": { listMetaSchemas: () => ({}) },
    "refresh.v1.RefreshService": { listRefreshRuns: () => ({}) },
  });
  const account = create(AccountSchema, { email: "user@example.test" });
  await assert.rejects(load(account, "a"), /无权访问/);
  account.role = "account";
  const unknown = await load(account, "outside");
  assert.equal(unknown.id, undefined);
  assert.equal(rosterCalls, 0);
  const a = await load(account, "a");
  const b = await load(account, "b");
  assert.ok(a.principal && b.principal);
  assert.equal(rosterCalls, 2);
  assert.ok(can(updateSpace, a.principal));
  assert.ok(!can(deleteSpace, a.principal));
  assert.ok(can(listSources, a.principal, "a"));
  assert.ok(!can(listSources, b.principal, "b"));
  assert.ok(can(updateWikiPage, a.principal, "a"));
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

test("library publication uses generated source and wiki versions", async (t) => {
  const version = 9007199254740993n;
  serve(t, {
    "source.v1.SourceService": {
      updateSource({ source, updateMask }) {
        assert.ok(source);
        assert.deepEqual(updateMask?.paths, ["name", "config"]);
        assert.equal(source.config.document_id, "doc");
        return source;
      },
      syncSource({ id }) {
        assert.equal(id, "source");
        return { syncCursor: "cursor" };
      },
    },
    "wiki.v1.WikiService": {
      listWikiPages({ spaceId, filter }) {
        assert.equal(spaceId, "s");
        assert.equal(filter, 'page_key = "library/doc"');
        return { wikiPages: [{ id: "page", pageKey: "library/doc", version }] };
      },
      updateWikiPage({ wikiPage, updateMask }) {
        assert.ok(wikiPage);
        assert.deepEqual(updateMask?.paths, [
          "title",
          "markdown_body",
          "source_refs",
        ]);
        assert.deepEqual(wikiPage.sourceRefs, ["source@cursor"]);
        assert.equal(wikiPage.version, version);
        return wikiPage;
      },
    },
  });
  const page = await api.publish("s", "doc", "A page", "Content", "source");
  assert.equal(page.id, "page");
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

test("only unauthenticated RPCs expire the session", async (t) => {
  const events = new EventTarget();
  Object.assign(globalThis, { window: events });
  t.after(() => {
    Reflect.deleteProperty(globalThis, "window");
  });
  let expired = 0;
  events.addEventListener("expired", () => expired++);
  let code = Code.PermissionDenied;
  serve(t, {
    "space.v1.SpaceService": {
      currentAccount() {
        throw new ConnectError("denied", code);
      },
    },
  });
  await assert.rejects(callUnaryMethod(transport, currentAccount, {}));
  assert.equal(expired, 0);
  code = Code.Unauthenticated;
  await assert.rejects(callUnaryMethod(transport, currentAccount, {}));
  assert.equal(expired, 1);
});
