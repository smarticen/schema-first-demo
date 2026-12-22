import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fromBinary } from "@bufbuild/protobuf";
import { createActor } from "xstate";
import { ReviewEventSchema } from "./gen/ts/review/v1/review_pb.js";
import { review, toEvent } from "./machine.js";

function read(name: string) {
  const msg = fromBinary(ReviewEventSchema, readFileSync("dist/" + name + ".pb"));
  assert.equal(msg.reviewId, "R-42");
  return toEvent(msg);
}

assert.throws(() => read("empty"), /missing or unknown/);
for (const decision of ["approve", "reject"]) {
  const actor = createActor(review).start();
  actor.send(read("approve"));
  assert.equal(actor.getSnapshot().value, "draft");
  actor.send(read("submit"));
  assert.equal(actor.getSnapshot().value, "pending");
  const invalid = read("reject");
  assert.equal(invalid.type, "reject");
  assert.equal(invalid.payload.reason, "缺少附件");
  invalid.payload.reason = " ";
  actor.send(invalid);
  assert.equal(actor.getSnapshot().value, "pending");
  actor.send(read(decision));
  const expected = decision === "approve" ? "approved" : "rejected";
  assert.equal(actor.getSnapshot().value, expected);
  assert.equal(actor.getSnapshot().status, "done");
  console.log("Go -> protobuf -> TS/XState R-42: draft -> pending ->", expected);
}
