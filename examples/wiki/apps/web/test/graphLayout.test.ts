import assert from "node:assert/strict";
import test from "node:test";
import { layoutGraph } from "../src/features/Graph";

const titles = [
  "月相记录方法",
  "辨认云的形态",
  "池塘生境分区",
  "花期与访花昆虫",
  "如何绘制样地草图",
  "整理一周的观察记录",
];

function page(title: string, index: number) {
  return {
    id: String(index),
    pageKey: "sky/" + index,
    title,
    typeId: "sky",
    highlighted: false,
  };
}

const pages = titles.map(page);
const edges: [string, string, string][] = [
  ...pages
    .slice(1)
    .map(({ id }): [string, string, string] => ["0", id, "link"]),
  ["1", "3", "link"],
  ["2", "1", "link"],
  ["4", "5", "relation"],
];

test("局部关系图固定焦点，展开与紧凑视图均为中文标题留出空间", () => {
  const widths: number[] = [];
  for (const compact of [false, true]) {
    const { nodes, lines, fit } = layoutGraph(pages, edges, "0", compact);
    assert.equal(nodes[0]?.x, 0);
    assert.equal(nodes[0]?.y, 0);
    assert.deepEqual(
      nodes.map((n) => n.label),
      titles,
    );
    assert.deepEqual(
      lines.map((l) => l.relation),
      edges.map((e) => e[2]),
    );
    assert.ok(fit >= 0.9);
    const xs = nodes.map((n) => n.x!);
    widths.push((Math.max(...xs) - Math.min(...xs)) * fit);
    for (const a of nodes) {
      for (const b of nodes) {
        if (a === b) continue;
        const dx = Math.abs(a.x! - b.x!);
        const dy = Math.abs(a.y! - b.y!);
        const w = a.label.length * 6.5;
        const other = b.label.length * 6.5;
        assert.ok(dx > w + other + 6 || dy > 20, "相邻标签不重叠");
        assert.ok(
          dx > w + 20 || Math.abs(a.y! + 25 - b.y!) > 30,
          "标签不遮住另一节点",
        );
      }
    }
  }
  assert.ok(widths[0]! > 380);
  assert.ok(widths[1]! < widths[0]!);
  assert.equal("x" in pages[0]!, false);
});

test("长标签按完整字符缩短，维持键盘顺序并避免裁切", () => {
  const long = "云图".repeat(6) + "🌙🌍月相";
  const entries = Array.from({ length: 15 }, (_, i) => page(long + i, i));
  const { nodes, lines, fit } = layoutGraph(
    entries,
    [["hidden", "1", "link"]],
    "",
    false,
  );
  assert.equal(lines.length, 0);
  assert.deepEqual(
    nodes.map((n) => n.id),
    entries.map((e) => e.id),
  );
  for (const node of nodes) {
    assert.equal(node.label, "云图".repeat(6) + "🌙…");
    assert.ok((Math.abs(node.x!) + 98) * fit < 430);
    assert.ok((Math.abs(node.y!) + 38) * fit < 255);
    assert.equal(node.title, long + node.id);
  }
  assert.equal(layoutGraph([], [], "", false).fit, 1);
});
