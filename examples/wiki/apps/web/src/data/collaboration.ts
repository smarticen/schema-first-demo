import { base64Decode, base64Encode } from "@bufbuild/protobuf/wire";
import { callUnaryMethod } from "@connectrpc/connect-query";
import { Code, ConnectError } from "@connectrpc/connect";
import { can, isAccessLostError, type Principal } from "@client/sdk";
import {
  documentStatus,
  syncDocument,
} from "@client/wiki/v1/wiki-WikiService_connectquery";
import type { DocumentStatusResponse } from "@client/wiki/v1/wiki_pb";
import { simpleDiffString } from "lib0/diff";
import { WebsocketProvider } from "y-websocket";
import * as Y from "yjs";
import { requireCurrentAccount, transport } from "./api";
import { Drafts, mayResume, type DraftBuffer } from "./drafts";

export type LivePeer = {
  client: string;
  author: string;
  cursor: string;
  focus: string;
};
export type Caret = Pick<LivePeer, "client" | "author"> & { offset: number };
export function remoteCarets(peers: LivePeer[], peer: Cursor) {
  const groups = new Map<string, LivePeer[]>();
  for (const person of peers) {
    const { client, focus, cursor } = person;
    if (client === peer.client || !cursor || !focus) continue;
    if (!groups.has(focus)) groups.set(focus, []);
    groups.get(focus)!.push(person);
  }
  return ({ id, text }: { id: string; text: Y.Text }): Caret[] =>
    (groups.get(id) ?? []).flatMap(({ client, author, cursor }) => {
      const offset = position(text.doc!, text, cursor);
      return offset == null ? [] : [{ client, author, offset }];
    });
}
export type CommentAnchor = { block: string; start: string; end: string };
export type LiveComment = {
  id: string;
  author: string;
  text: string;
  at: number;
  anchor?: CommentAnchor;
};

function validAnchor(value: unknown): value is CommentAnchor {
  if (!value || typeof value !== "object") return false;
  const { block, start, end } = value as Partial<CommentAnchor>;
  const valid = (v: unknown, limit: number) =>
    typeof v === "string" && !!v && v.length <= limit;
  return valid(block, 128) && valid(start, 4096) && valid(end, 4096);
}

function relative(text: Y.Text, index: number, assoc = 0) {
  return base64Encode(
    Y.encodeRelativePosition(
      Y.createRelativePositionFromTypeIndex(text, index, assoc),
    ),
  );
}

// Only positions are durable. Never save a duplicate of a quoted passage
// that could still be displayed after deletion or a source replacement.
export function commentAnchor(
  block: string,
  text: Y.Text,
  start: number,
  end: number,
): CommentAnchor {
  const a = relative(text, start);
  return { block, start: a, end: end === start ? a : relative(text, end, -1) };
}

export function locateComment(doc: Y.Doc, text: Y.Text, anchor: CommentAnchor) {
  if (!validAnchor(anchor)) return;
  const start = position(doc, text, anchor.start);
  const end = position(doc, text, anchor.end);
  if (
    start == null ||
    end == null ||
    start > end ||
    (anchor.start !== anchor.end && start === end)
  )
    return;
  return { start, end };
}

// Third-party Yjs clients may store values outside the application's schema.
// Keep valid comments readable even in a mixed or legacy thread.
export function readComments(thread: Y.Array<unknown>) {
  const result: LiveComment[] = [];
  const ids = new Set<string>();
  for (const item of thread) {
    if (!item || typeof item !== "object") continue;
    const { id, author, text, at, anchor } = item as Partial<LiveComment>;
    if (
      typeof id !== "string" ||
      !id ||
      ids.has(id) ||
      typeof author !== "string" ||
      typeof text !== "string" ||
      typeof at !== "number" ||
      !Number.isFinite(new Date(at).getTime())
    )
      continue;
    ids.add(id);
    const comment: LiveComment = { id, author, text, at };
    if (validAnchor(anchor))
      comment.anchor = {
        block: anchor.block,
        start: anchor.start,
        end: anchor.end,
      };
    result.push(comment);
  }
  return result;
}
export type Cursor = Partial<LivePeer> & {
  recheck?: () => void;
  point?: (focus: string, text?: Y.Text, index?: number) => void;
};
export type RecoveryAction = "copy" | "retry" | "restore" | "inspect";
export type DraftRecovery = {
  confirmation?: Uint8Array;
  run: (action: RecoveryAction) => Promise<void>;
};

