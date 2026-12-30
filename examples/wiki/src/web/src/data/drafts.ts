import { createStore, update, get, clear, type UseStore } from "idb-keyval";
import * as Y from "yjs";

// Never cache a published page or a peer's document. Keep only this
// account's unacknowledged changes. The durable snapshot includes deletes.
let storage: UseStore | undefined;
const store = () => (storage ??= createStore("wiki-drafts", "unconfirmed"));
export async function clearDrafts() {
  if (typeof indexedDB !== "undefined") await clear(store());
}
export function outstanding(saved: Uint8Array, update?: Uint8Array) {
  if (!update?.length) return undefined;
  const snapshot = Y.decodeSnapshot(saved);
  return Y.snapshotContainsUpdate(snapshot, update) ? undefined : update;
}
function merge(prior: Uint8Array | undefined, bytes: Uint8Array) {
  return prior ? Y.mergeUpdates([prior, bytes]) : bytes;
}

// The key is shared between tabs. A user may discard this page's local
// edits, but must not clear a newer or different update from a second tab.
export function mayDiscard(prior?: Uint8Array, expected?: Uint8Array) {
  if (!prior?.length) return true;
  return (
    !!expected &&
    prior.length === expected.length &&
    prior.every((byte, i) => byte === expected[i])
  );
}

// Earlier builds stored only V1 bytes. Preserve those deltas, but require
// the editor to confirm them because their original grant is unknown.
export type LocalDraft = { grant: string; bytes: Uint8Array };
export type DraftBuffer = { value?: LocalDraft };
type Stored = LocalDraft | Uint8Array | undefined;
export function localDraft(value: Stored): LocalDraft | undefined {
  if (value instanceof Uint8Array) return { grant: "", bytes: value };
  return value;
}

export function mayResume(draft: LocalDraft, grant: string) {
  return !!grant && draft.grant === grant;
}
export function mergeDraft(prior: LocalDraft | undefined, next: LocalDraft) {
  if (!prior) return next;
  const grant = prior.grant === next.grant ? prior.grant : "";
  const bytes = mayDiscard(prior.bytes, next.bytes)
    ? next.bytes
    : merge(prior.bytes, next.bytes);
  return { grant, bytes };
}
function remaining(saved: Uint8Array, value?: LocalDraft) {
  return value && outstanding(saved, value.bytes) ? value : undefined;
}

export class Drafts {
  private pending?: LocalDraft;
  private disabled = false;
  private checkedStorage = false;
  constructor(
    private readonly key: string,
    private readonly buffer: DraftBuffer = {},
  ) {}
  get dirty() {
    return !!this.pending;
  }
  get retained() {
    return !!this.buffer.value;
  }
  get delta() {
    return this.pending?.bytes;
  }
  get available() {
    return !this.disabled;
  }
  async recover(saved: Uint8Array) {
    let current = remaining(saved, this.buffer.value);
    try {
      const prior = remaining(
        saved,
        localDraft(await get<Stored>(this.key, store())),
      );
      if (prior) current = mergeDraft(current, prior);
    } catch {
      this.disabled = true;
    }
    return current;
  }
  hold(record: LocalDraft) {
    this.buffer.value = this.pending = record;
  }
  add(bytes: Uint8Array, grant: string) {
    const next = { bytes, grant };
    this.hold(mergeDraft(this.pending, next));
    void this.write((prior) => mergeDraft(prior, next));
  }
  // A confirmation covers this exact in-memory delta. Never relabel any
  // different pending bytes written by another tab under the new grant.
  approve(grant: string) {
    if (!this.pending) return;
    const edit = { bytes: this.pending.bytes, grant };
    this.hold(edit);
    void this.write((prior) =>
      mayDiscard(prior?.bytes, edit.bytes) ? edit : prior,
    );
    return edit.bytes;
  }
  confirm(saved: Uint8Array) {
    if (!this.pending && this.checkedStorage) return;
    this.checkedStorage = true;
    this.pending = remaining(saved, this.pending);
    this.buffer.value = remaining(saved, this.buffer.value);
    void this.write((prior) => remaining(saved, prior));
  }
  async discard() {
    const expected = this.pending;
    let matched = false;
    try {
      await update<Stored>(
        this.key,
        (prior) => {
          matched = mayDiscard(localDraft(prior)?.bytes, expected?.bytes);
          return matched ? undefined : prior;
        },
        store(),
      );
    } catch {
      throw new Error("无法确认本地备份，请先复制文字，再重试。");
    }
    if (!matched || this.pending !== expected)
      throw new Error("另一标签页也有未同步的修改，请先核对两处草稿。");
    this.buffer.value = this.pending = undefined;
  }
  private async write(f: (prior?: LocalDraft) => LocalDraft | undefined) {
    if (this.disabled) return;
    try {
      await update<Stored>(this.key, (value) => f(localDraft(value)), store());
    } catch {
      this.disabled = true;
    }
  }
}
