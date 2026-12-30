import test from "node:test";
import assert from "node:assert/strict";
import { createVisit } from "../src/app/useViewDelivery";

test("Only the committed screen may publish a receipt", () => {
  const screen = createVisit();
  const notices: string[] = [];
  const show = screen.present((message: string) => notices.push(message));
  show("abandoned render");
  const close = screen.commit();
  assert.equal(screen.current(), true);
  show("current");
  close();
  assert.equal(screen.current(), false);
  show("closed dialog");
  assert.deepEqual(notices, ["current"]);
});

test("A → B → A keeps an old response out of the new visit", async () => {
  const effects: string[] = [];
  const deliver = (
    visit: ReturnType<typeof createVisit>,
    pending: Promise<string>,
  ) => pending.then(visit.present((message: string) => effects.push(message)));
  const first = createVisit();
  const leaveA = first.commit();
  let releaseA!: (result: string) => void;
  const old = deliver(
    first,
    new Promise<string>((resolve) => {
      releaseA = resolve;
    }),
  );
  leaveA();

  const other = createVisit();
  const leaveB = other.commit();
  await deliver(other, Promise.resolve("B"));
  const stale = deliver(other, Promise.resolve("late B"));
  leaveB();

  const returned = createVisit();
  const done = returned.commit();
  await deliver(returned, Promise.resolve("new A"));
  releaseA("late A");
  await Promise.all([old, stale]);
  done();
  assert.deepEqual(effects, ["B", "new A"]);
});
