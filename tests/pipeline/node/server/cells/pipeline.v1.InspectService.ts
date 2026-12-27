import type { CellContext, Commands, Outputs } from "../gen/cells.js";
import { check } from "../owner.js";

type Command = Commands["pipeline.v1.InspectService"];
type Output = Outputs["pipeline.v1.InspectService"];

export function handle(command: Command, context: CellContext): Output {
  return check(command, context.signal);
}
