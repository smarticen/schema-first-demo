import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { create, fromJson } from "@bufbuild/protobuf";
import { reflect } from "@bufbuild/protobuf/reflect";
import {
  FieldDescriptorProtoSchema,
  StructSchema,
  TypeSchema,
  UInt64ValueSchema,
} from "@bufbuild/protobuf/wkt";
import { Code, createContextValues, createHandlerContext, createRouterTransport } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";
import { startServer } from "../.build/server/app.js";
import { peerKey } from "../.build/server/auth.js";
import { ResponseCache, responseHeaders } from "../.build/server/cache.js";
import { createPolicy, scopeValue } from "../.build/server/policy.js";
import { createBrowserClients, createClients, policies, services } from "../.build/src/gen/sdk.js";

const service = "todo.v1.TodoService";
const auth = { headers: { Authorization: "Bearer test" } };
const local = { "X-SF-Local": "1" };
const body = { todo: { title: "Plan", content: "Notes" } };
const permissions = ["todo:read", "todo:write"];

function policyFor(t, method, changes) {
  const policy = policies[`/${service}/${method}`];
  const previous = { ...policy };
  t.after(() => Object.assign(policy, previous));
  Object.assign(policy, changes);
}

function controlledService(handlers, options = {}) {
  const audit = [];
  const router = createPolicy({
    token: "test",
    permissions,
    audit: (event) => audit.push(event),
    ...options,
  });
  const transport = createRouterTransport((r) => r.service(services[service], handlers), { router });
  return { client: createClients(transport)[service], audit };
}

function assertAudit(events, method, codes) {
  assert.deepEqual(
    events.map((e) => e.code),
    codes,
  );
  for (const event of events) {
    assert.equal(event.operation, `/${service}/${method}`);
    assert.equal(event.ok, event.code === 0);
    assert.ok(Number.isFinite(event.durationMs) && event.durationMs >= 0);
    assert.deepEqual(Object.keys(event).sort(), [
      "cacheHit",
      "code",
      "durationMs",
      "ok",
      "operation",
      "principal",
      "replayed",
    ]);
  }
}

async function fixture(t, options = {}) {
  const audit = [];
  const app = await startServer({
    database: ":memory:",
    port: 0,
    token: "test",
    permissions,
    audit: (event) => audit.push(event),
    ...options,
  });
  t.after(app.close);
  const origin = `http://127.0.0.1:${app.port}`;
  const client = createBrowserClients({ baseUrl: `${origin}/rpc` })[service];
  return { client, app, origin, audit };
}

test("production denies local identity and keeps the RPC and static routes separate", async (t) => {
  const { client, origin, audit } = await fixture(t);
  await assert.rejects(client.createTodo(body, { headers: local }), { code: Code.Unauthenticated });
  await assert.rejects(client.createTodo(body), { code: Code.Unauthenticated });
  assert.equal((await client.listTodos({})).todos.length, 0);
  const index = await fetch(origin);
  assert.equal(index.status, 200);
  assert.match(index.headers.get("content-type"), /text\/html/);
  assert.equal((await fetch(`${origin}/rpc/unknown`)).status, 404);
  assertAudit(audit, "CreateTodo", [Code.Unauthenticated, Code.Unauthenticated]);
  assert.ok(audit.every((event) => event.principal === ""));
});

test("decoding errors between the gate and interceptor are audited", async (t) => {
  const { audit, origin } = await fixture(t);
  const response = await fetch(`${origin}/rpc/${service}/CreateTodo`, {
    method: "POST",
    headers: { ...auth.headers, "Content-Type": "application/json", "Connect-Protocol-Version": "1" },
    body: "{",
  });
  assert.equal(response.status, 400);
  assert.equal((await response.json()).code, "invalid_argument");
  assertAudit(audit, "CreateTodo", [Code.InvalidArgument]);
});

test("local identity checks credentials, origin and forwarding headers", async (t) => {
  const { client, origin } = await fixture(t, { local: true });
  for (const headers of [
    { Origin: "http://example.invalid" },
    { "X-Forwarded-For": "127.0.0.1" },
    { Authorization: "Bearer invalid" },
  ]) {
    await assert.rejects(client.createTodo(body, { headers: { ...local, ...headers } }), {
      code: Code.Unauthenticated,
    });
  }
  await client.createTodo(body, { headers: { ...local, Origin: origin } });
  assert.equal((await client.listTodos({})).todos.length, 1);
});

