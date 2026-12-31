import test from "node:test";
import assert from "node:assert/strict";
import * as Y from "yjs";
import { block, commentAnchor, locateComment } from "../src/data/collaboration";
import { readBlock, type Block } from "../src/data/blockEditing";
import {
  historyFor,
  moveBlock,
  orderedBlocks,
  insertBlocks,
} from "../src/data/blockOrder";
import {
  insertTableParagraph,
  liveTables,
  resizeTable,
  updateCell,
} from "../src/data/liveTable";
import {
  selectionVisible,
  visualRange,
} from "../src/features/useBlockSelection";

const initial = ["序", "|区域|阶段|", "|:---|---:|", "|华东|6.*|", "尾"];
function setup(source: string[] | Y.Doc = initial) {
  const doc = new Y.Doc();
  const blocks = doc.getArray<Block>("blocks");
  if (source instanceof Y.Doc) send(source, doc);
  else blocks.push(source.map((value) => block("段落", value)));
  const undo = historyFor(blocks);
  const editor = { blocks, undo, writable: true };
  const entries = () => orderedBlocks(blocks).map(readBlock);
  const table = () => liveTables(entries()).get(1)!;
  const values = () => entries().map((entry) => entry!.text.toString());
  return { doc, blocks, undo, editor, entries, table, values };
}
function send(from: Y.Doc, to: Y.Doc) {
  Y.applyUpdate(to, Y.encodeStateAsUpdate(from), from);
}

function expectConvergence(
  a: ReturnType<typeof setup>,
  b: ReturnType<typeof setup>,
) {
  send(a.doc, b.doc);
  send(b.doc, a.doc);
  assert.deepEqual(a.values(), b.values());
}

test("表格仅投影完整矩形，各行仍是原始 Y.Text，不改写空格与空值", () => {
  const explicit = [
    "引言",
    "|东|西|",
    "|---|---|",
    "|  |  乙 |",
    "中间",
    "|甲|",
    "|---|",
    "||",
  ];
  const a = setup(explicit);
  const map = liveTables(a.entries());
  assert.deepEqual([...map.keys()], [1, 5]);
  assert.equal(map.get(1)?.length, 3);
  const row = map.get(1)!.rows[2]!;
  assert.equal(row.text, a.blocks.get(3)!.get("text"));
  assert.deepEqual(
    row.cells.map((cell) => cell.value),
    ["  ", "  乙 "],
  );
  assert.equal(map.get(5)?.rows[2]?.cells[0]?.value, "");
  assert.deepEqual(a.values(), explicit);
  assert.equal(a.undo.canUndo(), false);
});

test("残缺列、坏分隔、转义、代码与围栏不转表格，包括末尾坏行", () => {
  for (const line of [
    "|甲|",
    "|甲|乙|丙|",
    "|甲|乙",
    "|甲\\|乙|",
    "|甲|`乙`|",
    "|甲|乙\n丙|",
  ]) {
    const a = setup([...initial.slice(0, 4), line]);
    assert.equal(a.table(), undefined);
  }
  const bad = setup();
  readBlock(bad.blocks.get(2))!.text.insert(1, "不");
  assert.equal(bad.table(), undefined);
  const code = setup();
  code.blocks.get(3)!.set("type", "代码");
  assert.equal(code.table(), undefined);
  assert.equal(setup(["```md", ...initial.slice(1), "```"]).table(), undefined);
});

test("单元格沿用行修订和批注锚点，拒绝过期写、只读写与结构字符", () => {
  const a = setup();
  const before = a.table();
  const { text, id } = before.rows[2]!;
  const mark = commentAnchor(id, text, 4, 7);
  const viewer = { ...a.editor, writable: false };
  assert.equal(updateCell(viewer, before, 2, 0, "误写"), false);
  assert.equal(resizeTable(viewer, before, "addRow"), false);
  for (const value of ["|", "\\", "`", "多\n行"])
    assert.equal(updateCell(a.editor, before, 2, 1, value), false);
  assert.equal(updateCell(a.editor, before, 1, 0, "不可修改分隔"), false);
  assert.equal(a.undo.canUndo(), false);
  assert(updateCell(a.editor, before, 2, 0, "📍华东"));
  assert.equal(a.table().rows[2]?.text, text);
  assert.deepEqual(locateComment(a.doc, text, mark), { start: 6, end: 9 });
  assert.equal(updateCell(a.editor, before, 2, 0, "过期改写"), false);
  assert(updateCell(a.editor, before, 2, 1, "6.*+"));
  assert.equal(a.values()[3], "|📍华东|6.*+|");
  assert(updateCell(a.editor, a.table(), 2, 0, "📆华西"));
  assert.equal(a.values()[3], "|📆华西|6.*+|");
});

