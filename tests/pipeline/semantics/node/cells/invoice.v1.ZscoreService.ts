import type { Commands } from "../gen/cells.js";
import { gate } from "../observe.js";

export const running = gate();
export const release = gate();
export const stats = { entered: 0, active: 0, peak: 0 };

export async function handle(command: Commands["invoice.v1.ZscoreService"]) {
  stats.entered++;
  stats.peak = Math.max(stats.peak, ++stats.active);
  if (stats.active === 2) running.release();
  try {
    await release.wait;
    return command.units * command.weights[0]!;
  } finally {
    stats.active--;
  }
}
