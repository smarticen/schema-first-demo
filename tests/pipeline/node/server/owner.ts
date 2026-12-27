import { Piscina } from "piscina";
import { type Arena, compute, inspect, makeArena, type Ref, slots } from "./arena.js";

export const frames = makeArena();
export const published = new BigUint64Array(slots);
export const meters = {
  inspect: { active: 0, peak: 0, calls: 0 },
  compute: { active: 0, peak: 0, calls: 0 },
  publish: { active: 0, peak: 0, calls: 0 },
};

let pool: Piscina<Ref, void> | undefined;

// Every mode enters the same counters. Synchronous kernels stay synchronous.
function enter(name: keyof typeof meters, signal: AbortSignal) {
  signal.throwIfAborted();
  const m = meters[name];
  m.calls++;
  m.active++;
  m.peak = Math.max(m.peak, m.active);
  return m;
}

function local(name: keyof typeof meters, run: (arena: Arena, ref: Ref) => void) {
  return <T extends Ref>(ref: T, signal: AbortSignal): T => {
    const m = enter(name, signal);
    try {
      run(frames, ref);
      return ref;
    } finally {
      m.active--;
    }
  };
}

export const check = local("inspect", inspect);
export const direct = local("compute", compute);
export const publish = local("publish", (a, ref) => {
  inspect(a, ref);
  const { slot, generation } = ref;
  if (Atomics.load(a.written, slot) !== generation || published[slot] === generation) {
    throw new Error("stale or duplicate completion");
  }
  published[slot] = generation;
});

export async function convert<T extends Ref>(ref: T, signal: AbortSignal): Promise<T> {
  const m = enter("compute", signal);
  try {
    pool ??= new Piscina<Ref, void>({
      filename: new URL("./worker.js", import.meta.url).href,
      workerData: frames,
      minThreads: 4,
      maxThreads: 4,
      maxQueue: 4,
    });
    // Wait for a running writer even on cancellation. The task contains the
    // four reference fields only, never a frame or Protobuf object.
    const { slot, generation, offset, length } = ref;
    await pool.run({ slot, generation, offset, length });
    signal.throwIfAborted();
    return ref;
  } finally {
    m.active--;
  }
}

export async function closePool() {
  await pool?.close();
}
