import { once } from "node:events";
import { create } from "@bufbuild/protobuf";
import { SubtotalSchema } from "../../src/gen/invoice/v1/invoice_pb.js";
import type { CellContext, Commands, Outputs } from "../gen/cells.js";
import { events, kernelFailure, reading, releaseReader, sawCancel } from "../observe.js";

type Service = "invoice.v1.PriceService";
export async function handle(
  { requestId, count }: Commands[Service],
  { signal }: CellContext,
): Promise<Outputs[Service]> {
  events.push(["enter", requestId, 1, count]);
  if (requestId === 13) {
    events.push(["fail", requestId, 1]);
    throw kernelFailure;
  }
  if (requestId === 14) {
    reading.release();
    await once(signal, "abort");
    sawCancel.release();
    await releaseReader.wait;
  }
  return create(SubtotalSchema, { requestId, subtotal: requestId === 17 ? 0 : count * 2 });
}
