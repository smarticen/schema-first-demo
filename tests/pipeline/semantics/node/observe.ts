// Shared only by the test harness and the application's typed callbacks.
type Event =
  | ["enter", number, number, number]
  | ["fail", number, number]
  | ["reply", number, "ok" | "failed" | "rejected" | "cancelled" | "invalid", number];

export const events: Event[] = [];
export const kernelFailure = new Error("price unavailable");

export function gate() {
  let release!: () => void;
  const wait = new Promise<void>((resolve) => { release = resolve; });
  return { wait, release };
}

export const held = gate();
export const release = gate();
export const reading = gate();
export const sawCancel = gate();
export const releaseReader = gate();
