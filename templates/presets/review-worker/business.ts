import type { Reject } from "./gen/ts/review/v1/review_pb.js";

export const hasReason = (payload: Reject) => payload.reason.trim().length > 0;

export async function normalize(value: string) {
  return value.trim().toUpperCase();
}

export async function stamp(value: string) {
  return "checked:" + value;
}

export const increment = (count: number, _payload: unknown) => count + 1;
export const double = (count: number, _payload: unknown) => count * 2;
export const clear = (_count: number, _payload: unknown) => 0;
