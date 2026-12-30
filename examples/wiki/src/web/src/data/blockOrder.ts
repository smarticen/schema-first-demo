import * as Y from "yjs";
import type { Block, Editing } from "./blockEditing";

// Yjs supplies the merged command order and the active flags. No entry
// contains a second copy of a block, its text, or its comments.
type Slot = { id: string; next?: Slot; prior?: Slot };
const log = (doc: Y.Doc) => doc.getArray<string[]>("order-v1");
const flags = (doc: Y.Doc) => doc.getMap<boolean>("moved-v1");
const id = (node: Block) => String(node.get("id"));
export function historyFor(blocks: Y.Array<Block>) {
  // Undoing an insertion or a move must not remove a registration that
  // another client may already be using as a destination.
  return new Y.UndoManager([blocks, flags(blocks.doc!)]);
}
export function hasOrder(blocks: Y.Array<Block>) {
  return log(blocks.doc!).length > 0;
}

class Layout {
  private head: Slot = { id: "" };
  private tail = this.head;
  private slots = new Map<string, Slot>([["", this.head]]);
  private place(slot: Slot, left: Slot) {
    slot.prior = left;
    slot.next = left.next;
    if (slot.next) slot.next.prior = slot;
    else this.tail = slot;
    left.next = slot;
  }
  private add(left: Slot, ids: string[]) {
    for (const key of ids) {
      let slot = this.slots.get(key);
      if (!slot) {
        slot = { id: key };
        this.slots.set(key, slot);
        this.place(slot, left);
      }
      left = slot;
    }
  }
  replay(doc: Y.Doc) {
    const enabled = flags(doc);
    for (const cmd of log(doc).toArray()) {
      if (!Array.isArray(cmd)) return false;
      const [kind, after] = cmd;
      const left = this.slots.get(after!);
      if (!left) return false;
      if (kind === "add") this.add(left, cmd.slice(2));
      else if (kind === "move" && cmd.length === 4) {
        const slot = this.slots.get(cmd[2]!);
        if (!slot?.prior || slot === left) return false;
        if (enabled.get(cmd[3]!) !== true) continue;
        slot.prior.next = slot.next;
        if (slot.next) slot.next.prior = slot.prior;
        else this.tail = slot.prior;
        this.place(slot, left);
      } else return false;
    }
    return true;
  }
  // An old client can insert an unregistered run. Follow the previous
  // physical row, or append a trailing run after all current slots.
  fill(ids: string[]) {
    const pending: string[][] = [];
    for (let i = 0; i < ids.length;) {
      if (this.slots.has(ids[i]!)) {
        i++;
        continue;
      }
      const start = i;
      while (i < ids.length && !this.slots.has(ids[i]!)) i++;
      const left =
        i === ids.length ? this.tail : this.slots.get(ids[start - 1] ?? "")!;
      const unknown = ids.slice(start, i);
      this.add(left, unknown);
      pending.push(["add", left.id, ...unknown]);
    }
    return pending;
  }
  visible(physical: Block[]) {
    const live = new Map(physical.map((node) => [id(node), node]));
    const result: Block[] = [];
    for (let slot = this.head.next; slot; slot = slot.next) {
      const node = live.get(slot.id);
      if (node) result.push(node);
    }
    return result;
  }
}

function projection(blocks: Y.Array<Block>) {
  const physical = blocks.toArray();
  const layout = new Layout();
  if (!layout.replay(blocks.doc!)) return;
  const pending = layout.fill(physical.map(id));
  const rows = layout.visible(physical);
  return rows.length === physical.length
    ? { rows, physical, pending }
    : undefined;
}

export function orderedBlocks(blocks: Y.Array<Block>) {
  return hasOrder(blocks)
    ? (projection(blocks)?.rows ?? blocks.toArray())
    : blocks.toArray();
}

export function atBlock(blocks: Y.Array<Block>, index: number) {
  return hasOrder(blocks) ? orderedBlocks(blocks)[index] : blocks.get(index);
}

// Insert in physical order until the first move. Once the log exists,
// also record this insertion's precise visible destination atomically.
export function insertBlocks(
  blocks: Y.Array<Block>,
  index: number,
  fresh: Block[],
) {
  if (!hasOrder(blocks)) return blocks.insert(index, fresh);
  const result = projection(blocks);
  if (!result) return;
  const { rows, physical, pending } = result;
  const prev = rows[index - 1];
  blocks.insert(prev ? physical.indexOf(prev) + 1 : 0, fresh);
  log(blocks.doc!).push([
    ...pending,
    ["add", prev ? id(prev) : "", ...fresh.map(id)],
  ]);
}

// A contiguous selection in the UI can be noncontiguous in the Y.Array.
// Delete actual node identities, from right to left, grouping adjacent runs.
export function removeBlocks(blocks: Y.Array<Block>, nodes: Block[]) {
  if (hasOrder(blocks)) {
    const pending = projection(blocks)?.pending;
    if (pending?.length) log(blocks.doc!).push(pending);
  }
  const remove = new Set(nodes),
    physical = blocks.toArray();
  for (let i = physical.length; i > 0;) {
    const end = i;
    while (i > 0 && remove.has(physical[i - 1]!)) i--;
    if (end > i) blocks.delete(i, end - i);
    i--;
  }
}

export function moveBlock(
  { blocks, undo }: Editing,
  source: Block,
  target: Block,
  after: boolean,
) {
  const result = projection(blocks);
  if (!result || source === target) return false;
  const { rows, pending } = result;
  const from = rows.indexOf(source);
  if (from < 0) return false;
  rows.splice(from, 1);
  const dest = rows.indexOf(target);
  if (dest < 0) return false;
  const to = dest + (after ? 1 : 0);
  if (from === to) return false;
  const prev = rows[to - 1];
  const token = crypto.randomUUID();
  const doc = blocks.doc!;
  undo.stopCapturing();
  doc.transact(() => {
    log(doc).push([
      ...pending,
      ["move", prev ? id(prev) : "", id(source), token],
    ]);
    flags(doc).set(token, true);
  });
  undo.stopCapturing();
  return true;
}
