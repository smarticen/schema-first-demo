import * as Y from "yjs";
import type { Block, Editing } from "./blockEditing";

// Yjs supplies the merged command order and the active flags. No entry
// contains a second copy of a block, its text, or its comments.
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

// The empty ID joins the two ends. Keep links by ID so moving or
// registering a node is constant time even in a long shared command log.
function projection(blocks: Y.Array<Block>) {
  const doc = blocks.doc!,
    enabled = flags(doc);
  const next = new Map([["", ""]]),
    prev = new Map(next);
  function link(left: string, right: string) {
    next.set(left, right);
    prev.set(right, left);
  }
  function add(left: string, ids: string[]) {
    for (const id of ids) {
      if (!next.has(id)) {
        link(id, next.get(left)!);
        link(left, id);
      }
      left = id;
    }
  }
  for (const cmd of log(doc)) {
    if (!Array.isArray(cmd)) return;
    const [kind, left, source, token] = cmd;
    if (left === undefined || !next.has(left)) return;
    if (kind === "add") add(left, cmd.slice(2));
    else if (kind === "move" && cmd.length === 4) {
      if (!source || source === left || !prev.has(source)) return;
      if (enabled.get(token!) !== true) continue;
      link(prev.get(source)!, next.get(source)!);
      link(source, next.get(left)!);
      link(left, source);
    } else return;
  }
  // Legacy inserts follow the previous physical row, except a trailing
  // run which follows the last visible slot in the shared order.
  const physical = blocks.toArray();
  const ids = physical.map(id);
  const pending: string[][] = [];
  for (let i = 0; i < ids.length;) {
    const start = i;
    while (i < ids.length && !next.has(ids[i]!)) i++;
    if (start < i) {
      const left = i === ids.length ? prev.get("")! : (ids[start - 1] ?? "");
      const unknown = ids.slice(start, i);
      add(left, unknown);
      pending.push(["add", left, ...unknown]);
    }
    i++;
  }
  const live = new Map(physical.map((node) => [id(node), node]));
  const rows: Block[] = [];
  for (let key = next.get(""); key; key = next.get(key)) {
    const node = live.get(key);
    if (node) rows.push(node);
  }
  if (rows.length === physical.length) return { rows, physical, pending };
}
export function orderedBlocks(blocks: Y.Array<Block>) {
  return hasOrder(blocks)
    ? (projection(blocks)?.rows ?? blocks.toArray())
    : blocks.toArray();
}

export function atBlock(blocks: Y.Array<Block>, index: number) {
  if (index < 0 || index >= blocks.length) return;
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
