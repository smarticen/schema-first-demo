import test from "node:test";
import assert from "node:assert/strict";
import * as Y from "yjs";
import { connect, position } from "../src/data/collaboration";
import {
  create,
  fromJsonString,
  toJsonString,
  type MessageInitShape,
  type MessageShape,
} from "@bufbuild/protobuf";
import { WikiService } from "@gen/wiki/v1/wiki_pb";

const { input, output } = WikiService.method.liveDocument;

test("live handshake, relative cursors and replay until ack", (t) => {
  const sockets: Socket[] = [];
  class Socket {
    static OPEN = 1;
    readyState = 1;
    sent: MessageShape<typeof input>[] = [];
    onopen!: () => void;
    onmessage!: (event: { data: string }) => void;
    onclose!: () => void;
    constructor(url: URL) {
      assert.equal(url.href, "wss://example.org/live");
      sockets.push(this);
    }
    send(value: string) {
      this.sent.push(fromJsonString(input, value));
    }
    close() {
      this.readyState = 3;
      this.onclose();
    }
    reply(data: MessageInitShape<typeof output>) {
      this.onmessage({ data: toJsonString(output, create(output, data)) });
    }
  }
  Object.assign(globalThis, {
    window: new EventTarget(),
    location: new URL("https://example.org/"),
    WebSocket: Socket,
  });
  let reconnect: () => void = () => assert.fail("no pending reconnect");
  t.mock.method(globalThis, "setTimeout", (fn: () => void) => {
    reconnect = fn;
    return 1;
  });
  let peers: unknown, status: string | undefined, editable: boolean | undefined;
  const peer: Parameters<typeof connect>[3] = {},
    doc = new Y.Doc(),
    text = doc.getText("body");
  const member = {
    id: "user",
    roles: ["editor"],
    scopes: ["a"],
    permissions: ["wiki:write"],
  };
  const stop = connect(
    "a",
    "b",
    doc,
    peer,
    (value) => (peers = value),
    (value) => (status = value),
    (value) => (editable = value),
    () => member,
  );
  const [first] = sockets;
  assert.ok(first);
  first.onopen();
  assert.deepEqual(first.sent, [create(input, { spaceId: "a", id: "b" })]);
  first.reply({ role: "editor", client: "me", peers: [{ client: "me" }] });
  text.insert(0, "abc");
  const mutation = first.sent.at(-1);
  assert.ok(mutation?.mutation && peer.point);
  peer.point("block", text, 2);
  const cursor = first.sent.at(-1)?.cursor;
  assert.ok(cursor);
  assert.equal(position(doc, text, cursor), 2);
  first.close();
  assert.deepEqual(peers, []);
  assert.equal(editable, false);
  reconnect();
  const second = sockets[1];
  assert.ok(second);
  second.onopen();
  second.reply({ role: "viewer" });
  assert.equal(
    second.sent.some((p) => p.mutation),
    false,
  );
  assert.equal(second.sent.at(-1)?.cursor, cursor);
  member.permissions = [];
  second.reply({ role: "editor" });
  assert.equal(editable, false);
  assert.equal(
    second.sent.some((p) => p.mutation),
    false,
  );
  member.permissions = ["wiki:write"];
  member.scopes = ["other"];
  second.reply({ role: "editor" });
  assert.equal(editable, false);
  assert.equal(
    second.sent.some((p) => p.mutation),
    false,
  );
  member.scopes = ["a"];
  second.reply({ role: "editor" });
  assert.equal(editable, true);
  assert.deepEqual(second.sent.at(-1), mutation);
  second.reply({ role: "editor", ack: mutation.mutation });
  assert.equal(status, "已保存");
  const remote = new Y.Doc();
  Y.applyUpdate(remote, mutation.payload);
  remote.getText("body").insert(0, "X");
  const count = second.sent.length;
  second.reply({
    role: "editor",
    updates: [Y.encodeStateAsUpdate(remote)],
  });
  assert.equal(text.toString(), "Xabc");
  assert.equal(position(doc, text, cursor), 3);
  assert.equal(second.sent.length, count);
  second.onmessage({ data: String.fromCharCode(30) + "end" });
  reconnect();
  const third = sockets[2];
  assert.ok(third);
  third.onopen();
  third.reply({ role: "editor" });
  assert.equal(
    third.sent.some((p) => p.mutation),
    false,
  );
  stop();
});
