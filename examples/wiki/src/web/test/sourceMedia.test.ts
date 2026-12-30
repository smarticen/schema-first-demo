import assert from "node:assert/strict";
import test from "node:test";
import { replaceSegment } from "../src/data/facts";
import { replaceCaption } from "../src/data/liveIllustration";
import { sourceMedia } from "../src/data/sourceMedia";

const image = "![图](/field/sky-1.svg)";
const rows = ["|甲|乙|", "|:---|---:|", "|朔月|初一|"];
const table = rows.join("\n");

test("围栏内的示例、外部图和歧义表格不生成可编辑对象", () => {
  for (const fence of ["```", "~~~"]) {
    const code = [fence + "md", table, image, fence].join("\n");
    assert.deepEqual(sourceMedia(code), []);
    const parts = sourceMedia(code + "\n\n" + image);
    assert.equal(parts.length, 3);
    assert.equal(parts[1]?.from, code.length + 2);
    assert.equal(parts[1]?.image?.src, "/field/sky-1.svg");
  }
  for (const raw of [
    "![图](https://example.org/field/sky-1.svg)",
    "![图](//example.org/field/sky-1.svg)",
    "![图](/field/sky-1.svg?external)",
    table + "\n|缺列|",
    table + "\n|多|了|列|",
    table + "\n|含\\|分隔符|",
    table + "\n|`代码`|初二|",
    table.replace("---:", "--:"),
  ])
    assert.deepEqual(sourceMedia(raw), [], raw);
});

test("相邻插图和表格前后的空段落可以原样保留或补写，分隔符只补一次", () => {
  for (const nl of ["\n", "\r\n"]) {
    const grid = rows.join(nl);
    for (const between of [nl, nl + nl]) {
      const raw = image + between + grid;
      const parts = sourceMedia(raw);
      assert.equal(parts.length, 5);
      assert.deepEqual(
        parts.map(({ from, to }) => raw.slice(from, to)),
        ["", image, "", grid, ""],
      );
      for (const piece of parts)
        assert.equal(
          replaceSegment(raw, piece, raw.slice(piece.from, piece.to)),
          raw,
        );
      assert.equal(replaceSegment(raw, parts[0]!, "前"), "前" + nl + raw);
      assert.equal(
        replaceSegment(raw, parts[2]!, "中"),
        [image, "中", grid].join(nl),
      );
      assert.equal(replaceSegment(raw, parts[4]!, "后"), raw + nl + "后");
    }
  }
});

test("保留已有正文、空行及 CRLF，表格后插图前的正文可单独替换", () => {
  const grid = rows.join("\r\n");
  const raw = ["前言🌒", "", grid, "注释", "", image, "结尾", ""].join("\r\n");
  const parts = sourceMedia(raw);
  assert.deepEqual(
    parts.map(({ from, to }) => raw.slice(from, to)),
    ["前言🌒\r\n", grid, "注释\r\n", image, "结尾\r\n"],
  );
  for (const piece of parts)
    assert.equal(
      replaceSegment(raw, piece, raw.slice(piece.from, piece.to)),
      raw,
    );
  assert.equal(
    replaceSegment(raw, parts[2]!, "月相"),
    raw.replace("注释\r\n", "月相"),
  );
});

test("同名单元格按原文字面范围定位，保留空白、表头、对齐及相邻插图", () => {
  const raw = ["🌒朔月", image, ...rows, "|  参照🌘  | 朔月 |", ""].join(
    "\r\n",
  );
  const grid = sourceMedia(raw).find((part) => part.table)?.table;
  assert.ok(grid);
  for (const row of grid.rows)
    for (const cell of row.cells)
      assert.equal(
        raw.slice(row.from + cell.start, row.from + cell.end),
        cell.value,
      );
  const row = grid.rows[3]!;
  const cell = row.cells[1]!;
  assert.equal(cell.value, " 朔月 ");
  assert.equal(row.from + cell.start, raw.lastIndexOf(" 朔月 "));
  const edited =
    raw.slice(0, row.from + cell.start) +
    "望月" +
    raw.slice(row.from + cell.end);
  assert.equal(edited, raw.replace("| 朔月 |", "|望月|"));
});

test("图片说明可含特殊符号，目标、可选标题与周围原文不变", () => {
  const original = '  ![旧图](  /field/sky-1.svg  "旧图" )  ';
  const raw = [image, original, table].join("\n");
  const part = sourceMedia(raw)[3]!;
  assert.equal(part.image?.alt, "旧图");
  const caption = "[初一](https://example.org) & 月相";
  const next = replaceCaption(raw.slice(part.from, part.to), caption);
  assert.ok(next);
  const edited = replaceSegment(raw, part, next);
  assert.equal(
    edited,
    raw.replace("![旧图]", "![&#91;初一&#93;(https://example.org) &#38; 月相]"),
  );
  assert.deepEqual(sourceMedia(edited)[3]?.image, {
    alt: caption,
    src: "/field/sky-1.svg",
  });
  assert.equal(replaceCaption(original, "旧图"), undefined);
  assert.equal(replaceCaption(original, "换\n行"), undefined);
});