test("authorization runs before schema validation", async (t) => {
  const { client, audit } = await fixture(t, {
    authenticate: async () => ({ id: "reader", roles: [], permissions: ["todo:read"], scopes: [] }),
  });
  await assert.rejects(client.createTodo({}), { code: Code.PermissionDenied });
  await assert.rejects(client.getTodo({ id: "invalid" }), { code: Code.InvalidArgument });
  assertAudit(audit, "CreateTodo", [Code.PermissionDenied]);
  assert.equal(audit[0].principal, "reader");
});

test("a schema deadline interrupts authentication before any handler runs", { timeout: 5000 }, async (t) => {
  policyFor(t, "CreateTodo", { timeoutMs: 100 });
  const blocked = Promise.withResolvers();
  t.after(() => blocked.resolve(undefined));
  let context;
  let invoked = false;
  const { client, audit } = controlledService(
    {
      createTodo() {
        invoked = true;
        return {};
      },
    },
    {
      authenticate(ctx) {
        context = ctx;
        return blocked.promise;
      },
    },
  );
  await assert.rejects(client.createTodo(body), { code: Code.DeadlineExceeded });
  assert.equal(invoked, false);
  assert.equal(context.signal.aborted, true);
  assert.equal(context.timeoutMs(), 0);
  assertAudit(audit, "CreateTodo", [Code.DeadlineExceeded]);
});

test("a late commit keeps its key and invalidates reads after callers time out", {
  timeout: 5000,
}, async (t) => {
  policyFor(t, "CreateTodo", { timeoutMs: 100 });
  const blocked = Promise.withResolvers();
  t.after(() => blocked.resolve());
  const id = crypto.randomUUID();
  let signal;
  let writes = 0;
  let title = "original";
  const { client, audit } = controlledService({
    getTodo: () => ({ id, title }),
    async createTodo(_request, ctx) {
      writes++;
      signal = ctx.signal;
      await blocked.promise;
      title = "committed";
      return { id, title };
    },
  });
  const options = { headers: { ...auth.headers, "Idempotency-Key": "private-key" } };
  assert.equal((await client.getTodo({ id }, auth)).title, "original");
  await assert.rejects(client.createTodo(body, options), { code: Code.DeadlineExceeded });
  assert.equal(signal.aborted, true);
  await assert.rejects(client.createTodo(body, options), { code: Code.DeadlineExceeded });
  blocked.resolve();
  assert.equal((await client.createTodo(body, options)).title, "committed");
  assert.equal((await client.getTodo({ id }, auth)).title, "committed");
  assert.equal(writes, 1);
  assertAudit(audit, "CreateTodo", [Code.DeadlineExceeded, Code.DeadlineExceeded, 0]);
  assert.deepEqual(
    audit.map((e) => e.replayed),
    [false, false, true],
  );
});

test("canceling a waiter leaves the leader in control until its failure", { timeout: 5000 }, async (t) => {
  let calls = 0;
  const entered = Promise.withResolvers();
  const release = Promise.withResolvers();
  t.after(() => release.resolve());
  const { client, audit } = controlledService({
    async createTodo() {
      if (++calls > 1) return { id: "retried" };
      entered.resolve();
      await release.promise;
      throw new Error("first write failed");
    },
  });
  const options = { headers: { ...auth.headers, "Idempotency-Key": "joined" } };
  const leader = client.createTodo(body, options);
  await entered.promise;
  const controller = new AbortController();
  const follower = client.createTodo(body, { ...options, signal: controller.signal });
  await new Promise((resolve) => setImmediate(resolve));
  controller.abort();
  await assert.rejects(follower, { code: Code.Canceled });
  assert.equal(calls, 1);
  release.resolve();
  await assert.rejects(leader, { code: Code.Internal });
  assert.equal((await client.createTodo(body, options)).id, "retried");
  assert.equal(calls, 2);
  assertAudit(audit, "CreateTodo", [Code.Canceled, Code.Internal, 0]);
});

test("canceling an RPC aborts its handler and produces one audit event", { timeout: 5000 }, async (t) => {
  const controller = new AbortController();
  const entered = Promise.withResolvers();
  const blocked = Promise.withResolvers();
  t.after(() => blocked.resolve({ id: "late" }));
  const { client, audit } = controlledService({
    createTodo(_request, ctx) {
      entered.resolve(ctx.signal);
      return blocked.promise;
    },
  });
  const request = client.createTodo(body, { ...auth, signal: controller.signal });
  const signal = await entered.promise;
  controller.abort();
  await assert.rejects(request, { code: Code.Canceled });
  assert.equal(signal.aborted, true);
  assertAudit(audit, "CreateTodo", [Code.Canceled]);
});

