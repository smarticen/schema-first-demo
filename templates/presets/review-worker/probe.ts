import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fromBinary } from "@bufbuild/protobuf";
import { createActor, toPromise } from "xstate";
import { ReviewEventSchema } from "./gen/ts/review/v1/review_pb.js";
import { inbox, review, toEvent, workflow } from "./gen/ts/workloads.js";

function message(name: string, id: string) {
  const msg = fromBinary(ReviewEventSchema, readFileSync("dist/" + name + ".pb"));
  msg.reviewId = id;
  return msg;
}

// Fixed stimuli. Neither the graph nor a second dispatcher lives here.
const machine = createActor(review).start();
machine.send(toEvent(message("submit", "A")));
machine.send(toEvent(message("approve", "A")));
console.log("machine", machine.getSnapshot().value);
machine.stop();

const job = createActor(workflow, { input: " demo " }).start();
console.log("workflow", await toPromise(job));

const parent = createActor(inbox).start();
function deliver(id: string, name: string) {
  parent.send({ type: "deliver", message: message(name, id) });
}
function child(id: string) {
  const actor = parent.getSnapshot().children["review:" + id];
  assert.ok(actor);
  return actor;
}
deliver("A", "submit");
const a = child("A");
const history = [a.getSnapshot().context];
a.subscribe(snapshot => history.push(snapshot.context));
deliver("B", "submit");
const b = child("B");
assert.notEqual(a, b);
const before = b.getSnapshot().context;
deliver("A", "approve");
deliver("A", "submit");
assert.equal(child("A"), a);
assert.equal(child("B"), b);
assert.equal(b.getSnapshot().context, before);
console.log("actors A=" + history.join(",") + " B=" + before);
parent.stop();
