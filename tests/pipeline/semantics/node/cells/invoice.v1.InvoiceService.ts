import { create } from "@bufbuild/protobuf";
import { TotalSchema } from "../../src/gen/invoice/v1/invoice_pb.js";
import type { Commands, Outputs } from "../gen/cells.js";
import { events } from "../observe.js";

type Service = "invoice.v1.InvoiceService";
export function handle({ requestId, subtotal }: Commands[Service]): Outputs[Service] {
  events.push(["enter", requestId, 2, subtotal]);
  return create(TotalSchema, { requestId, total: requestId === 18 ? 0 : subtotal + 3 });
}