test("两端同时修改不同列后收敛，撤销仅涉及自己的输入", () => {
  const a = setup(),
    b = setup(a.doc);
  assert(updateCell(a.editor, a.table(), 2, 0, "西南片区"));
  assert(updateCell(b.editor, b.table(), 2, 1, "24-H2"));
  expectConvergence(a, b);
  assert.equal(a.values()[3], "|西南片区|24-H2|");
  a.undo.undo();
  send(a.doc, b.doc);
  assert.equal(b.values()[3], "|华东|24-H2|");
});

test("增列及增行各用一个事务，非空末行末列不能被旧快照删除", () => {
  const a = setup();
  const row = a.table().rows[2]!.text;
  assert(resizeTable(a.editor, a.table(), "addColumn"));
  assert.deepEqual(a.values(), [
    "序",
    "|区域|阶段||",
    "|:---|---:|---|",
    "|华东|6.*||",
    "尾",
  ]);
  a.undo.undo();
  assert.deepEqual(a.values(), initial);
  a.undo.redo();
  assert(resizeTable(a.editor, a.table(), "addRow"));
  assert.equal(a.values()[4], "||||");
  const blank = a.table();
  const b = setup(a.doc);
  assert(updateCell(b.editor, b.table(), 3, 2, "保留"));
  send(b.doc, a.doc);
  assert.equal(resizeTable(a.editor, blank, "removeColumn"), false);
  assert.equal(resizeTable(a.editor, blank, "removeRow"), false);
  assert.equal(a.values()[4], "|||保留|");
  assert(updateCell(a.editor, a.table(), 3, 2, ""));
  assert(resizeTable(a.editor, a.table(), "removeRow"));
  assert(resizeTable(a.editor, a.table(), "removeColumn"));
  assert.equal(a.table().rows[2]?.text, row);
  assert.deepEqual(a.values(), [...initial.slice(0, 4), "", "尾"]);
});

test("离线移除空行只清除已看到的标记，对端新内容在原段保留", () => {
  const a = setup();
  assert(resizeTable(a.editor, a.table(), "addRow"));
  const b = setup(a.doc);
  const original = a.table().rows[3]!;
  assert(resizeTable(a.editor, a.table(), "removeRow"));
  assert.equal(a.values()[4], "");
  assert.equal(a.table().length, 3);
  assert(updateCell(b.editor, b.table(), 3, 0, "南岸"));
  expectConvergence(b, a);
  assert.equal(a.values()[4], "南岸");
  assert.equal(a.entries()[4]?.node, original.node);
  assert.equal(a.entries()[4]?.text, original.text);
  assert.equal(b.entries()[4]?.id, original.id);
  assert.equal(b.table().length, 3);
});

test("空列移除与对端输入并发时保留左分隔符和新值，回退原文", () => {
  const a = setup();
  assert(resizeTable(a.editor, a.table(), "addColumn"));
  const b = setup(a.doc);
  assert(resizeTable(a.editor, a.table(), "removeColumn"));
  assert.deepEqual(a.values(), initial);
  assert(updateCell(b.editor, b.table(), 2, 2, "南岸"));
  expectConvergence(a, b);
  assert.equal(a.values()[3], "|华东|6.*|南岸");
  assert.equal(a.table(), undefined);
  assert.equal(b.table(), undefined);
});

test("排序后按可见位置插入，拒绝旧表覆盖协作者刚插入的新行", () => {
  const a = setup();
  const old = a.table();
  assert(moveBlock(a.editor, a.blocks.get(4), a.blocks.get(0), false));
  assert.equal(updateCell(a.editor, old, 2, 1, "过期"), false);
  const shifted = setup();
  const previous = shifted.table();
  shifted.blocks.delete(0, 1);
  const moved = liveTables(shifted.entries()).get(0)!;
  const view = { ...shifted.editor, readTable: () => moved };
  assert.equal(updateCell(view, previous, 2, 1, "重叠的旧位置"), false);
  const table = liveTables(a.entries()).get(2)!;
  assert(resizeTable(a.editor, table, "addRow"));
  assert.equal(a.values().at(-1), "|||");
  const current = liveTables(a.entries()).get(2)!;
  insertBlocks(a.blocks, 4, [block("段落", "|华南|3|")]);
  assert.equal(resizeTable(a.editor, current, "removeRow"), false);
  assert.deepEqual(a.values().slice(4), ["|华南|3|", "|华东|6.*|", "|||"]);
});

