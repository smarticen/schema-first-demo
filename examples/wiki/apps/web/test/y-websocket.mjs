// This test intentionally uses the unmodified npm provider, independent of
// the UI. The only customization is the cookie a browser sends automatically.
import { WebsocketProvider } from "y-websocket";
import * as Y from "yjs";
import WebSocket from "ws";
import { createInterface } from "node:readline";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";

const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]();
const next = async () => JSON.parse((await lines.next()).value);
const { endpoint, room, owner, editor } = await next();

const wait = async (what, test) => {
  const end = Date.now() + 20000;
  while (!test()) {
    if (Date.now() > end) throw Error(what);
    await delay(25);
  }
};
function join(token, name) {
  const doc = new Y.Doc();
  const frames = [];
  class CookieSocket extends WebSocket {
    constructor(url, protocols) {
      super(url, protocols, { headers: { Cookie: "wiki_session=" + token } });
      this.on("message", (bytes) => frames.push(Buffer.from(bytes)));
    }
  }
  const provider = new WebsocketProvider(endpoint, room, doc, {
    WebSocketPolyfill: CookieSocket,
    disableBc: true,
  });
  provider.awareness.setLocalState({ user: { name } });
  // An independent root insertion may sort ahead of the original block.
  let original;
  return {
    doc,
    provider,
    frames,
    text: () => (original ??= doc.getArray("blocks").get(0)?.get("text")),
  };
}
const a = join(owner, "Alice"),
  b = join(editor, "Bob");
const ready = () => a.provider.synced && b.provider.synced;
await wait("standard sync handshake", ready);
await wait("awareness", () =>
  [...a.provider.awareness.getStates().values()].some(
    (v) => v.user?.name === "Bob",
  ),
);
assert.equal(a.text().toString(), "原稿🌙");
b.provider.disconnect();
b.text().insert(b.text().length, "乙");
a.text().insert(0, "甲");
b.provider.connect();
await wait(
  "concurrent merge on reconnect",
  () => ready() && [a, b].every((p) => p.text().toString() === "甲原稿🌙乙"),
);
let delta;
a.doc.once("update", (bytes) => (delta = bytes));
a.text().delete(1, 1);
await wait(
  "delete has been broadcast",
  () => b.text().toString() === "甲稿🌙乙",
);
// A new peer joins the still-live room after a deletion. Its first
// handshake must include the delete set without leaking the deleted bytes.
const removed = "RETIRED_TEXT_347";
a.text().insert(1, removed);
await wait("temporary text arrived", () =>
  b.text().toString().includes(removed),
);
let deletion;
a.doc.once("update", (bytes) => (deletion = bytes));
a.text().delete(1, removed.length);
await wait(
  "temporary text deleted",
  () => b.text().toString() === "甲稿🌙乙",
);
const fresh = join(owner, "Fresh");
await wait(
  "fresh peer saw current state",
  () => fresh.provider.synced && fresh.text()?.toString() === "甲稿🌙乙",
);
assert(Y.snapshotContainsUpdate(Y.snapshot(fresh.doc), deletion));
assert(!fresh.frames.some((frame) => frame.includes(removed)));
fresh.provider.destroy();
fresh.doc.destroy();
console.log("persisted");
const { persisted } = await next();
const snap = Y.decodeSnapshot(Buffer.from(persisted, "base64"));
assert(Y.snapshotContainsUpdate(snap, delta), "deletion not persisted");
await wait(
  "server writes reach active peers",
  () => a.doc.getArray("blocks").length === 2,
);
b.provider.disconnect();
b.provider.connect();
await wait("read only reconnection", ready);
b.text().insert(0, "拒绝");
a.text().insert(0, "读");
await wait("viewer can receive", () => b.text().toString().includes("读"));
assert(!a.text().toString().includes("拒绝"), "read-only peer could write");
console.log("viewer");
await next();
b.provider.once("connection-close", () =>
  queueMicrotask(() => b.provider.disconnect()),
);
a.text().insert(0, "新");
await wait("revoked socket closed", () => !b.provider.wsconnected);
assert(!b.text().toString().includes("新"), "revoked peer received an update");
a.provider.destroy();
b.provider.destroy();
a.doc.destroy();
b.doc.destroy();
process.exit(0);
