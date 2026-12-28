import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { create, fromJson } from "@bufbuild/protobuf";
import { TimestampSchema } from "@bufbuild/protobuf/wkt";
import { Code, createContextValues } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";
import { startServer } from "../.build/server/app.js";
import { config } from "../.build/server/config.js";
import { deadlineKey } from "../.build/server/policy.js";
import { openResource } from "../.build/server/resource.js";
import { example, instant, standalone as resource, sample } from "./fixtures.mjs";

const { schema: ResourceSchema, client: resourceClient } = resource;
const input = example(resource);
const values = {
  string: "O'Hare",
  bool: true,
  int32: -2147483648,
  int64: -(1n << 63n),
  uint32: 4294967295,
  uint64: (1n << 64n) - 1n,
  float: 1.5,
  double: -0.125,
  timestamp: fromJson(TimestampSchema, instant),
};
const defaults = create(ResourceSchema);
const auth = { headers: { authorization: "Bearer test" } };

function context() {
  return { signal: new AbortController().signal, values: createContextValues() };
}

test("Connect enforces access and idempotency, preserves disjoint patches and hides soft deletes", async (t) => {
  const app = await startServer({
    database: ":memory:",
    port: 0,
    token: "test",
    credentialService: config.credentialService,
    permissions: [...config.credentialService.values()].flat(),
    audit: () => {},
  });
  t.after(app.close);
  const baseUrl = `http://127.0.0.1:${app.port}/rpc`;
  const api = resourceClient(createConnectTransport({ baseUrl, httpVersion: "1.1" }));
  await assert.rejects(api.list(), { code: Code.Unauthenticated });
  assert.equal((await api.list("", auth)).items.length, 0);

  const options = { headers: { ...auth.headers, "Idempotency-Key": "first" } };
  const created = await api.create(input, options);
  assert.ok(created.id);
  assert.equal((await api.create(input, options)).id, created.id);
  assert.equal((await api.list("", auth)).items.length, 1);
  const stored = await api.get(created.id, auth);
  for (const f of resource.fields) {
    assert.deepEqual(stored[f.localName], (f.outputOnly ? defaults : input)[f.localName]);
  }

  const identity = { id: created.id };
  await assert.rejects(api.update(identity, ["created_at"], auth), { code: Code.InvalidArgument });
  const patches = resource.fields.filter((f) => !f.outputOnly && !f.immutable && !f.reference).slice(0, 2);
  const changed = (f) =>
    sample(resource, f, f.kind === "string" ? "Updated" : (f.required ? input : defaults)[f.localName], true);
  await Promise.all(
    patches.map((f) => api.update({ ...identity, [f.localName]: changed(f) }, [f.name], auth)),
  );
  const saved = await api.get(created.id, auth);
  for (const f of resource.fields) {
    assert.deepEqual(saved[f.localName], patches.includes(f) ? changed(f) : stored[f.localName]);
  }
  await api.remove(created.id, auth);
  await assert.rejects(api.get(created.id, auth), { code: Code.NotFound });
  await assert.rejects(api.remove(created.id, auth), { code: Code.NotFound });
  assert.equal((await api.list("", auth)).items.length, 0);
});

test("SQLite validates pagination and deadlines, drains writes and rejects schema drift", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "sf-resource-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const database = join(dir, "records.db");
  const records = await openResource(`sqlite:${database}`, ResourceSchema);
  const ctx = context();
  const request = { pageSize: 1, pageToken: "", orderBy: "id", filter: "" };
  let retained;
  try {
    const expired = context();
    expired.values.set(deadlineKey, Date.now() - 1);
    await assert.rejects(records.create(expired, defaults), { code: Code.DeadlineExceeded });
    const populated = await records.create(ctx, create(ResourceSchema, example(resource, values)));
    await records.create(ctx, defaults);
    for (const f of resource.fields) {
      if (f.outputOnly || f.reference) continue;
      const value = f.kind === "timestamp" ? instant : values[f.kind];
      const literal = typeof value === "string" ? JSON.stringify(value) : String(value);
      const result = records.list(ctx, { ...request, filter: `${f.name} = ${literal}` });
      if (f.filterable) {
        const page = await result;
        assert.equal(page.rows[0].id, populated.id);
        assert.equal(page.nextPageToken, "");
      } else {
        await assert.rejects(result, { code: Code.InvalidArgument });
      }
      const sorted = records.list(ctx, { ...request, orderBy: f.name });
      if (f.sortable) assert.equal((await sorted).rows.length, 1);
      else await assert.rejects(sorted, { code: Code.InvalidArgument });
    }
    const first = await records.list(ctx, request);
    assert.ok(first.nextPageToken);
    const next = { ...request, pageToken: first.nextPageToken };
    const second = await records.list(ctx, next);
    assert.equal(second.nextPageToken, "");
    assert.ok(first.rows[0].id < second.rows[0].id);
    const selected = [first.rows[0].id, second.rows[0].id].map((id) => `id = "${id}"`);
    const pair = await records.list(ctx, { ...request, pageSize: 20, filter: selected.join(" OR ") });
    assert.deepEqual(
      pair.rows.map((r) => r.id),
      [first.rows[0].id, second.rows[0].id],
    );
    const single = await records.list(ctx, { ...request, filter: selected[1] });
    assert.deepEqual(
      single.rows.map((r) => r.id),
      [second.rows[0].id],
    );
    for (const query of [
      { ...next, orderBy: "id desc" },
      { ...request, filter: "id = 1 OR 1=1" },
      { ...request, filter: selected[0] + " OR status = 2" },
      { ...request, filter: Array(101).fill(selected[0]).join(" OR ") },
      { ...request, orderBy: "id; DROP TABLE records" },
    ]) {
      await assert.rejects(records.list(ctx, query), { code: Code.InvalidArgument });
    }
    const pending = records.remove(ctx, first.rows[0].id);
    await records.close();
    assert.equal((await pending).status, 2);
    retained = second.rows[0].id;
  } finally {
    await records.close();
  }

  const reopened = await openResource(`sqlite:${database}`, ResourceSchema);
  try {
    const result = await reopened.list(ctx, request);
    assert.equal(result.rows[0].id, retained);
    assert.equal(result.nextPageToken, "");
  } finally {
    await reopened.close();
  }
  const db = new DatabaseSync(database);
  try {
    db.exec(`ALTER TABLE "${resource.table}" ADD COLUMN "_extra" TEXT`);
  } finally {
    db.close();
  }
  await assert.rejects(openResource(`sqlite:${database}`, ResourceSchema), /schema mismatch/);
});
