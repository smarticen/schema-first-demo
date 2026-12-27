import { workerData } from "piscina";
import { type Arena, compute, type Ref } from "./arena.js";

export default function kernel(ref: Ref) {
  compute(workerData as Arena, ref);
}
