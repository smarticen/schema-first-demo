import type { CellContext, Commands, Outputs } from "../gen/cells.js";
import { convert } from "../owner.js";

type Command = Commands["pipeline.v1.ComputeService"];
type Output = Outputs["pipeline.v1.ComputeService"];

export function handle(command: Command, context: CellContext): Promise<Output> {
  return convert(command, context.signal);
}