export type RoomState = {
  status: string;
  writable: boolean;
  peers: LivePeer[];
  revision?: DocumentStatusResponse;
  recovery?: DraftRecovery | null;
  revoked?: boolean;
  grant?: string;
  orderSupported?: boolean;
};
type Publish = (patch: Partial<RoomState>) => void;

export function block(kind = "段落", text = "") {
  const node = new Y.Map<string | Y.Text | boolean>();
  node.set("id", crypto.randomUUID());
  node.set("type", kind);
  node.set("text", new Y.Text(text));
  return node;
}
export function initial(text: string) {
  const doc = new Y.Doc();
  const rows = text
    .split("\n")
    .map((line) =>
      line.startsWith("# ")
        ? block("标题", line.slice(2))
        : block("段落", line),
    );
  doc.getArray("blocks").push(rows);
  return Y.encodeStateAsUpdate(doc);
}
const canonicalID = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
export function liveEndpoint(
  origin: string,
  spaceId: string,
  id: string,
  { room, serverPath }: Pick<DocumentStatusResponse, "room" | "serverPath">,
) {
  // y-websocket concatenates the room to the URL without escaping it.
  if (
    !canonicalID.test(spaceId) ||
    !canonicalID.test(id) ||
    room !== spaceId + "." + id ||
    !/^\/(?!\/)[^?#\\]+$/.test(serverPath)
  )
    throw new ConnectError("协作文档地址无效", Code.PermissionDenied);
  const url = new URL(serverPath, origin);
  if (url.origin !== origin)
    throw new ConnectError("协作地址跨域", Code.PermissionDenied);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  return url.href;
}
function nameField(value: unknown, limit: number) {
  return typeof value === "string" ? value.slice(0, limit) : "";
}
export function roster(provider: WebsocketProvider): LivePeer[] {
  return Array.from(provider.awareness.getStates(), ([id, state]) => ({
    client: String(id),
    author: nameField(state.user?.name, 80) || "成员",
    focus: nameField(state.focus, 128),
    cursor: nameField(state.cursor, 4096),
  })).filter((entry) => entry.client !== "0");
}

// Compare both the state vector and the delete set. Capture immediately
// on click, before any network request can include someone else's changes.
export function observedSnapshot(doc: Y.Doc, persisted: Uint8Array) {
  const local = Y.snapshot(doc);
  return Y.equalSnapshots(local, Y.decodeSnapshot(persisted))
    ? Y.encodeSnapshot(local)
    : undefined;
}

// One status request authorizes each handshake, poll or recovery action.
// A later check, a socket close or a remote edit during consent invalidates it.
export function connect(
  spaceId: string,
  id: string,
  doc: Y.Doc,
  peer: Cursor,
  kept: DraftBuffer,
  principal: () => Principal,
  publish: Publish,
  reopen: () => void,
) {
  const account = principal().id;
  const drafts = new Drafts(JSON.stringify([account, spaceId, id]), kept);
  const lifetime = new AbortController();
  const { signal } = lifetime;
  let provider: WebsocketProvider | undefined;
  let timer: number | undefined;
  let request = 0,
    retries = 0,
    grant = "";
  let writable = false,
    connectedOnce = false,
    initialized = false;
  let reviewing = false,
    rejected = false,
    confirmation = false,
    handling = false;
  const paused = () => rejected || reviewing || confirmation;
  const canEdit = (role: string) => {
    const { id, scopes } = principal();
    return can(syncDocument, { id, scopes, roles: [role] }, spaceId);
  };

  function stop() {
    if (signal.aborted) return;
    lifetime.abort();
    window.clearTimeout(timer);
    delete peer.point;
    delete peer.recheck;
    doc.off("update", updated);
    provider?.destroy();
    provider?.awareness.destroy();
  }
  function schedule(ms: number) {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => void check(), ms);
  }
  function waiting() {
    if (!navigator.onLine)
      return drafts.dirty
        ? "网络已断开 · 有修改尚未同步"
        : "网络已断开 · 暂停编辑";
    if (drafts.dirty) return "重连中 · 修改尚未保存";
    return connectedOnce ? "连接中断 · 正在重连…" : "正在连接…";
  }
  function pending(status: string, patch: Partial<RoomState> = {}) {
    publish({ revision: undefined, status, ...patch });
  }
  function disconnected() {
    if (signal.aborted) return;
    const status = rejected
      ? "草稿未同步，正在确认编辑权限…"
      : "正在重新确认文档权限…";
    pending(paused() ? status : waiting(), {
      peers: [],
      writable: false,
      ...(paused() && { recovery: null }),
    });
  }
  function reviewAccess() {
    reviewing = true;
    request++;
    provider?.disconnect();
    disconnected();
    schedule(0);
  }
  function restart() {
    // Never offer an unacknowledged delta in a new SyncStep2 handshake.
    publish({ recovery: null, status: "正在核对最新授权…" });
    stop();
    reopen();
  }
  function updated(
    bytes: Uint8Array,
    _origin: unknown,
    _doc: Y.Doc,
    transaction: Y.Transaction,
  ) {
    // A remote edit invalidates any consent or preview still in flight.
    if (confirmation) request++;
    if (transaction.local) drafts.add(bytes, grant);
    pending(
      drafts.available ? "正在保存草稿…" : "正在保存草稿 · 本地备份不可用",
      confirmation ? { recovery: null } : {},
    );
    schedule(200);
  }

  function join(endpoint: string, room: string) {
    const socket = new WebsocketProvider(endpoint, room, doc, {
      connect: false,
      disableBc: true,
      // Even a transient outage requires rechecking the account and role.
      shouldReconnect: () => false,
    });
    provider = socket;
    const a = socket.awareness;
    peer.client = String(a.clientID);
    a.setLocalState({ user: { name: peer.author } });
    peer.point = (focus, text, index = 0) => {
      const cursor = text ? relative(text, index) : "";
      if (peer.cursor === cursor && peer.focus === focus) return;
      Object.assign(peer, { focus, cursor });
      a.setLocalState({ ...a.getLocalState(), cursor, focus });
    };
    a.on("change", () => {
      if (!signal.aborted) publish({ peers: roster(socket) });
    });
    peer.recheck = () => void check();
    socket.on("sync", (synced) => {
      if (synced) void check();
    });
    socket.on("status", ({ status }) => {
      if (status === "connected") connectedOnce = true;
      else disconnected();
    });
    // connection-close precedes detachment. A local watchdog timeout
    // carries no CloseEvent and bypasses shouldReconnect.
    socket.on("connection-close", (event) =>
      queueMicrotask(() => {
        if (signal.aborted) return;
        socket.disconnect();
        request++;
        // Keep monitoring permission without resending a rejected delta.
        if (event?.code === 4409) {
          rejected = true;
          reviewing = false;
          disconnected();
          return schedule(0);
        }
        if (event?.code === 4403 && !reviewing) return reviewAccess();
        schedule(
          !event && reviewing
            ? 0
            : Math.min(5000, 100 * 2 ** socket.wsUnsuccessfulReconnects),
        );
      }),
    );
    doc.on("update", updated);
    function guard(e: BeforeUnloadEvent) {
      if (!drafts.retained) return;
      e.preventDefault();
      e.returnValue = true;
    }
    function offline() {
      socket.disconnect();
      disconnected();
    }
    window.addEventListener("beforeunload", guard, { signal });
    window.addEventListener("online", () => schedule(0), { signal });
    window.addEventListener("offline", offline, { signal });
    socket.connect();
  }
  function applyPending() {
    const bytes = drafts.approve(grant);
    confirmation = false;
    publish({ recovery: undefined });
    if (bytes) Y.applyUpdate(doc, bytes, drafts);
    schedule(0);
  }
  function showRevision(state: DocumentStatusResponse) {
    if (drafts.dirty || !observedSnapshot(doc, state.persisted)) {
      const status = ++retries > 6 ? "等待服务器确认草稿…" : "正在保存草稿…";
      pending(writable ? status : "只读 · 正在同步草稿…");
      return schedule(Math.min(3000, retries * 250));
    }
    retries = 0;
    publish({
      revision: state,
      grant: state.grantId,
      orderSupported: state.supportsBlockOrder,
      status: writable
        ? "草稿已保存"
        : drafts.retained
          ? "只读 · 未同步的修改已暂停"
          : "只读",
    });
    // A complete revision or a rename need not change Yjs content.
    schedule(document.hidden ? 15000 : 4000);
  }

  function fail(error: unknown, recovering: boolean) {
    if (
      !recovering &&
      provider?.wsconnected &&
      !reviewing &&
      ConnectError.from(error).code === Code.PermissionDenied
    )
      return reviewAccess();
    if (isAccessLostError(error)) {
      stop();
      return pending("已失去访问权限", {
        peers: [],
        writable: false,
        revoked: true,
      });
    }
    if (paused())
      pending("无法核对文档权限，联网后将自动重试", { recovery: null });
    else pending(provider?.wsconnected ? "正在重新确认保存状态…" : waiting());
    schedule(2000);
  }

  async function check(action?: RecoveryAction) {
    if (signal.aborted || handling || (action && !rejected && !confirmation)) {
      if (action) throw new Error("请重新确认草稿状态");
      return;
    }
    let authorized = false;
    handling = !!action;
    if (action) window.clearTimeout(timer);
    const seq = ++request;
    function current() {
      if (!signal.aborted && seq === request) return true;
      if (action) throw new Error("请重新核对草稿状态");
      return false;
    }
    try {
      const state = await callUnaryMethod(
        transport,
        documentStatus,
        { spaceId, id },
        { signal },
      );
      if (!current()) return;
      const endpoint = liveEndpoint(location.origin, spaceId, id, state);
      const editor = canEdit(state.role);
      if (!provider) {
        grant = state.grantId;
        writable = editor;
        publish({ recovery: null });
        await requireCurrentAccount(account);
        if (current()) join(endpoint, state.room);
        return;
      }
      if (grant !== state.grantId || writable !== editor) {
        restart();
        if (action) throw new Error("授权已变化，请重新确认");
        return;
      }
      // Explicit recovery waits for a fresh account and snapshot check.
      if (!action) drafts.confirm(state.persisted);
      if (!rejected && !action) {
        if (!provider.wsconnected && !provider.wsconnecting) {
          if (drafts.dirty) return restart();
          await requireCurrentAccount(account);
          if (current()) provider.connect();
          return;
        }
        if (!provider.synced) return;
        if (!initialized) {
          const prior = writable
            ? await drafts.recover(state.persisted)
            : undefined;
          await requireCurrentAccount(account);
          if (!current() || !provider.synced) return;
          initialized = true;
          if (prior) {
            drafts.hold(prior);
            if (mayResume(prior, grant)) return applyPending();
            confirmation = true;
          }
        }
      }
      if (action || rejected || (confirmation && drafts.dirty)) {
        await requireCurrentAccount(account);
        if (!current()) return;
        if (!canEdit(state.role))
          throw new ConnectError("原编辑权限已失效", Code.PermissionDenied);
        if (confirmation && !provider.synced) {
          if (action) throw new Error("请在重新连接后再确认");
          return;
        }
        if (!action) {
          publish({
            writable: false,
            ...(rejected ? {} : { peers: roster(provider) }),
            status: rejected ? "草稿未同步" : "本地修改待确认",
            recovery: {
              run: check,
              confirmation: rejected ? undefined : drafts.delta,
            },
          });
          return schedule(4000);
        }
        if (confirmation && !observedSnapshot(doc, state.persisted)) {
          request++;
          publish({ recovery: null });
          throw new Error("其他人已更新草稿，请重新查看合并预览");
        }
        authorized = true;
        drafts.confirm(state.persisted);
        if (action === "retry")
          return confirmation ? applyPending() : restart();
        if (action === "restore") {
          await drafts.discard();
          if (!signal.aborted) location.reload();
        }
        return;
      }
      confirmation = reviewing = false;
      publish({ writable, peers: roster(provider), recovery: undefined });
      showRevision(state);
    } catch (error) {
      if (!signal.aborted && seq === request && !authorized)
        fail(error, !!action);
      if (action) throw error;
    } finally {
      if (action) {
        handling = false;
        if (!signal.aborted && (seq !== request || rejected || confirmation))
          schedule(seq !== request ? 0 : 4000);
      }
    }
  }
  void check();
  return stop;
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
  // lib0 uses Y.Text's UTF-16 offsets and keeps surrogate pairs intact.
  const { index, remove, insert } = simpleDiffString(text.toString(), value);
  doc.transact(() => {
    text.delete(index, remove);
    text.insert(index, insert);
  });
}
