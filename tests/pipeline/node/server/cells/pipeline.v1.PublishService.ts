import type { CellContext, Commands, Outputs } from "../gen/cells.js";
import { publish } from "../owner.js";

type Command = Commands["pipeline.v1.PublishService"];
type Output = Outputs["pipeline.v1.PublishService"];

export function handle(command: Command, context: CellContext): Output {
  return publish(command, context.signal);
}