test("首尾只有一张表时插入段落，保留行身份和并发输入，单步撤销", () => {
  const rows = initial.slice(1, 4);
  for (const side of ["before", "after"] as const) {
    const a = setup(rows);
    const b = setup(a.doc);
    const observed = liveTables(a.entries()).get(0)!;
    const remote = liveTables(b.entries()).get(0)!;
    assert(updateCell(b.editor, remote, 2, 0, "沿海"));
    const id = insertTableParagraph(a.editor, observed, side);
    assert.ok(id);
    const index = side === "before" ? 0 : rows.length;
    assert.equal(a.entries()[index]?.id, id);
    assert.equal(a.values()[index], "");
    expectConvergence(a, b);
    const offset = side === "before" ? 1 : 0;
    assert.equal(a.entries()[offset + 2]?.text, observed.rows[2]?.text);
    assert.equal(a.values()[offset + 2], "|沿海|6.*|");
    a.undo.undo();
    expectConvergence(a, b);
    assert.deepEqual(a.values(), [rows[0], rows[1], "|沿海|6.*|"]);
    assert.equal(a.undo.canUndo(), false);
  }
});

test("表格菜单打开后变更位置、增行、置于代码围栏或撤权，旧操作不插入", () => {
  const a = setup();
  const observed = a.table();
  assert.equal(
    insertTableParagraph({ ...a.editor, writable: false }, observed, "before"),
    undefined,
  );
  assert.equal(a.undo.canUndo(), false);
  for (const [index, line] of [
    [0, "开场"],
    [4, "|南|北|"],
  ] as const) {
    const local = setup();
    const saved = local.table();
    const peer = setup(local.doc);
    insertBlocks(peer.blocks, index, [block("段落", line)]);
    send(peer.doc, local.doc);
    assert.equal(insertTableParagraph(local.editor, saved, "after"), undefined);
    assert.deepEqual(local.values(), peer.values());
    assert.equal(local.undo.canUndo(), false);
  }
  a.entries()[0]!.text.insert(0, "~~~");
  assert.equal(insertTableParagraph(a.editor, observed, "before"), undefined);
  assert.equal(updateCell(a.editor, observed, 2, 0, "旧视图"), false);
  assert.equal(resizeTable(a.editor, observed, "addColumn"), false);
  assert.equal(a.blocks.length, initial.length);
});

test("触及任一行就选择整张表，按一次方向键跨过整表并可缩回", () => {
  const a = setup();
  const all = orderedBlocks(a.blocks);
  const first = all[0]!,
    last = all.at(-1)!;
  for (const row of all.slice(1, 4)) {
    const select = visualRange(all, first, row)!;
    assert.deepEqual(select.nodes, all.slice(0, 4));
    assert(selectionVisible(all, select));
    assert.deepEqual(visualRange(all, last, row)!.nodes, all.slice(1));
    assert.deepEqual(visualRange(all, row, row)!.nodes, all.slice(1, 4));
    assert.deepEqual(visualRange(all, first, row, 1)!.nodes, all);
    assert.deepEqual(visualRange(all, last, row, -1)!.nodes, all);
    assert.deepEqual(visualRange(all, first, row, -1)!.nodes, [first]);
    assert.deepEqual(visualRange(all, last, row, 1)!.nodes, [last]);
  }
});

test("原来的部分选区变成表格、被合并或挪动后不能凭旧高亮删除", () => {
  const a = setup(["引言", "|甲|乙|", "|---|---|", "施工中", "尾"]);
  const all = orderedBlocks(a.blocks);
  const pending = visualRange(all, all[0]!, all[1]!)!;
  assert(selectionVisible(all, pending));
  const text = readBlock(all[3])!.text;
  a.doc.transact(() => {
    text.delete(0, text.length);
    text.insert(0, "|东|西|");
  });
  assert.equal(selectionVisible(all, pending), false);
  const selected = visualRange(all, all[0]!, all[1]!)!;
  assert(selectionVisible(all, selected));
  insertBlocks(a.blocks, 4, [block("段落", "|南|北|")]);
  assert.equal(selectionVisible(orderedBlocks(a.blocks), selected), false);
  const updated = visualRange(orderedBlocks(a.blocks), all[0]!, all[1]!)!;
  assert(moveBlock(a.editor, all[4]!, all[1]!, true));
  assert.equal(selectionVisible(orderedBlocks(a.blocks), updated), false);
});