test("an idle stream still has a deadline and one terminal audit record", { timeout: 5000 }, async (t) => {
  policyFor(t, "WatchTodos", { timeoutMs: 200, auditLog: true });
  const blocked = Promise.withResolvers();
  t.after(() => blocked.resolve());
  let signal;
  const { client, audit } = controlledService({
    async *watchTodos(_request, ctx) {
      signal = ctx.signal;
      yield { action: "first" };
      await blocked.promise;
    },
  });
  const stream = client.watchTodos({})[Symbol.asyncIterator]();
  assert.equal((await stream.next()).value.action, "first");
  await assert.rejects(stream.next(), { code: Code.DeadlineExceeded });
  assert.equal(signal.aborted, true);
  assertAudit(audit, "WatchTodos", [Code.DeadlineExceeded]);
});

test("handler failures and rate limiting audit only metadata", async (t) => {
  policyFor(t, "CreateTodo", { requestsPerMinute: 1 });
  const { client, audit } = controlledService({
    createTodo() {
      throw new Error("sensitive exception text");
    },
  });
  const secret = { todo: { title: "sensitive request text" } };
  await assert.rejects(client.createTodo(secret, auth), { code: Code.Internal });
  await assert.rejects(client.createTodo(secret, auth), { code: Code.ResourceExhausted });
  assertAudit(audit, "CreateTodo", [Code.Internal, Code.ResourceExhausted]);
  assert.doesNotMatch(JSON.stringify(audit), /sensitive|Bearer/);
});

test("a 2 RPM user bucket admits a burst and refills before the minute boundary", async (t) => {
  let now = 0;
  t.mock.method(performance, "now", () => now);
  policyFor(t, "CreateTodo", { requestsPerMinute: 2, rateScope: "user" });
  const { client } = controlledService(
    { createTodo: ({ todo }) => todo },
    {
      authenticate: async (ctx) => ({
        id: ctx.requestHeader.get("user"),
        permissions,
        roles: [],
        scopes: [],
      }),
    },
  );
  const write = (user) => client.createTodo(body, { headers: { user } });
  await Promise.all([write("alice"), write("alice")]);
  await assert.rejects(
    write("alice"),
    (e) =>
      e.code === Code.ResourceExhausted &&
      e.metadata.get("X-Error-Reason") === "RATE_LIMIT_EXCEEDED" &&
      e.metadata.get("Retry-After") === "30",
  );
  await write("bob");
  now = 31_000;
  await write("alice");
  await assert.rejects(write("alice"), { code: Code.ResourceExhausted });
});

test("IP and global buckets share the 4096-entry service LRU across RPCs", async (t) => {
  t.mock.method(performance, "now", () => 0);
  policyFor(t, "ListTodos", { requestsPerMinute: 1, rateScope: "ip" });
  policyFor(t, "WatchTodos", { requestsPerMinute: 1, rateScope: "global" });
  const { requestGate } = createPolicy({});
  const svc = services[service];
  async function admit(method, peer) {
    const ctx = createHandlerContext({
      service: svc,
      method: svc.method[method],
      protocolName: "connect",
      requestMethod: "POST",
      url: "http://localhost/",
      contextValues: createContextValues().set(peerKey, peer),
    });
    try {
      await requestGate(ctx);
    } finally {
      ctx.abort();
    }
  }
  const denied = { code: Code.ResourceExhausted };
  await admit("listTodos", "host");
  await admit("watchTodos", "host");
  await assert.rejects(admit("watchTodos", "other"), denied);
  await assert.rejects(admit("listTodos", "host"), denied);
  for (let i = 0; i < 4094; i++) await admit("listTodos", String(i));
  await assert.rejects(admit("listTodos", "host"), denied);
  await admit("listTodos", "last");
  await admit("watchTodos", "host");
  await assert.rejects(admit("listTodos", "host"), denied);
});

