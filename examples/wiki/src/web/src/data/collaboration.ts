import { base64Decode, base64Encode } from "@bufbuild/protobuf/wire";
import { callUnaryMethod } from "@connectrpc/connect-query";
import { Code, ConnectError } from "@connectrpc/connect";
import { can, type Principal } from "@gen/sdk";
import {
  documentStatus,
  syncDocument,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type { DocumentStatusResponse } from "@gen/wiki/v1/wiki_pb";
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
  return (
    typeof block === "string" &&
    !!block &&
    block.length <= 128 &&
    typeof start === "string" &&
    !!start &&
    start.length <= 4096 &&
    typeof end === "string" &&
    !!end &&
    end.length <= 4096
  );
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
  for (const item of thread.toArray()) {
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
type Cursor = Partial<LivePeer> & {
  recheck?: () => void;
  point?: (focus: string, text?: Y.Text, index?: number) => void;
};
export type RecoveryAction = "copy" | "retry" | "restore" | "inspect";
export type DraftRecovery = {
  confirmation?: Uint8Array;
  run: (action: RecoveryAction) => Promise<void>;
};

export type ChannelUI = {
  recovery: (actions?: DraftRecovery | null) => void;
  reopen: () => void;
  kept: DraftBuffer;
  peers: (peers: LivePeer[]) => void;
  revision: (value?: DocumentStatusResponse) => void;
  status: (message: string) => void;
  writable: (value: boolean) => void;
  principal: () => Principal;
  denied: (lostAccess: boolean) => void;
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

function awareness(provider: WebsocketProvider, peer: Cursor, ui: ChannelUI) {
  const a = provider.awareness;
  peer.client = String(a.clientID);
  a.setLocalState({ user: { name: peer.author } });
  peer.point = (focus, text, index = 0) => {
    const cursor = text ? relative(text, index) : "";
    if (peer.cursor === cursor && peer.focus === focus) return;
    Object.assign(peer, { focus, cursor });
    a.setLocalState({ ...a.getLocalState(), cursor, focus });
  };
  const show = () => ui.peers(roster(provider));
  a.on("change", show);
  return () => {
    a.off("change", show);
    delete peer.point;
  };
}

// Compare both the state vector and the delete set. Capture immediately
// on click, before any network request can include someone else's changes.
export function observedSnapshot(doc: Y.Doc, persisted: Uint8Array) {
  const local = Y.snapshot(doc);
  return Y.equalSnapshots(local, Y.decodeSnapshot(persisted))
    ? Y.encodeSnapshot(local)
    : undefined;
}

class LiveSession {
  private request = 0;
  private stopped = false;
  private provider?: WebsocketProvider;
  private timer?: ReturnType<typeof setTimeout>;
  private readonly drafts: Drafts;
  private readonly account: string;
  private unsubscribe?: () => void;
  private retries = 0;
  private connectedOnce = false;
  private rejected = false;
  private reviewing = false;
  private handling = false;
  private grant = "";
  private editor = false;
  private initialized = false;
  private confirmation = false;
  constructor(
    private readonly spaceId: string,
    private readonly id: string,
    private readonly doc: Y.Doc,
    private readonly peer: Cursor,
    private readonly ui: ChannelUI,
  ) {
    this.account = ui.principal().id;
    this.drafts = new Drafts(
      JSON.stringify([this.account, spaceId, id]),
      ui.kept,
    );
  }
  private async state() {
    const state = await callUnaryMethod(transport, documentStatus, {
      spaceId: this.spaceId,
      id: this.id,
    });
    const endpoint = liveEndpoint(
      location.origin,
      this.spaceId,
      this.id,
      state,
    );
    return { state, endpoint };
  }
  private canEdit(role: string) {
    const { id, scopes } = this.ui.principal();
    return can(syncDocument, { id, scopes, roles: [role] }, this.spaceId);
  }
  private updated = (
    bytes: Uint8Array,
    _origin: unknown,
    _doc: Y.Doc,
    transaction: Y.Transaction,
  ) => {
    // A remote edit also invalidates the previously observed revision.
    this.ui.revision();
    // A preview must never outlive a peer's edit or deletion. Hide it
    // and cancel consent still being checked against the older draft.
    if (this.confirmation) {
      this.request++;
      this.ui.recovery(null);
    }
    if (transaction.local) this.drafts.add(bytes, this.grant);
    this.ui.status(
      this.drafts.available ? "正在保存草稿…" : "正在保存草稿 · 本地备份不可用",
    );
    this.schedule(200);
  };
  private guard = (e: BeforeUnloadEvent) => {
    if (this.drafts.retained) {
      e.preventDefault();
      e.returnValue = true;
    }
  };
  async start() {
    try {
      const { state: first, endpoint } = await this.state();
      if (this.stopped) return;
      this.grant = first.grantId;
      this.editor = this.canEdit(first.role);
      this.ui.recovery(null);
      await requireCurrentAccount(this.account);
      if (this.stopped) return;
      // The provider sends SyncStep2 automatically. Start with a clean
      // replica and authorize pending bytes only *after* the handshake.
      const provider = new WebsocketProvider(endpoint, first.room, this.doc, {
        connect: false,
        disableBc: true,
        // v3.1 treats 4403 as permanent and 1006 as retryable. Both
        // require a fresh account and role check before offering our doc.
        shouldReconnect: () => false,
      });
      this.provider = provider;
      this.peer.recheck = () => void this.check();
      this.unsubscribe = awareness(provider, this.peer, this.ui);
      provider.on("sync", (synced) => {
        if (synced) void this.check();
      });
      provider.on("status", ({ status }) => {
        if (status === "connected") this.connectedOnce = true;
        else this.disconnected();
      });
      provider.on("connection-close", (event) => {
        queueMicrotask(() => this.closed(provider, event));
      });
      this.doc.on("update", this.updated);
      window.addEventListener("beforeunload", this.guard);
      window.addEventListener("online", this.online);
      window.addEventListener("offline", this.offline);
      provider.connect();
    } catch (error) {
      this.fail(error, () => void this.start());
    }
  }
  private closed(provider: WebsocketProvider, event: CloseEvent | null) {
    if (this.stopped) return;
    // The provider emits connection-close before detaching its WebSocket.
    // A local watchdog timeout has no CloseEvent and skips shouldReconnect.
    provider.disconnect();
    this.request++;
    if (event?.code === 4409) {
      // Keep the unload guard and the permission monitor, but do not loop
      // by resubmitting the same rejected update on each reconnect.
      this.rejected = true;
      this.reviewing = false;
      this.disconnected();
      this.schedule(0);
      return;
    }
    if (event?.code === 4403 && !this.reviewing) return this.reviewAccess();
    const delay = Math.min(5000, 100 * 2 ** provider.wsUnsuccessfulReconnects);
    this.schedule(!event && this.reviewing ? 0 : delay);
  }
  // An in-flight status call can lose its grant just before the server
  // closes the socket. Hide the old view and reauthorize once in either
  // order, so a newly read-only member can still join as a reader.
  private reviewAccess() {
    this.reviewing = true;
    this.request++;
    this.provider?.disconnect();
    this.disconnected();
    this.schedule(0);
  }
  private online = () => this.schedule(0);
  private offline = () => {
    this.provider?.disconnect();
    this.disconnected();
  };
  private waiting() {
    if (!navigator.onLine)
      return this.drafts.dirty
        ? "网络已断开 · 有修改尚未同步"
        : "网络已断开 · 暂停编辑";
    if (this.drafts.dirty) return "重连中 · 修改尚未保存";
    return this.connectedOnce ? "连接中断 · 正在重连…" : "正在连接…";
  }
  private disconnected() {
    if (this.stopped) return;
    this.ui.peers([]);
    this.ui.revision();
    this.ui.writable(false);
    if (this.rejected || this.reviewing || this.confirmation) {
      this.ui.recovery(null);
      this.ui.status(
        this.rejected
          ? "草稿未同步，正在确认编辑权限…"
          : "正在重新确认文档权限…",
      );
    } else this.ui.status(this.waiting());
  }

  // A disconnected document containing unsent edits must never offer them
  // in a fresh provider's automatic handshake. Retain this account's delta
  // and reopen the same room against the authoritative Yjs checkpoint.
  private reopen() {
    this.ui.recovery(null);
    this.ui.status("正在核对最新授权…");
    this.stop();
    this.ui.reopen();
  }
  private changed(state: DocumentStatusResponse) {
    return (
      this.grant !== state.grantId || this.editor !== this.canEdit(state.role)
    );
  }
  private applyPending() {
    const bytes = this.drafts.approve(this.grant);
    this.confirmation = false;
    this.ui.recovery();
    if (bytes) Y.applyUpdate(this.doc, bytes, this.drafts);
    this.schedule(0);
  }
  private async initialize(seq: number, state: DocumentStatusResponse) {
    const prior = this.editor
      ? await this.drafts.recover(state.persisted)
      : undefined;
    await requireCurrentAccount(this.account);
    if (this.stopped || seq !== this.request || !this.provider?.synced)
      return false;
    this.initialized = true;
    if (prior) {
      this.drafts.hold(prior);
      if (mayResume(prior, this.grant)) {
        this.applyPending();
        return false;
      }
      this.confirmation = true;
    }
    this.ui.recovery();
    return true;
  }
  private async verifyRecovery(role: string) {
    await requireCurrentAccount(this.account);
    if (this.stopped || !this.canEdit(role))
      throw new ConnectError("原编辑权限已失效", Code.PermissionDenied);
  }

  private recover = async (action: RecoveryAction) => {
    if (this.stopped || this.handling || (!this.rejected && !this.confirmation))
      throw new Error("请重新确认草稿状态");
    this.handling = true;
    const seq = ++this.request;
    clearTimeout(this.timer);
    try {
      try {
        const { state } = await this.state();
        if (this.stopped || seq !== this.request)
          throw new Error("请重新核对草稿状态");
        if (this.changed(state)) {
          this.reopen();
          throw new Error("授权已变化，请重新确认");
        }
        await this.verifyRecovery(state.role);
        if (
          seq !== this.request ||
          (this.confirmation && !this.provider?.synced)
        )
          throw new Error("请在重新连接后再确认");
        if (this.confirmation && !observedSnapshot(this.doc, state.persisted)) {
          this.request++;
          this.ui.recovery(null);
          throw new Error("其他人已更新草稿，请重新查看合并预览");
        }
        this.drafts.confirm(state.persisted);
      } catch (error) {
        if (seq === this.request) this.fail(error, () => void this.check());
        throw error;
      }
      if (action === "retry") {
        if (this.confirmation) this.applyPending();
        else this.reopen();
      } else if (action === "restore") {
        await this.drafts.discard();
        if (!this.stopped) location.reload();
      }
    } finally {
      this.handling = false;
      if (!this.stopped && seq !== this.request) this.schedule(0);
      else if (!this.stopped && (this.rejected || this.confirmation))
        this.schedule(4000);
    }
  };
  private fail(error: unknown, retry: () => void) {
    if (this.stopped) return;
    const code = ConnectError.from(error).code;
    if (
      [Code.PermissionDenied, Code.NotFound, Code.Unauthenticated].includes(
        code,
      )
    ) {
      this.stop();
      this.ui.peers([]);
      this.ui.revision();
      this.ui.status("已失去访问权限");
      this.ui.writable(false);
      this.ui.denied(true);
      return;
    }
    this.ui.revision();
    if (this.rejected || this.reviewing || this.confirmation) {
      this.ui.recovery(null);
      this.ui.status("无法核对文档权限，联网后将自动重试");
    } else
      this.ui.status(
        this.provider?.wsconnected ? "正在重新确认保存状态…" : this.waiting(),
      );
    clearTimeout(this.timer);
    this.timer = setTimeout(retry, 2000);
  }
  private schedule(ms: number) {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.check(), ms);
  }
  private async check() {
    if (this.stopped || this.handling) return;
    const seq = ++this.request;
    try {
      const { state } = await this.state();
      if (this.stopped || seq !== this.request) return;
      const provider = this.provider;
      if (!provider) return;
      if (this.changed(state)) return this.reopen();
      const editable = this.editor;
      this.drafts.confirm(state.persisted);
      if (this.rejected) {
        await this.verifyRecovery(state.role);
        if (this.stopped || seq !== this.request) return;
        this.ui.status("草稿未同步");
        this.ui.recovery({ run: this.recover });
        this.schedule(4000);
        return;
      }
      if (!provider.wsconnected && !provider.wsconnecting) {
        if (this.drafts.dirty) return this.reopen();
        await requireCurrentAccount(this.account);
        if (!this.stopped && seq === this.request) provider.connect();
        return;
      }
      if (!provider.synced) return;
      if (!this.initialized && !(await this.initialize(seq, state))) return;
      if (this.stopped || seq !== this.request) return;
      if (this.confirmation && this.drafts.dirty) {
        await this.verifyRecovery(state.role);
        if (this.stopped || seq !== this.request || !provider.synced) return;
        this.ui.writable(false);
        this.ui.peers(roster(provider));
        this.ui.status("本地修改待确认");
        this.ui.recovery({
          confirmation: this.drafts.delta,
          run: this.recover,
        });
        this.schedule(4000);
        return;
      }
      if (this.reviewing || this.confirmation) {
        this.confirmation = false;
        this.reviewing = false;
        this.ui.recovery();
      }
      this.ui.writable(editable);
      this.ui.peers(roster(provider));
      this.showSaveState(editable, state);
    } catch (e) {
      if (this.stopped || seq !== this.request) return;
      if (
        this.provider?.wsconnected &&
        !this.reviewing &&
        ConnectError.from(e).code === Code.PermissionDenied
      )
        return this.reviewAccess();
      this.fail(e, () => void this.check());
    }
  }
  private showSaveState(editable: boolean, state: DocumentStatusResponse) {
    if (this.drafts.dirty || !observedSnapshot(this.doc, state.persisted)) {
      this.ui.revision();
      this.retries++;
      const waiting =
        this.retries > 6 ? "等待服务器确认草稿…" : "正在保存草稿…";
      this.ui.status(editable ? waiting : "只读 · 正在同步草稿…");
      this.schedule(Math.min(3000, this.retries * 250));
      return;
    }
    this.retries = 0;
    this.ui.revision(state);
    this.ui.status(
      editable
        ? "草稿已保存"
        : this.drafts.retained
          ? "只读 · 未同步的修改已暂停"
          : "只读",
    );
    // Completing a revision does not modify the CRDT. Other editors still
    // need to see when its base version (or the document title) changed.
    this.schedule(document.hidden ? 15000 : 4000);
  }
  stop() {
    if (this.stopped) return;
    this.stopped = true;
    delete this.peer.recheck;
    clearTimeout(this.timer);
    this.unsubscribe?.();
    this.doc.off("update", this.updated);
    this.provider?.destroy();
    this.provider?.awareness.destroy();
    window.removeEventListener("beforeunload", this.guard);
    window.removeEventListener("online", this.online);
    window.removeEventListener("offline", this.offline);
  }
}

export function connect(
  spaceId: string,
  id: string,
  doc: Y.Doc,
  peer: Cursor,
  ui: ChannelUI,
) {
  const session = new LiveSession(spaceId, id, doc, peer, ui);
  void session.start();
  return () => session.stop();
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
  // Y.Text positions count UTF-16 units. Do not split a surrogate pair when
  // replacing two emoji whose first code unit happens to match.
  if (start && /[\uD800-\uDBFF]/.test(old[start - 1]!)) start--;
  if (end && /[\uDC00-\uDFFF]/.test(old[old.length - end]!)) end--;
  doc.transact(() => {
    text.delete(start, old.length - start - end);
    text.insert(start, value.slice(start, value.length - end));
  });
}
