import assert from "node:assert/strict";
import { crc32 } from "node:zlib";
import { color, pixels, type Ref, slots, width } from "./arena.js";
import { openCells } from "./gen/cells.js";
import { check, closePool, convert, direct, frames, meters, publish, published } from "./owner.js";

const rounds = Number(process.env.PIPELINE_ROUNDS);
assert.ok(Number.isSafeInteger(rounds) && rounds >= 1);
const cells = openCells();
const input = cells["pipeline.v1.InspectService"];
const modes = ["direct", "parallel", "pipeline"] as const;
const lanes = { direct: 1, parallel: 4, pipeline: slots };
const limits = { inspect: 2, compute: 4, publish: 1 };
const stages = ["inspect", "compute", "publish"] as const;
let generation = 2n;
const reference = new Uint32Array(slots);

async function checkRejections() {
  const deadline = AbortSignal.timeout(45_000);
  Atomics.store(frames.epoch, 0, generation);
  const ref = { slot: 0, generation, offset: 0, length: pixels };
  await assert.rejects(input.send({ ...ref, generation: 1n }, deadline), /expired frame/);
  await assert.rejects(input.send({ ...ref, slot: slots }, deadline), /invalid frame range/);
  await assert.rejects(
    input.send({ ...ref, offset: 1, length: 0xffffffff }, deadline),
    /invalid frame range/,
  );
  await assert.rejects(input.send({ ...ref, offset: width, length: 1 }, deadline), /incomplete scanline/);
  assert.equal(meters.compute.calls, 1);
  assert.equal(meters.publish.calls, 0);
  frames.gray.fill(255, width - 1, 2 * width + 1);
  await input.send({ ...ref, offset: width, length: width }, deadline);
  assert.equal(frames.gray[width - 1], 255);
  assert.equal(frames.gray[width], 32);
  assert.equal(frames.gray[2 * width - 1], 144);
  assert.equal(frames.gray[2 * width], 255);
}

async function run(mode: (typeof modes)[number], count: number, calibrate = false) {
  const signal = AbortSignal.timeout(45_000);
  const expires = performance.now() + 45_000;
  const base = generation;
  generation += BigInt(count);
  for (const meter of Object.values(meters)) {
    meter.calls = 0;
    meter.peak = 0;
  }

  // A lane retains its own slots across rounds. In pipeline mode each slot
  // can issue its next lease immediately after checking the prior receipt.
  async function lane(first: number) {
    let total = 0;
    for (let turn = 1; turn <= count; turn++) {
      const epoch = base + BigInt(turn);
      for (let slot = first; slot < slots; slot += lanes[mode]) {
        Atomics.store(frames.epoch, slot, epoch);
        const ref: Ref = { slot, generation: epoch, offset: 0, length: pixels };
        let out: Ref;
        if (mode === "pipeline") {
          out = await input.send(ref, signal);
        } else {
          const inspected = check(ref, signal);
          const computed = mode === "direct" ? direct(inspected, signal) : await convert(inspected, signal);
          out = publish(computed, signal);
        }
        assert.equal(out.slot, slot);
        assert.equal(out.generation, epoch);
        assert.equal(out.offset, 0);
        assert.equal(out.length, pixels);
        assert.equal(Atomics.load(frames.written, slot), epoch);
        assert.equal(published[slot], epoch);
        const sum = frames.sums[slot] as number;
        if (calibrate) reference[slot] = sum;
        // 29*blue spans every residue modulo 256 for each green level.
        const expected = frames.passes === 0 ? 256 * 77 * 4 * slot + 178 * 32640 : reference[slot];
        assert.equal(sum, expected);
        total += sum;
        // The synchronous direct loop does not yield to timer callbacks.
        if (performance.now() >= expires) throw new Error(`${mode} timed out`);
      }
    }
    return total;
  }

  // Join only at the end of the mode, including any other outstanding readers
  // when one lane fails. No unbounded backlog of future submissions.
  const jobs = Array.from({ length: lanes[mode] }, (_, i) => lane(i));
  let checksum = 0;
  for (const result of await Promise.allSettled(jobs)) {
    if (result.status === "rejected") throw result.reason;
    checksum += result.value;
  }
  for (const stage of stages) {
    const { active, peak, calls } = meters[stage];
    assert.equal(active, 0);
    assert.equal(calls, count * slots);
    const limit = mode === "pipeline" ? limits[stage] : lanes[mode];
    assert.ok(peak >= 1 && peak <= limit);
  }
  return checksum;
}

try {
  await checkRejections();
  let digest: number | undefined;
  // Warm all modes, including both uses of the same Piscina worker pool,
  // before timing any mode. Never reuse output bytes left by the warm-up.
  for (const mode of modes) {
    frames.gray.fill(0);
    frames.scratch.fill(0);
    await run(mode, 1, mode === "direct");
    const got = crc32(frames.gray);
    digest ??= got;
    assert.equal(got, digest);
  }
  for (const mode of modes) {
    frames.gray.fill(0);
    frames.scratch.fill(0);
    const start = performance.now();
    const checksum = await run(mode, rounds);
    const elapsed = performance.now() - start;
    const items = slots * pixels * rounds;
    const bytes = items * 4;
    const rate = bytes / (1 << 20) / (elapsed / 1000);
    const got = crc32(frames.gray);
    assert.equal(got, digest);
    console.log(
      `resident target=typescript mode=${mode} items=${items} bytes=${bytes} checksum=${checksum}` +
        ` crc32=${got} elapsed_ms=${elapsed.toFixed(3)} MiB_s=${rate.toFixed(2)}`,
    );
    for (let i = 0; i < frames.rgba.length; i++) {
      if (frames.rgba[i] !== color(i)) throw new Error(`input pixel ${i} changed`);
    }
  }
  const peaks = stages.map((s) => `${s}=${meters[s].peak}/${limits[s]}`);
  console.log("peak target=typescript", ...peaks);
} finally {
  try {
    await Promise.all(Object.values(cells).map((cell) => cell.close()));
  } finally {
    await closePool();
  }
}