test("a bidirectional RPC spends one token regardless of upload frame count", async (t) => {
  let now = 0;
  t.mock.method(performance, "now", () => now);
  policyFor(t, "SyncTodos", { requestsPerMinute: 1, rateScope: "user" });
  const { client } = controlledService({
    async *syncTodos(requests) {
      for await (const request of requests) yield { action: request.action };
    },
  });
  async function* commands(second = { action: "create", ...body }) {
    yield { action: "create", ...body };
    yield second;
  }
  const sync = (second) => Array.fromAsync(client.syncTodos(commands(second), auth));
  assert.equal((await sync()).length, 2);
  await assert.rejects(sync(), { code: Code.ResourceExhausted });
  now = 60_000;
  await assert.rejects(sync({ action: "create" }), { code: Code.InvalidArgument });
});

test("scopes preserve scalar values, nested paths and explicit presence", () => {
  const scope = (schema, input, path) => scopeValue(reflect(schema, create(schema, input)), path);
  assert.equal(scope(FieldDescriptorProtoSchema, {}, "number"), "");
  assert.equal(scope(FieldDescriptorProtoSchema, { number: 0 }, "number"), "0");
  assert.equal(scope(UInt64ValueSchema, { value: 18446744073709551615n }, "value"), "18446744073709551615");
  assert.equal(scope(TypeSchema, { syntax: 1 }, "syntax"), "1");
  assert.equal(scope(TypeSchema, { sourceContext: { fileName: "a" } }, "source_context.file_name"), "a");
  assert.equal(scope(TypeSchema, {}, "source_context.file_name"), "");
  assert.equal(scope(TypeSchema, {}, "unknown"), "");
});

test("authorization checks implicit proto3 false and rejects a different scope", async (t) => {
  policyFor(t, "CreateTodo", { scopeField: "todo.completed" });
  const { client } = await fixture(t, {
    authenticate: async () => ({ id: "editor", roles: [], permissions, scopes: ["false"] }),
  });
  await client.createTodo(body);
  await assert.rejects(client.createTodo({ todo: { ...body.todo, completed: true } }), {
    code: Code.PermissionDenied,
  });
});

test("idempotency keys identify one write per principal, even across authorized scopes", async (t) => {
  policyFor(t, "CreateTodo", { scopeField: "todo.completed" });
  const { client } = await fixture(t, {
    authenticate: async () => ({ id: "editor", roles: [], permissions, scopes: ["false", "true"] }),
  });
  const options = { headers: { "Idempotency-Key": "scope" } };
  await client.createTodo(body, options);
  await assert.rejects(client.createTodo({ todo: { ...body.todo, completed: true } }, options), {
    code: Code.AlreadyExists,
  });
  assert.equal((await client.listTodos({})).todos.length, 1);
});

test("replay ignores map order but preserves unknown fields and explicit presence", async () => {
  const cache = new ResponseCache();
  const policy = policies[`/${service}/CreateTodo`];
  let writes = 0;
  async function write(input, message) {
    const headers = { header: new Headers(), trailer: new Headers() };
    const request = {
      header: new Headers({ "Idempotency-Key": input.typeName }),
      method: { input, output: UInt64ValueSchema },
      contextValues: createContextValues().set(responseHeaders, headers),
      signal: new AbortController().signal,
      message,
    };
    const reply = await cache.call(request, policy, "actor", async () => ({
      ...headers,
      message: create(UInt64ValueSchema, { value: BigInt(++writes) }),
    }));
    return reply.message.value;
  }
  const first = fromJson(StructSchema, { z: { b: 2, a: 1 }, a: [{ y: 4, x: 3 }] });
  const second = fromJson(StructSchema, { a: [{ x: 3, y: 4 }], z: { a: 1, b: 2 } });
  assert.equal(await write(StructSchema, first), 1n);
  assert.deepEqual(Object.keys(first.fields), ["z", "a"]);
  assert.equal(await write(StructSchema, second), 1n);
  reflect(StructSchema, second).setUnknown([{ no: 99, wireType: 0, data: new Uint8Array([1]) }]);
  await assert.rejects(write(StructSchema, second), { code: Code.AlreadyExists });
  assert.equal(await write(FieldDescriptorProtoSchema, create(FieldDescriptorProtoSchema)), 2n);
  await assert.rejects(write(FieldDescriptorProtoSchema, create(FieldDescriptorProtoSchema, { number: 0 })), {
    code: Code.AlreadyExists,
  });
  assert.equal(writes, 2);
});

