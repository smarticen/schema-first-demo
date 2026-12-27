import assert from "node:assert/strict";
import { setImmediate as tick } from "node:timers/promises";
import { Code } from "@connectrpc/connect";
import { pause } from "./.build/server/cells/frames.v1.FramesCollectService.js";
import { openCells } from "./.build/server/gen/cells.js";

const budget = 3 * 32 + 2 + 4 + 1;
for (let trial = 0; trial < 10; trial++) {
  const release = pause();
  const pipeline = openCells()["frames.v1.FramesDecodeService"];
  const outcomes = Array.from({ length: budget + 1 }, (_, slot) =>
    pipeline.send({ slot, generation: 1n, length: 1 }).then(
      (value) => ({ value }),
      (error) => ({ error }),
    ),
  );
  // Queue transfers between these kernels use promises. Once the ready
  // jobs finish, the final producer must still be waiting for admission.
  await tick();
  const closed = pipeline.close(5000);
  release();
  await closed;
  const replies = await Promise.all(outcomes);
  assert.equal(replies[budget].error?.code, Code.Unavailable);
  for (let i = 0; i < budget; i++) {
    assert.equal(replies[i].error, undefined);
    assert.equal(replies[i].value.slot, i);
    assert.equal(replies[i].value.generation, 1n);
  }
}
console.log("Node: 103 accepted, blocked offer 104 rejected at close, 103 unique receipts after drain (10/10)");
