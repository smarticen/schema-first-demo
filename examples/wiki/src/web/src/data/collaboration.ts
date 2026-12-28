import {
  create,
  fromJsonString,
  toJsonString,
  type MessageInitShape,
  type MessageShape,
} from "@bufbuild/protobuf";
import { base64Decode, base64Encode } from "@bufbuild/protobuf/wire";
import { can, services, streamPaths, type Principal } from "@gen/sdk";
import { syncDocument } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import * as Y from "yjs";

const live = services["wiki.v1.WikiService"].method.liveDocument;
type Frame = MessageInitShape<typeof live.input>;
type Peers = MessageShape<typeof live.output>["peers"];
type Cursor = Partial<Peers[number]> & {
  point?: (focus: string, text?: Y.Text, index?: number) => void;
};

export function block(kind = "段落", text = "") {
  const node = new Y.Map<string | Y.Text | boolean>();
  node.set("id", crypto.randomUUID());
  node.set("type", kind);
  node.set("text", new Y.Text(text));
  return node;
}
export function initial(text: string) {
  const doc = new Y.Doc();
  doc
    .getArray("blocks")
    .push(
      text
        .split("\n")
        .map((line) =>
          block(
            line.startsWith("# ") ? "标题" : "段落",
            line.replace(/^# /, ""),
          ),
        ),
    );
  return Y.encodeStateAsUpdate(doc);
}
// The browser uses Kratos' WebSocket binding for this bidirectional RPC.
export function connect(
  spaceId: string,
  id: string,
  doc: Y.Doc,
  peer: Cursor,
  refresh: (peers: Peers) => void,
  status: (text: string) => void,
  permission: (canWrite: boolean) => void,
  principal: () => Principal,
) {
  const endpoint = new URL(
    streamPaths["/wiki.v1.WikiService/LiveDocument"],
    location.href,
  );
  endpoint.protocol = location.protocol === "https:" ? "wss:" : "ws:";

  let socket: WebSocket,
    closed = false,
    timer: ReturnType<typeof setTimeout> | undefined,
    ready = false,
    writable = false;
  const pending = new Map<string, Frame>();
  function send(packet: Frame, opening = false) {
    if ((ready || opening) && socket.readyState === WebSocket.OPEN)
      socket.send(toJsonString(live.input, create(live.input, packet)));
  }
  peer.point = (focus, text, index = 0) => {
    const cursor = text
      ? base64Encode(
          Y.encodeRelativePosition(
            Y.createRelativePositionFromTypeIndex(text, index),
          ),
        )
      : "";
    if (peer.cursor === cursor && peer.focus === focus) return;
    peer.focus = focus;
    peer.cursor = cursor;
    send({ focus, cursor });
  };
  function update(bytes: Uint8Array, origin: unknown) {
    if (origin === "remote") return;
    const packet = { mutation: crypto.randomUUID(), payload: bytes };
    pending.set(packet.mutation, packet);
    status("保存中");
    if (writable) send(packet);
  }
  function start() {
    socket = new WebSocket(endpoint);
    socket.onopen = () => {
      if (!closed) send({ spaceId, id }, true);
    };
    socket.onmessage = (event) => {
      if (closed) return;
      if (typeof event.data !== "string" || event.data.startsWith("\x1e")) {
        socket.close();
        return;
      }
      let data: MessageShape<typeof live.output>;
      try {
        data = fromJsonString(live.output, event.data, {
          ignoreUnknownFields: true,
        });
      } catch {
        socket.close();
        return;
      }
      // The live role can change before the next roster query completes.
      // Only the current stream membership may grant access to this document.
      const { id, scopes } = principal();
      const canWrite = can(syncDocument, { id, scopes, roles: [data.role] }, spaceId);
      permission(canWrite);
      if (data.client) peer.client = data.client;
      for (const bytes of data.updates) Y.applyUpdate(doc, bytes, "remote");
      refresh(data.peers);
      if (data.ack) pending.delete(data.ack);
      if (!ready) {
        ready = true;

        send({ focus: peer.focus, cursor: peer.cursor });
      }
      if (canWrite && !writable)
        for (const packet of pending.values()) send(packet);
      writable = canWrite;
      status(
        !canWrite
          ? pending.size
            ? "只读 · 有未保存的修改"
            : "只读"
          : pending.size
            ? "保存中"
            : "已保存",
      );
    };
    socket.onclose = () => {
      if (closed) return;
      ready = false;
      writable = false;
      refresh([]);
      permission(false);
      status("连接已断开，正在重连");
      timer = setTimeout(start, 2000);
    };
  }
  function guard(event: BeforeUnloadEvent) {
    if (pending.size) {
      event.preventDefault();
      event.returnValue = true;
    }
  }
  doc.on("update", update);
  start();
  window.addEventListener("beforeunload", guard);
  return () => {
    closed = true;
    clearTimeout(timer);
    doc.off("update", update);
    socket.close();
    window.removeEventListener("beforeunload", guard);
  };
}
export function position(doc: Y.Doc, text: Y.Text, cursor: string) {
  try {
    const location = Y.createAbsolutePositionFromRelativePosition(
      Y.decodeRelativePosition(base64Decode(cursor)),
      doc,
    );
    if (location?.type === text) return location.index;
  } catch {
    return null;
  }
  return null;
}
export function patchText(doc: Y.Doc, text: Y.Text, value: string) {
  const old = text.toString();
  let start = 0,
    end = 0;
  while (start < old.length && old[start] === value[start]) start++;
  while (
    end < Math.min(old.length, value.length) - start &&
    old[old.length - end - 1] === value[value.length - end - 1]
  )
    end++;
  doc.transact(() => {
    text.delete(start, old.length - start - end);
    text.insert(start, value.slice(start, value.length - end));
  });
}