test("concurrent idempotent writes coalesce and reject mismatched inputs", async (t) => {
  const { client, origin, audit } = await fixture(t);
  let replays = 0;
  const options = {
    headers: { ...auth.headers, "Idempotency-Key": "key1" },
    onHeader(headers) {
      if (headers.get("X-Idempotency-Replay") === "true") replays++;
    },
  };
  await assert.rejects(client.createTodo({ todo: { title: " " } }, options), { code: Code.InvalidArgument });
  const replies = await Promise.all(Array.from({ length: 16 }, () => client.createTodo(body, options)));
  assert.equal(new Set(replies.map((todo) => todo.id)).size, 1);
  assert.equal(replays, 15);
  const json = createBrowserClients({ baseUrl: `${origin}/rpc`, useBinaryFormat: false })[service];
  assert.equal((await json.createTodo(body, options)).id, replies[0].id);
  await assert.rejects(client.createTodo({ todo: { title: "Other" } }, options), {
    code: Code.AlreadyExists,
  });
  assert.equal((await client.listTodos({})).todos.length, 1);
  assertAudit(audit, "CreateTodo", [Code.InvalidArgument, ...Array(17).fill(0), Code.AlreadyExists]);
  assert.equal(audit.filter((event) => event.replayed).length, 16);
  assert.ok(audit.every((event) => event.principal === "token"));
});

test("field masks are atomic and successful writes invalidate cached replies", async (t) => {
  policyFor(t, "GetTodo", { auditLog: true });
  const { client, audit } = await fixture(t);
  const { id } = await client.createTodo(body, auth);
  const hits = [];
  const get = () => client.getTodo({ id }, { ...auth, onHeader: (h) => hits.push(h.get("X-Cache")) });
  await get();
  await client.listTodos({}); // An uncached GET must leave the cached read intact.
  await get();
  const update = (fields, path) =>
    client.updateTodo({ todo: { id, ...fields }, updateMask: { paths: [path] } }, auth);
  await assert.rejects(update({ title: "" }, "title"), { code: Code.InvalidArgument });
  await assert.rejects(update({}, "id"), { code: Code.InvalidArgument });
  await Promise.all([update({ title: "Updated" }, "title"), update({ completed: true }, "completed")]);
  const current = await get();
  assert.equal(current.title, "Updated");
  assert.equal(current.content, "Notes");
  assert.equal(current.completed, true);
  assert.deepEqual(hits, ["MISS", "HIT", "MISS"]);
  await client.deleteTodo({ id }, auth);
  await assert.rejects(
    get(),
    (e) => e.code === Code.NotFound && e.metadata.get("X-Error-Reason") === "TODO_NOT_FOUND",
  );
  assert.equal((await client.listTodos({})).todos.length, 0);
  const reads = audit.filter((e) => e.operation === `/${service}/GetTodo`);
  assertAudit(reads, "GetTodo", [0, 0, 0, Code.NotFound]);
  assert.equal(reads.filter((e) => e.cacheHit).length, 1);
});

test("two callers can reuse an idempotency key without sharing replies", async (t) => {
  const { client } = await fixture(t, { local: true });
  const request = (headers) =>
    client.createTodo(body, { headers: { ...headers, "Idempotency-Key": "shared" } });
  const [a, b] = await Promise.all([request(local), request(auth.headers)]);
  assert.notEqual(a.id, b.id);
  assert.equal((await request(local)).id, a.id);
  assert.equal((await request(auth.headers)).id, b.id);
});

test("cache projections stay private to each principal and scope", async (t) => {
  policyFor(t, "ListTodos", {
    public: false,
    scopeField: "filter",
    cacheTtlSeconds: 30,
    cacheKeyFields: ["page_size"],
  });
  let reads = 0;
  const { client } = controlledService(
    { listTodos: () => ({ nextPageToken: String(++reads) }) },
    {
      authenticate: async (ctx) => ({
        id: ctx.requestHeader.get("user"),
        roles: [],
        permissions,
        scopes: ["one", "two"],
      }),
    },
  );
  const list = async (user, filter) =>
    (await client.listTodos({ filter }, { headers: { user } })).nextPageToken;
  assert.equal(await list("first", "one"), "1");
  assert.equal(await list("first", "two"), "2");
  assert.equal(await list("second", "one"), "3");
  assert.equal(await list("first", "one"), "1");
});

