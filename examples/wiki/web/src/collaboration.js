import * as Y from "yjs";

export const encode = (bytes) => {
  let raw = "";
  for (let index = 0; index < bytes.length; index += 16384)
    raw += String.fromCharCode(...bytes.subarray(index, index + 16384));
  return btoa(raw);
};
const decode = (raw) =>
  Uint8Array.from(atob(raw), (char) => char.charCodeAt(0));
export function block(kind = "段落", text = "") {
  const node = new Y.Map();
  node.set("id", crypto.randomUUID());
  node.set("type", kind);
  node.set("text", new Y.Text(text));
  return node;
}
export function initial(text) {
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
  return encode(Y.encodeStateAsUpdate(doc));
}
export function connect(path, doc, peer, refresh, status, permission) {
  const [, space, , id] = path.split("/");
  const endpoint = new URL("/live", location.href);
  endpoint.protocol = location.protocol === "https:" ? "wss:" : "ws:";

  let socket,
    closed = false,
    timer,
    ready = false,
    writable = false;
  const pending = new Map();
  function send(packet) {
    if (ready && socket.readyState === WebSocket.OPEN)
      socket.send(JSON.stringify(packet));
  }
  peer.point = (focus, text, index) => {
    const cursor = text
      ? encode(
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
  function update(bytes, origin) {
    if (origin === "remote") return;
    const packet = { mutation: crypto.randomUUID(), payload: encode(bytes) };
    pending.set(packet.mutation, packet);
    status("保存中");
    if (writable) send(packet);
  }
  function start() {
    socket = new WebSocket(endpoint);
    socket.onopen = () => {
      if (!closed) socket.send(JSON.stringify({ spaceId: space, id }));
    };
    socket.onmessage = (event) => {
      if (closed) return;
      if (event.data.startsWith("\x1e")) {
        socket.close();
        return;
      }
      const data = JSON.parse(event.data);
      const canWrite = ["owner", "admin", "editor"].includes(data.role);
      permission(canWrite);
      if (data.client) peer.client = data.client;
      for (const bytes of data.updates || [])
        Y.applyUpdate(doc, decode(bytes), "remote");
      refresh(data.peers || []);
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
  function guard(event) {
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
export function position(doc, text, cursor) {
  try {
    const location = Y.createAbsolutePositionFromRelativePosition(
      Y.decodeRelativePosition(decode(cursor)),
      doc,
    );
    if (location?.type === text) return location.index;
  } catch {
    return null;
  }
  return null;
}
export function patchText(doc, text, value) {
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
