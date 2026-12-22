import { setup } from "xstate";
import type { ReviewEvent } from "./gen/ts/review/v1/review_pb.js";

type Action = Exclude<ReviewEvent["action"], { case: undefined }>;
type Event = { [K in Action["case"]]: {
  type: K;
  payload: Extract<Action, { case: K }>["value"];
}}[Action["case"]];

export const review = setup({
  types: { events: {} as Event },
}).createMachine({
  initial: "draft",
  states: {
    draft: { on: { submit: "pending" } },
    pending: {
      on: {
        approve: "approved",
        reject: {
          guard: ({ event }) => event.payload.reason.trim().length > 0,
          target: "rejected",
        },
      },
    },
    approved: { type: "final" },
    rejected: { type: "final" },
  },
});

export function toEvent({ action }: ReviewEvent): Event {
  switch (action.case) {
    case "submit": return { type: action.case, payload: action.value };
    case "approve": return { type: action.case, payload: action.value };
    case "reject": return { type: action.case, payload: action.value };
    case undefined: throw new Error("missing or unknown review action");
    default: return action satisfies never;
  }
}
