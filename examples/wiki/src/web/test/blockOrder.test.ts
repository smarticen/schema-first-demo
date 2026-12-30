import test from "node:test";
import assert from "node:assert/strict";
import * as Y from "yjs";
import { block, commentAnchor, locateComment } from "../src/data/collaboration";
import {
  joinBlocks,
  pasteLines,
  readBlock,
  replaceSelection,
  type Block,
} from "../src/data/blockEditing";
import {
  historyFor,
  insertBlocks,
  moveBlock,
  orderedBlocks,
  removeBlocks,
} from "../src/data/blockOrder";

function rows(doc: Y.Doc) {
  return doc.getArray<Block>("blocks");
}
function send(from: Y.Doc, to: Y.Doc) {
  // A real provider sets a remote transaction origin. Never let the
  // local UndoManager claim the other editor's work.
  Y.applyUpdate(to, Y.encodeStateAsUpdate(from), from);
}
function copy(doc: Y.Doc) {
  const peer = new Y.Doc();
  send(doc, peer);
  return peer;
}
function item(id: string) {
  const row = block("段落", id);
  row.set("id", id);
  return row;
}
function setup(base?: Y.Doc) {
  const doc = base ? copy(base) : new Y.Doc();
  const blocks = rows(doc);
  if (!base) blocks.push(Array.from("ABCD", item));
  const undo = historyFor(blocks);
  const edit = { blocks, undo };
  const select = (key: string) =>
    blocks.toArray().find((entry) => entry.get("id") === key)!;
  const text = (key: string) => readBlock(select(key))!.text;
  const shown = () =>
    orderedBlocks(blocks).map((node) => readBlock(node)!.text.toString());
  const move = (a: string, b: string, after: boolean) =>
    moveBlock(edit, select(a), select(b), after);
  return { doc, blocks, undo, edit, select, text, shown, move };
}

test("two concurrent first moves preserve peer text, comment positions and local undo", () => {
  const a = setup(),
    b = setup(a.doc);
  const original = a.select("C"),
    text = a.text("C");
  const anchor = commentAnchor("C", text, 0, 1);
  assert(a.move("C", "A", false));
  assert(b.move("B", "D", true));
  b.text("C").insert(0, "新");
  send(b.doc, a.doc);
  send(a.doc, b.doc);
  assert.deepEqual(a.shown(), ["新C", "A", "D", "B"]);
  assert.deepEqual(b.shown(), a.shown());
  assert.equal(a.select("C"), original);
  assert.equal(a.text("C"), text);
  assert.deepEqual(locateComment(a.doc, text, anchor), { start: 1, end: 2 });
  const legacy = copy(a.doc);
  assert(Y.equalSnapshots(Y.snapshot(legacy), Y.snapshot(a.doc)));
  assert.deepEqual(
    rows(legacy)
      .toArray()
      .map((node) => node.get("id")),
    ["A", "B", "C", "D"],
  );
  a.undo.undo();
  assert.deepEqual(a.shown(), ["A", "新C", "D", "B"]);
  a.undo.redo();
  assert.deepEqual(setup(a.doc).shown(), ["新C", "A", "D", "B"]);
});

test("an absent predecessor never undoes a move and old clients insert without losing data", () => {
  const a = setup(),
    old = setup(a.doc);
  assert(a.move("C", "A", true));
  removeBlocks(a.blocks, [a.select("A")]);
  assert.deepEqual(a.shown(), ["C", "B", "D"]);
  old.blocks.insert(2, [item("X")]);
  old.blocks.push([item("Y")]);
  send(old.doc, a.doc);
  assert.deepEqual(a.shown(), ["C", "B", "X", "D", "Y"]);
  removeBlocks(a.blocks, [a.select("B")]);
  assert.deepEqual(a.shown(), ["C", "X", "D", "Y"]);
  assert.deepEqual(setup(a.doc).shown(), a.shown());
});

test("split, paste, join, replace and undo address the displayed nodes after a move", () => {
  const a = setup();
  a.move("C", "A", false);
  a.move("B", "D", true);
  a.doc.transact(() => insertBlocks(a.blocks, 1, [item("X")]));
  assert.deepEqual(a.shown(), ["C", "X", "A", "D", "B"]);
  assert(joinBlocks(a.edit, 1));
  assert.deepEqual(a.shown(), ["CX", "A", "D", "B"]);
  assert(pasteLines(a.edit, a.select("C"), 1, 1, ["一", "二"]));
  assert.deepEqual(a.shown(), ["C一", "二X", "A", "D", "B"]);
  const target = [a.select("A"), a.select("D")];
  assert(replaceSelection(a.edit, target, ["替换"]));
  assert.deepEqual(a.shown(), ["C一", "二X", "替换", "B"]);
  a.undo.undo();
  assert.deepEqual(a.shown(), ["C一", "二X", "A", "D", "B"]);
  a.undo.redo();
  assert.deepEqual(setup(a.doc).shown(), ["C一", "二X", "替换", "B"]);
});

test("concurrent crossed moves use the same order and retain all rows exactly once", () => {
  const a = setup(),
    b = setup(a.doc);
  a.move("A", "C", true);
  b.move("C", "A", true);
  send(a.doc, b.doc);
  send(b.doc, a.doc);
  assert.deepEqual(a.shown(), b.shown());
  assert.deepEqual(a.shown().sort(), ["A", "B", "C", "D"]);
  const dead = a.select("C");
  removeBlocks(a.blocks, [dead]);
  assert(!moveBlock(a.edit, dead, a.select("B"), false));
  assert.deepEqual(a.shown().sort(), ["A", "B", "D"]);
});
