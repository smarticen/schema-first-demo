import type { Commands } from "./gen/cells.js";

export const slots = 64;
export const width = 256;
export const pixels = width * width;
export type Ref = Pick<Commands["pipeline.v1.InspectService"], "slot" | "generation" | "offset" | "length">;

export function color(i: number) {
  return (((Math.floor(i / pixels) * 4) << 24) | (((i * 40503) & 65535) << 8) | 255) >>> 0;
}

// Only the owner allocates storage. Piscina's workerData shares these same
// buffers with all workers once, before any frame can enter the queue.
export function makeArena() {
  const rgba = new Uint32Array(new SharedArrayBuffer(slots * pixels * 4));
  for (let i = 0; i < rgba.length; i++) rgba[i] = color(i);
  const passes = Number(process.env.PIPELINE_PASSES);
  if (!Number.isSafeInteger(passes) || passes < 0) throw new Error("invalid PIPELINE_PASSES");
  return {
    passes,
    rgba,
    gray: new Uint8Array(new SharedArrayBuffer(slots * pixels)),
    scratch: new Uint8Array(new SharedArrayBuffer(slots * pixels)),
    epoch: new BigUint64Array(new SharedArrayBuffer(slots * 8)),
    written: new BigUint64Array(new SharedArrayBuffer(slots * 8)),
    sums: new Uint32Array(new SharedArrayBuffer(slots * 4)),
  };
}
export type Arena = ReturnType<typeof makeArena>;

export function inspect(a: Arena, { slot, generation, offset, length }: Ref) {
  if (
    !Number.isInteger(slot) ||
    slot < 0 ||
    slot >= slots ||
    !Number.isInteger(offset) ||
    offset < 0 ||
    offset >= pixels ||
    !Number.isInteger(length) ||
    length <= 0 ||
    length > pixels - offset
  )
    throw new RangeError("invalid frame range");
  if (generation === 0n || Atomics.load(a.epoch, slot) !== generation) throw new Error("expired frame");
}

// The owner only reassociates a slot after all readers finish. One kernel
// owns its output range exclusively. Publish the generation after the bytes.
export function compute(a: Arena, ref: Ref) {
  inspect(a, ref);
  const { slot, offset, length } = ref;
  if (offset % width || length % width) throw new Error("incomplete scanline");
  const start = slot * pixels + offset;
  const end = start + length;
  let src = a.passes % 2 ? a.scratch : a.gray;
  let dst = a.passes % 2 ? a.gray : a.scratch;
  for (let i = start; i < end; i++) {
    const p = a.rgba[i] as number;
    src[i] = (77 * (p >>> 24) + 150 * ((p >>> 16) & 255) + 29 * ((p >>> 8) & 255)) >>> 8;
  }
  // Fixed border, five-tap blur. Swap views without allocating frame buffers.
  for (let pass = 0; pass < a.passes; pass++) {
    dst.set(src.subarray(start, start + width), start);
    dst.set(src.subarray(end - width, end), end - width);
    for (let row = start + width; row < end - width; row += width) {
      dst[row] = src[row] as number;
      dst[row + width - 1] = src[row + width - 1] as number;
      for (let i = row + 1; i < row + width - 1; i++) {
        const v =
          4 * (src[i] as number) +
          (src[i - 1] as number) +
          (src[i + 1] as number) +
          (src[i - width] as number) +
          (src[i + width] as number);
        dst[i] = (v + 4) >>> 3;
      }
    }
    const prev = src;
    src = dst;
    dst = prev;
  }
  let sum = 0;
  for (let i = start; i < end; i++) sum += a.gray[i] as number;
  a.sums[slot] = sum;
  Atomics.store(a.written, slot, ref.generation);
}
