import test from "node:test";
import assert from "node:assert/strict";
import * as Y from "yjs";
import { connect, position } from "../src/collaboration.js";

test("live handshake, relative cursors and replay until ack", (t) => {
  const sockets = [];
  class Socket {
    static OPEN = 1;
    readyState = 1;
    sent = [];
    constructor(url) {
      assert.equal(url.href, "wss://example.org/live");
      sockets.push(this);
    }
    send(value) {
      this.sent.push(JSON.parse(value));
    }
    close() {
      this.readyState = 3;
      this.onclose();
    }
    reply(data) {
      this.onmessage({ data: JSON.stringify(data) });
    }
  }
  Object.assign(globalThis, {
    window: new EventTarget(),
    location: new URL("https://example.org/"),
    WebSocket: Socket,
  });
  let reconnect;
  t.mock.method(globalThis, "setTimeout", (fn) => {
    reconnect = fn;
    return 1;
  });
  let peers, status, editable;
  const peer = {},
    doc = new Y.Doc(),
    text = doc.getText("body");
  const stop = connect(
    "spaces/a/library/b",
    doc,
    peer,
    (value) => (peers = value),
    (value) => (status = value),
    (value) => (editable = value),
  );
  const [first] = sockets;
  first.onopen();
  assert.deepEqual(first.sent, [{ spaceId: "a", id: "b" }]);
  first.reply({ role: "editor", client: "me", peers: [{ client: "me" }] });
  text.insert(0, "abc");
  const mutation = first.sent.at(-1);
  peer.point("block", text, 2);
  const cursor = first.sent.at(-1).cursor;
  assert.equal(position(doc, text, cursor), 2);
  first.close();
  assert.deepEqual(peers, []);
  assert.equal(editable, false);
  reconnect();
  const second = sockets[1];
  second.onopen();
  second.reply({ role: "viewer" });
  assert.equal(
    second.sent.some((p) => p.mutation),
    false,
  );
  assert.equal(second.sent.at(-1).cursor, cursor);
  second.reply({ role: "editor" });
  assert.deepEqual(second.sent.at(-1), mutation);
  second.reply({ role: "editor", ack: mutation.mutation });
  assert.equal(status, "已保存");
  const remote = new Y.Doc();
  Y.applyUpdate(
    remote,
    Uint8Array.from(atob(mutation.payload), (c) => c.charCodeAt(0)),
  );
  remote.getText("body").insert(0, "X");
  const count = second.sent.length;
  second.reply({
    role: "editor",
    updates: [Buffer.from(Y.encodeStateAsUpdate(remote)).toString("base64")],
  });
  assert.equal(text.toString(), "Xabc");
  assert.equal(position(doc, text, cursor), 3);
  assert.equal(second.sent.length, count);
  second.onmessage({ data: String.fromCharCode(30) + "end" });
  reconnect();
  const third = sockets[2];
  third.onopen();
  third.reply({ role: "editor" });
  assert.equal(
    third.sent.some((p) => p.mutation),
    false,
  );
  stop();
});
