import assert from "node:assert/strict";
import { test } from "node:test";
import { create } from "@bufbuild/protobuf";
import { Code, createContextValues } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";
import { startServer } from "../.build/server/app.js";
import { config } from "../.build/server/config.js";
import { driver, tables } from "../.build/server/gen/resource_sql.js";
import { deadlineKey } from "../.build/server/policy.js";
import { openResource } from "../.build/server/resource.js";
import { resources } from "../.build/src/gen/resource.js";
import { example, sample, standalone } from "./fixtures.mjs";

const auth = { headers: { Authorization: "Bearer test" } };
const createOptions = () => ({ headers: { ...auth.headers, "Idempotency-Key": crypto.randomUUID() } });
const reason = (code, name) => (error) =>
  error.code === code && error.metadata.get("X-Error-Reason") === name;

async function references(t, database) {
  const app = await startServer({
    credentialService: config.credentialService,
    permissions: [...config.credentialService.values()].flat(),
    token: "test",
    database,
    port: 0,
    local: true,
    audit() {},
  });
  t.after(app.close);
  const transport = createConnectTransport({
    baseUrl: `http://127.0.0.1:${app.port}/rpc`,
    httpVersion: "1.1",
  });
  const byName = new Map(resources.map((resource) => [resource.name, resource]));
  const records = new Map();
  for (const model of resources) {
    const page = await model.client(transport).list("", auth);
    assert.equal(page.items.length, 0, "Use a freshly migrated, disposable test database");
  }

  // Seed required parents first, including those declared after their children.
  async function seed(model) {
    if (records.has(model)) return records.get(model);
    const input = example(model);
    const api = model.client(transport);
    const links = model.fields.filter((f) => f.reference);
    for (const link of links) {
      const parent = byName.get(link.reference.name);
      assert.equal(parent.table, link.reference.table);
      if (link.required) input[link.localName] = (await seed(parent)).id;
    }
    for (const field of links) {
      const insert = (id) => api.create({ ...input, [field.localName]: id }, createOptions());
      if (field.required) await assert.rejects(insert(""), { code: Code.InvalidArgument });
      await assert.rejects(insert(crypto.randomUUID()), reason(Code.InvalidArgument, "REFERENCE_MISSING"));
    }
    let item = await api.create(input, createOptions());
    const { uniqueIndexes, storage } = tables.get(model.table);
    const scalarUnique = [...storage.values()].some((f) => f.unique);
    if (scalarUnique && !uniqueIndexes.length) {
      await assert.rejects(api.create(input, createOptions()), { code: Code.InvalidArgument });
    }
    // Isolate the relationship constraint from scalar uniqueness or an unset optional key.
    if (uniqueIndexes.length && links.every((f) => f.required) && !scalarUnique) {
      await assert.rejects(api.create(input, createOptions()), reason(Code.Aborted, "REFERENCE_DUPLICATE"));
      await api.remove(item.id, auth);
      item = await api.create(input, createOptions());
    }
    const read = await api.get(item.id, { headers: { "X-SF-Local": "1" } });
    assert.equal(read.$typeName, model.schema.typeName);
    assert.equal(read.id, item.id);
    records.set(model, item);
    return item;
  }
  for (const model of resources) await seed(model);

  for (const [model, item] of records) {
    const api = model.client(transport);
    for (const field of model.fields) {
      if (!field.reference || (field.immutable && !field.required)) continue;
      const parent = byName.get(field.reference.name);
      const target = records.get(parent);
      const assign = (id) => api.update({ id: item.id, [field.localName]: id }, [field.name], auth);
      if (!field.required) await assign(target.id);
      const page = await api.list("", auth, `${field.name} = "${target.id}"`);
      assert.deepEqual(
        page.items.map((row) => row.id),
        [item.id],
      );
      assert.equal(page.items[0][field.localName], target.id);
      if (parent !== model) {
        await assert.rejects(
          parent.client(transport).remove(target.id, auth),
          reason(Code.Aborted, "REFERENCE_IN_USE"),
        );
      }
      if (!field.immutable) {
        await assert.rejects(assign(crypto.randomUUID()), reason(Code.InvalidArgument, "REFERENCE_MISSING"));
        if (field.required) await assert.rejects(assign(""), { code: Code.InvalidArgument });
        else assert.equal((await assign(""))[field.localName], "");
      }
    }
  }
  return records;
}

test("all resource handlers share one database and enforce live references", (t) =>
  references(t, ":memory:"));

if (driver) {
  test("a missing or incompatible server URL cannot silently select a local file", async () => {
    await assert.rejects(openResource("", standalone.schema), /SF_DATABASE_URL/);
    await assert.rejects(openResource("invalid://localhost/wrong", standalone.schema), /SF_DATABASE_URL/);
  });
} else {
  test("SQLite uses one application file unless SF_DATABASE is set", async (t) => {
    const previous = process.env.SF_DATABASE;
    t.after(() => {
      if (previous === undefined) delete process.env.SF_DATABASE;
      else process.env.SF_DATABASE = previous;
    });
    delete process.env.SF_DATABASE;
    const defaults = await import("../.build/server/config.js?default");
    assert.equal(defaults.config.database, "../data/resources.db");
    process.env.SF_DATABASE = "custom.db";
    const explicit = await import("../.build/server/config.js?explicit");
    assert.equal(explicit.config.database, "custom.db");
  });
}

// Opt in only with a fresh test database. Never use the application or migration URL.
if (process.env.SF_TEST_DATABASE_URL) {
  test("remote transactions preserve references and concurrent masks, then drain the pool", async (t) => {
    const url = process.env.SF_TEST_DATABASE_URL;
    assert.ok(driver, "Generate this application with --db postgres or --db mysql");
    assert.ok(
      url.startsWith(`${driver.dialect}://`) ||
        (driver.dialect === "postgres" && url.startsWith("postgresql://")),
    );
    const rows = await references(t, url);
    const resource = standalone;
    const item = rows.get(resource);
    const records = await openResource(url, resource.schema);
    t.after(records.close);
    const context = () => ({ signal: new AbortController().signal, values: createContextValues() });
    const expired = context();
    expired.values.set(deadlineKey, Date.now() - 1);
    await assert.rejects(records.remove(expired, item.id), { code: Code.DeadlineExceeded });

    const patches = resource.fields.filter((f) => !f.outputOnly && !f.immutable && !f.reference).slice(0, 2);
    const expected = create(resource.schema, item);
    await Promise.all(
      patches.map(async (f) => {
        const value = sample(resource, f, f.kind === "string" ? "Updated" : item[f.localName], true);
        const patch = create(resource.schema, { id: item.id, [f.localName]: value });
        expected[f.localName] = value;
        await records.update(context(), patch, [f.name]);
      }),
    );
    const reads = Array.from({ length: 32 }, () => records.get(context(), item.id));
    const drain = records.close();
    await assert.rejects(records.get(context(), item.id), { code: Code.Unavailable });
    for (const row of await Promise.all(reads)) {
      for (const f of resource.fields) assert.deepEqual(row[f.localName], expected[f.localName]);
    }
    await drain;
  });
}
