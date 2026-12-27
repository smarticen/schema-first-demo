import type { CellContext, Commands, Outputs } from "../gen/cells.js";

type Command = Commands["frames.v1.FramesCollectService"];
type Output = Outputs["frames.v1.FramesCollectService"];

// A test-only kernel. Arm the gate before opening each fresh pipeline.
let wait: Promise<void> = Promise.resolve();
export function pause() {
  let release!: () => void;
  wait = new Promise<void>((resolve) => { release = resolve; });
  return release;
}

export async function handle(command: Command, context: CellContext): Promise<Output> {
  await wait;
  context.signal.throwIfAborted();
  return command;
}
