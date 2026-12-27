import assert from "node:assert/strict";
import { Code } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { resource, resourceClient } from "./.build/src/gen/resource.js";

assert.equal(resource.name, "stock_item");
assert.equal(resource.title, "库存");
assert.equal(resource.fields[0].label, "名称");
assert.equal(resource.fields[0].required, true);
assert.equal(resource.fields[1].required, false);
assert.equal(resource.fields[3].localName, "releaseDate");
const code = (expected) => (error) => error.code === expected;
const api = resourceClient(createConnectTransport({
  baseUrl: process.env.SF_TEST_ORIGIN + "/rpc", defaultTimeoutMs: 5000, useBinaryFormat: true,
}));
const local = { headers: { "X-SF-Local": "1" } };
const opts = { headers: { ...local.headers, "Idempotency-Key": "first" } };
const count = 9007199254740993n;
const data = { label: "灯具", available: true, count };
await assert.rejects(api.list(), code(Code.Unauthenticated));
await assert.rejects(api.create(data), code(Code.Unauthenticated));
await assert.rejects(api.create(data, { headers: { ...local.headers, Origin: "https://other.invalid" } }), code(Code.Unauthenticated));
await assert.rejects(api.create({ available: true }, local), code(Code.InvalidArgument));
await assert.rejects(api.create({ ...data, count: -1n }, local), code(Code.InvalidArgument));
const created = await Promise.all(Array.from({ length: 6 }, () => api.create(data, opts)));
assert.equal(new Set(created.map((item) => item.id)).size, 1);
const { id } = created[0];
assert.ok(id);
assert.equal((await api.list("", local)).items.length, 1);
assert.equal((await api.get(id, local)).releaseDate, undefined);
await assert.rejects(api.update({ id, label: "valid" }, ["missing"], local), (error) => {
  assert.equal(error.code, Code.InvalidArgument);
  assert.equal(error.rawMessage, "");
  assert.equal(error.metadata.get("X-Error-Reason"), "STOCK_ITEM_INVALID_ARGUMENT");
  assert.equal(error.metadata.get("X-I18n-Key"), null);
  return true;
});
await assert.rejects(api.update({ id }, [], local), code(Code.InvalidArgument));
await assert.rejects(api.update({ id }, ["label"], local), code(Code.InvalidArgument));
await assert.rejects(api.update({ id }, ["*"], local), code(Code.InvalidArgument));
await assert.rejects(api.update({ available: true }, ["available"], local), code(Code.InvalidArgument));
await assert.rejects(api.update({ id, count: -1n }, ["count"], local), code(Code.InvalidArgument));
await assert.rejects(api.update({ id, label: "x".repeat(101) }, ["label"], local), code(Code.InvalidArgument));
const releaseDate = { seconds: 0n, nanos: 123456789 };
await Promise.all([
  api.update({ id, available: false }, ["available"], local),
  api.update({ id, releaseDate }, ["release_date"], local),
]);
const updated = await api.get(id, local);
assert.equal(updated.label, data.label);
assert.equal(updated.available, false);
assert.equal(updated.count, count);
assert.equal(updated.releaseDate.seconds, 0n);
assert.equal(updated.releaseDate.nanos, releaseDate.nanos);
await api.update({ id, count: 0n }, ["count", "release_date"], local);
const after = (await api.list("", local)).items[0];
assert.equal(after.count, 0n);
assert.equal(after.releaseDate, undefined);
await api.remove(id, local);
await assert.rejects(api.get(id, local), code(Code.NotFound));
assert.equal((await api.list("", local)).items.length, 0);
