import assert from "node:assert/strict";
import { writeFile } from "node:fs/promises";
import { after, test } from "node:test";
import { setImmediate as tick } from "node:timers/promises";
import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { ZscoreCommandSchema } from "./.build/src/gen/invoice/v1/invoice_pb.js";
import * as score from "./.build/server/cells/invoice.v1.ZscoreService.js";
import * as vault from "./.build/server/cells/invoice.v1.VaultService.js";
import * as zone from "./.build/server/cells/invoice.v1.ZoneService.js";
import { declined } from "./.build/server/vault.js";
import { openCells } from "./.build/server/gen/cells.js";
import {
  events, held, kernelFailure, reading, release, releaseReader, sawCancel,
} from "./.build/server/observe.js";

const cells = openCells();
after(() => Promise.all(Object.values(cells).map((cell) => cell.close())));

test("invoice pipeline trace", { timeout: 10_000 }, async () => {
  assert.deepEqual(Object.keys(cells), [
    "invoice.v1.ReadService", "invoice.v1.VaultService", "invoice.v1.ZoneService", "invoice.v1.ZscoreService",
  ]);
  const pipeline = cells["invoice.v1.ReadService"];
  async function call(requestId, units, signal) {
    try {
      const reply = await pipeline.send({ requestId, units }, signal);
      assert.equal(reply.requestId, requestId);
      events.push(["reply", reply.requestId, "ok", reply.total]);
    } catch (error) {
      if (error === kernelFailure) events.push(["reply", requestId, "failed", 0]);
      else if (error === signal?.reason && signal?.aborted) events.push(["reply", requestId, "cancelled", 0]);
      else if (error instanceof ConnectError && error.code === Code.InvalidArgument) events.push(["reply", requestId, "invalid", 0]);
      else if (error instanceof ConnectError && error.code === Code.Unavailable) events.push(["reply", requestId, "rejected", 0]);
      else throw error;
    }
  }

  const second = call(12, 12);
  await held.wait;
  await call(11, 5);
  release.release();
  await second;
  await call(13, 3);

  const job = new AbortController();
  let returned = false;
  const active = call(14, 4, job.signal).finally(() => { returned = true; });
  await reading.wait;
  job.abort();
  await sawCancel.wait;
  await tick();
  assert.equal(returned, false, "returned while the price kernel still held its input");
  releaseReader.release();
  await active;
  await call(15, 0);
  await call(16, 6);
  await call(17, 7);
  await call(18, 8);
  await call(19, 9, job.signal);
  await call(20, 10);
  await pipeline.close();
  await call(21, 11);
  await writeFile(process.env.SF_TRACE_FILE, JSON.stringify(events));
});

test("standalone operator snapshots input, sheds excess work and drains", { timeout: 10_000 }, async () => {
  const stage = cells["invoice.v1.ZscoreService"];
  const code = (wanted) => (e) => e instanceof ConnectError && e.code === wanted;
  await assert.rejects(stage.send({ weights: [1] }), code(Code.InvalidArgument));
  await assert.rejects(stage.send({ units: 1 }), code(Code.InvalidArgument));
  assert.equal(score.stats.entered, 0);

  const input = create(ZscoreCommandSchema, { units: 2, weights: [3] });
  const first = stage.send(input);
  const second = stage.send({ units: 3, weights: [4] });
  await score.running.wait;
  const queued = stage.send({ units: 4, weights: [5] });
  input.units = 99;
  input.weights[0] = 99;
  let closing;
  try {
    await assert.rejects(stage.send({ units: 5, weights: [6] }), code(Code.ResourceExhausted));
    assert.deepEqual(score.stats, { entered: 2, active: 2, peak: 2 });
    closing = stage.close();
    await assert.rejects(stage.send(input), code(Code.Unavailable));
  } finally {
    score.release.release();
  }
  await closing;
  assert.deepEqual(await Promise.all([first, second, queued]), [6, 12, 20]);
  assert.deepEqual(score.stats, { entered: 3, active: 0, peak: 2 });
});

// UTF-8 FNV-1a modulo 4 places "雪🌊" and "c" on shard 2, "雪" on shard 1.
for (const [name, probe] of [["Vault", vault], ["Zone", zone]]) {
  test(name + " mailbox", { timeout: 10_000 }, async () => {
    const box = cells["invoice.v1." + name + "Service"];
    const sharded = name === "Zone";
    const key = "雪🌊";
    const code = (wanted) => (e) => e instanceof ConnectError && e.code === wanted;
    const receipts = [];
    // Observe when the client reads the promise, before mutating any snapshot.
    async function observe(pending, signal) {
      try {
        const state = await pending;
        receipts.push([0, state.credits, [...state.journal]]);
        return state;
      } catch (error) {
        let status;
        if (code(Code.InvalidArgument)(error)) status = 1;
        else if (error === declined) status = 2;
        else if (signal?.aborted && error === signal.reason) status = 3;
        else if (code(Code.ResourceExhausted)(error)) status = 4;
        else if (code(Code.Unavailable)(error)) status = 5;
        else throw error;
        receipts.push([status, 0, []]);
        throw error;
      }
    }
    const send = (units, fields) => observe(box.send({ accountKey: key, units, ...fields }));
    function check(state, journal) {
      assert.deepEqual(state.journal, journal);
      assert.equal(state.credits, journal.reduce((a, b) => a + b));
    }

    const reply = await send(2);
    check(reply, [2]);
    reply.credits = 99;
    reply.journal[0] = 99;
    check(await send(3), [2, 3]);
    await assert.rejects(send(0), code(Code.InvalidArgument));
    assert.equal(probe.shards.length, 2, "invalid input reached the actor");
    await assert.rejects(send(4, { fail: true }), (e) => e === declined);
    await assert.rejects(send(1000), code(Code.InvalidArgument));

    const job = new AbortController();
    const active = box.send({ accountKey: key, units: 16, hold: true }, job.signal);
    await probe.entered;
    const queued = box.send({ accountKey: "c", units: 7 });
    if (sharded) {
      await assert.rejects(send(7, { accountKey: "c" }), code(Code.ResourceExhausted));
      check(await send(11, { accountKey: "雪" }), [11]); // another shard stays live
    }
    await tick();
    assert.deepEqual(probe.shards, sharded ? [2, 2, 2, 2, 2, 1] : [0, 0, 0, 0, 0]);
    job.abort();
    await assert.rejects(observe(active, job.signal), (e) => e === job.signal.reason);
    check(await observe(queued), [2, 3, 7]);
    if (!sharded) check(await send(11, { accountKey: "雪" }), [2, 3, 7, 11]);
    check(await send(1), sharded ? [2, 3, 7, 1] : [2, 3, 7, 11, 1]);

    await box.close();
    await assert.rejects(send(1), code(Code.Unavailable));
    assert.equal(probe.shards.length, 8);
    await writeFile(process.env.SF_TRACE_FILE + "." + name, JSON.stringify(receipts));
  });
}
