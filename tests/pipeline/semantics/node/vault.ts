import { once } from "node:events";
import type { VaultCommand, VaultState } from "../src/gen/invoice/v1/invoice_pb.js";
import type { CellContext } from "./gen/cells.js";
import { gate } from "./observe.js";

export const declined = new Error("credit declined");

export function vault() {
  const held = gate();
  const shards: number[] = [];
  async function handle(cmd: VaultCommand, draft: VaultState, { signal, shard }: CellContext) {
    shards.push(shard);
    draft.credits += cmd.units;
    if (cmd.fail) {
      draft.journal[0] = 999; // A shallow draft would corrupt previously committed state.
      throw declined;
    }
    draft.journal.push(cmd.units);
    if (cmd.hold) {
      held.release();
      signal.throwIfAborted();
      await once(signal, "abort");
    }
    return draft;
  }
  return { handle, entered: held.wait, shards };
}