test("a failed input stream cannot leave cached reads stale", { timeout: 5000 }, async (t) => {
  const entered = Promise.withResolvers();
  const resume = Promise.withResolvers();
  t.after(() => resume.resolve());
  const id = crypto.randomUUID();
  let title = "original";
  const { client } = controlledService({
    getTodo: () => ({ id, title }),
    async *syncTodos(requests) {
      for await (const request of requests) {
        title = request.todo.title;
        entered.resolve();
        await resume.promise;
        title = "committed";
        if (request.action === "create") throw new Error("partial failure");
        yield { action: "updated" };
      }
    },
  });
  const get = async () => (await client.getTodo({ id }, auth)).title;
  assert.equal(await get(), "original");
  async function* commands() {
    yield { action: "create", ...body };
  }
  const pending = Array.fromAsync(client.syncTodos(commands(), auth));
  await entered.promise;
  assert.equal(await get(), body.todo.title);
  resume.resolve();
  await assert.rejects(pending, { code: Code.Internal });
  assert.equal(await get(), "committed");
});

test("filters, deterministic order, pagination and server-streamed snapshots", async (t) => {
  const { client } = await fixture(t);
  for (const title of ["B", "A", "C"]) {
    await client.createTodo({ todo: { title, completed: title === "C" } }, auth);
  }
  const request = { filter: "completed = false", orderBy: "title", pageSize: 1 };
  const first = await client.listTodos(request);
  assert.equal(first.todos[0].title, "A");
  assert.ok(first.nextPageToken);
  const second = await client.listTodos({ ...request, pageToken: first.nextPageToken });
  assert.equal(second.todos[0].title, "B");
  assert.equal(second.nextPageToken, "");
  for (const bad of [
    { pageSize: 101 },
    { pageToken: first.nextPageToken },
    { orderBy: "unlisted" },
    { filter: "unknown" },
  ]) {
    await assert.rejects(client.listTodos(bad), { code: Code.InvalidArgument });
  }
  const events = await Array.fromAsync(client.watchTodos({ filter: 'title = "C"' }));
  assert.deepEqual(
    events.map((e) => [e.action, e.todo.title]),
    [["snapshot", "C"]],
  );
  await assert.rejects(Array.fromAsync(client.watchTodos({ pageSize: 101 })), { code: Code.InvalidArgument });
});

test("HTTP/2 bidirectional RPC authenticates and validates each message", async (t) => {
  const { app, client, audit } = await fixture(t, { http2Port: 0 });
  const transport = createConnectTransport({
    baseUrl: `http://127.0.0.1:${app.http2Port}/rpc`,
    httpVersion: "2",
    idleConnectionTimeoutMs: 200,
  });
  const node = createClients(transport)[service];
  async function* inputs(input) {
    yield input;
  }
  const create = { action: "create", ...body };
  await assert.rejects(Array.fromAsync(node.syncTodos(inputs(create))), { code: Code.Unauthenticated });
  await assert.rejects(Array.fromAsync(node.syncTodos(inputs({ action: "create" }), auth)), {
    code: Code.InvalidArgument,
  });
  const [event] = await Array.fromAsync(node.syncTodos(inputs(create), auth));
  assert.equal(event.action, "created");
  const id = event.todo.id;
  async function* commands() {
    yield { action: "update", todo: { id, title: "Changed" }, updateMask: { paths: ["title"] } };
    yield { action: "delete", id };
  }
  const result = await Array.fromAsync(node.syncTodos(commands(), auth));
  assert.deepEqual(
    result.map((e) => e.action),
    ["updated", "deleted"],
  );
  assert.equal(result[0].todo.title, "Changed");
  assert.equal((await client.listTodos({})).todos.length, 0);
  assert.deepEqual(await Array.fromAsync(node.syncTodos((async function* () {})(), auth)), []);
  assertAudit(audit, "SyncTodos", [Code.Unauthenticated, Code.InvalidArgument, 0, 0, 0]);
});

test("file-backed SQLite survives a clean shutdown", async (t) => {
  const tmp = await mkdtemp(join(tmpdir(), "sf-todo-"));
  t.after(() => rm(tmp, { recursive: true, force: true }));
  const database = join(tmp, "test.db");
  const app = await startServer({ port: 0, database, token: "test", permissions, audit: () => {} });
  try {
    const client = createBrowserClients({ baseUrl: `http://127.0.0.1:${app.port}/rpc` })[service];
    await client.createTodo(body, auth);
  } finally {
    await app.close();
  }
  const { client } = await fixture(t, { database });
  assert.equal((await client.listTodos({})).todos[0].title, "Plan");
});
