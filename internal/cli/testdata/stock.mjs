import assert from "node:assert/strict";
import { Code } from "@connectrpc/connect";
import { startServer } from "./.build/server/app.js";
import { openServices } from "./.build/server/gen/registry.js";
import { createBrowserClients, services } from "./.build/src/gen/sdk.js";

assert.ok(!Object.hasOwn(services, "stock.v1.SecretService"));
assert.ok(!Object.hasOwn(services, "mailbox.v1.MailboxService"));
const { cells, close } = await openServices({ database: ":memory:" });
const mailbox = cells["mailbox.v1.MailboxService"];
try {
  const buckets = cells["buckets.v1.BucketsService"];
  const pricing = cells["pricing.v1.PricingService"];
  const batch = Array.from({ length: 64 }, (_, i) => BigInt(i + 1));
  for (const worker of [mailbox, buckets]) {
    const values = await Promise.all(batch.map(() => worker.send({ key: "a", value: 1n })));
    assert.deepEqual(values.map((state) => state.value), batch);
  }
  const values = await Promise.all(batch.map((value) => pricing.send({ key: "a", value })));
  assert.deepEqual(values.map((state) => state.value), batch.map((value) => value * 2n));
} finally {
  await close();
}
await assert.rejects(mailbox.send({ key: "a", value: 1n }), { code: Code.Unavailable });
const server = await startServer({ database: ":memory:", port: 0 });
try {
  const api = createBrowserClients({ baseUrl: "http://127.0.0.1:" + server.port + "/rpc" })["stock.v1.StockService"];
  for (const request of [{}, { id: "a", locations: [{}] }, { id: "b", aliases: { a: {} } }]) {
    await assert.rejects(api.getStock(request), { code: Code.InvalidArgument });
  }
  const result = await api.getStock({ id: "item-1", locations: [{ code: "east" }] });
  assert.equal(result.id, "item-1");
  assert.equal(result.quantity, 42n);
  await assert.rejects(api.updateStock(result), { code: Code.Unauthenticated });
  await assert.rejects(api.watchStock({ id: "item-1" })[Symbol.asyncIterator]().next(), { code: Code.Unimplemented });
} finally {
  await server.close();
}
