import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { Code, ConnectError } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { resourceClient } from "./.build/src/gen/resource.js";

async function denied(call, code, reason, message, key = null) {
  await assert.rejects(call, (err) => {
    assert(err instanceof ConnectError);
    assert.equal(err.code, code, err.message);
    assert.equal(err.metadata.get("X-Error-Reason"), reason, err.message);
    assert.equal(err.rawMessage, message);
    assert.equal(err.metadata.get("X-I18n-Key"), key);
    return true;
  });
}

export async function exercise(baseUrl, sdk, go, signal) {
  const api = resourceClient(createConnectTransport({ baseUrl, useBinaryFormat: true, defaultTimeoutMs: 6000 }));
  const local = { signal, headers: { "X-SF-Local": "1" } };
  const anonymous = (call) => denied(call, Code.Unauthenticated, "UNAUTHENTICATED", "authentication required");
  await anonymous(api.list("", { signal }));
  await anonymous(api.list("", { signal, headers: { ...local.headers, Origin: "https://other.invalid" } }));
  await anonymous(api.list("", { signal, headers: { ...local.headers, Authorization: "" } }));
  await anonymous(api.get("no", { signal }));
  await anonymous(api.create({}, { signal }));
  const invalid = (call, message) => denied(call, Code.InvalidArgument, "VALIDATOR", message);
  await invalid(api.create({}, local), "missing required field: stock_item.label");
  await invalid(api.get("no", local), "validation error: id: must be a valid UUID");
  await invalid(api.update({ id: "065df34c-9ba8-4082-938d-08565108e891", label: "valid" }, [], local),
    "validation error: stock_item.id and at least one update_mask path are required");

  const initial = {
    label: "跨语言", count: 9007199254740993n, available: true,
    releaseDate: { seconds: 1700000000n, nanos: 123456789 },
  };
  await invalid(api.create({ ...initial, count: -1n }, local),
    "validation error: stock_item.count: must be greater than or equal to 0");
  const key = sdk + "-repeat";
  let replays = 0;
  const write = {
    signal,
    headers: { ...local.headers, "Idempotency-Key": key },
    onHeader(h) { if (h.get("X-Idempotency-Replay") === "true") replays++; },
  };
  const rows = await Promise.all(Array.from({ length: 16 }, () => api.create(initial, write)));
  assert.equal(new Set(rows.map((r) => r.id)).size, 1);
  assert.equal(replays, 15);
  const { id } = rows[0];
  assert(id);
  await promisify(execFile)(go, [baseUrl, key, id], { signal, timeout: 10000 });
  await denied(api.create({ ...initial, label: "different" }, write),
    Code.AlreadyExists, "IDEMPOTENCY_CONFLICT", "idempotency key used for a different request");
  await denied(api.create(initial, { signal, headers: { ...local.headers, "Idempotency-Key": "a".repeat(257) } }),
    Code.InvalidArgument, "INVALID_IDEMPOTENCY_KEY", "idempotency key exceeds 256 bytes");
  await denied(api.update({ id, label: "ok" }, ["missing"], local),
    Code.InvalidArgument, "STOCK_ITEM_INVALID_ARGUMENT", "invalid stock_item argument", "err.stock_item.invalid_argument");

  const hits = [];
  const get = () => api.get(id, { ...local, onHeader: (h) => hits.push(h.get("X-Cache")) });
  const listing = await api.list("", local);
  assert.equal(listing.items.length, 1);
  for (const item of [rows[0], await get(), await get(), listing.items[0]]) {
    assert.equal(item.id, id);
    assert.equal(item.label, initial.label);
    assert.equal(item.count, initial.count);
    assert.equal(item.available, true);
    assert.equal(item.releaseDate.seconds, initial.releaseDate.seconds);
    assert.equal(item.releaseDate.nanos, initial.releaseDate.nanos);
    assert.equal(item.status, 1);
  }
  await api.update({ id, available: false, count: 0n }, ["available", "count", "release_date"], local);
  const after = await get();
  assert.deepEqual(hits, ["MISS", "HIT", "MISS"]);
  assert.equal(after.available, false);
  assert.equal(after.count, 0n);
  assert.equal(after.releaseDate, undefined);
  assert.equal(after.label, initial.label);
  assert.equal((await api.list("", local)).items[0].count, 0n);
  await api.remove(id, local);
  await denied(api.get(id, local), Code.NotFound, "STOCK_ITEM_NOT_FOUND", "stock_item not found",
    "err.stock_item.not_found");
  assert.equal((await api.list("", local)).items.length, 0);
}
