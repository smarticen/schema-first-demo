import { create } from "@bufbuild/protobuf";
import { CountSchema } from "../../src/gen/invoice/v1/invoice_pb.js";
import type { Commands, Outputs } from "../gen/cells.js";
import { events, held, release } from "../observe.js";

type Service = "invoice.v1.ReadService";
export async function handle({ requestId, units }: Commands[Service]): Promise<Outputs[Service]> {
  events.push(["enter", requestId, 0, units]);
  // Deliberately reverse the first two requests compared with the Go run.
  if (requestId === 12) {
    held.release();
    await release.wait;
  }
  return create(CountSchema, { requestId, count: requestId === 16 ? 0 : units + 1 });
}
