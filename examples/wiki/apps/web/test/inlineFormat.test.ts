import test from "node:test";
import assert from "node:assert/strict";
import * as Y from "yjs";
import {
  formattedSplit,
  erasedText,
  visibleSlice,
  toggleStyle,
  type Style,
} from "../src/data/inlineFormat";

const visible = visibleSlice;
test("only valid formatting is hidden; version labels and formulas are preserved", () => {
  for (const value of [
    "6.*+测试版",
    "2 * 3 = 6",
    "a_b_c",
    "#",
    "##",
    "*",
    "-",
    "**未完成",
    "|a|*|",
  ]) {
    assert.equal(visible(value), value);
  }
  assert.equal(visible("## 观察 **明天**"), "观察 明天");
  assert.equal(visible("> 一段 *文字* 与 ~~原值~~"), "一段 文字 与 原值");
  assert.equal(visible("参看[资料](https://example.org)"), "参看资料");
  assert.equal(visible("`6.*`"), "6.*");
});
test("formatting does not replace text IDs, relative comments or peer changes", () => {
  const a = new Y.Doc(),
    b = new Y.Doc();
  const x = a.getText("body"),
    y = b.getText("body");
  x.insert(0, "前文🌙月相");
  const anchor = Y.createRelativePositionFromTypeIndex(x, 4);
  Y.applyUpdate(b, Y.encodeStateAsUpdate(a));
  const history = new Y.UndoManager(x);
  assert.deepEqual(toggleStyle(x, history, 2, 6, "bold"), { start: 4, end: 8 });
  assert.equal(x.toString(), "前文**🌙月相**");
  y.insert(4, "新");
  Y.applyUpdate(a, Y.encodeStateAsUpdate(b), "remote");
  Y.applyUpdate(b, Y.encodeStateAsUpdate(a));
  assert.equal(y.toString(), x.toString());
  assert.equal(visible(x.toString()), "前文🌙新月相");
  assert.equal(
    Y.createAbsolutePositionFromRelativePosition(anchor, a)?.index,
    7,
  );
  history.undo();
  assert.equal(x.toString(), "前文🌙新月相");
  assert.equal(
    Y.createAbsolutePositionFromRelativePosition(anchor, a)?.index,
    5,
  );
  history.redo();
  assert.equal(x.toString(), "前文**🌙新月相**");
});
test("each toolbar command toggles back to the exact initial text", () => {
  for (const style of ["bold", "italic", "strike", "code"] as Style[]) {
    const text = new Y.Doc().getText("body");
    text.insert(0, "月亮");
    const undo = new Y.UndoManager(text);
    const range = toggleStyle(text, undo, 0, 2, style);
    assert.ok(range);
    assert.equal(visible(text.toString()), "月亮");
    assert.deepEqual(toggleStyle(text, undo, range.start, range.end, style), {
      start: 0,
      end: 2,
    });
    assert.equal(text.toString(), "月亮");
  }
});

test("Enter splits visible formatting without leaving literal delimiters", () => {
  for (const [start, end, left, right] of [
    [2, 2, "", "**月相**"],
    [4, 4, "**月相**", ""],
    [2, 4, "", ""],
    [3, 3, "**月**", "**相**"],
  ] as const) {
    const raw = "**月相**";
    const cut = formattedSplit(raw, start, end);
    assert.equal(raw.slice(0, cut.start) + cut.close, left);
    assert.equal(cut.tail, right);
  }
  assert.equal(formattedSplit("***前后***", 4, 4).tail, "***后***");
});

test("copy a partial run or a link without exposing markup or the destination", () => {
  const raw = "前**晴**和[月相](https://example.org)记";
  assert.equal(visibleSlice(raw, 3, raw.length - 1), "晴和月相");
  assert.equal(visibleSlice("6.* ~~待定~~"), "6.* 待定");
});

test("deleting visible text preserves neighboring runs and drops empty wrappers", () => {
  function remove(raw: string, from: number, to: number) {
    const segments = erasedText(raw, from, to) ?? [{ from, to }];
    for (const part of segments.reverse())
      raw = raw.slice(0, part.from) + raw.slice(part.to);
    return raw;
  }
  assert.equal(remove("前**晴**后", 3, 4), "前后");
  assert.equal(remove("前***晴***后", 4, 5), "前后");
  assert.equal(remove("**晴天**和*明月*", 3, 9), "**晴***月*");
  assert.equal(remove("前[链接](https://example.org)后", 2, 4), "前后");
  assert.equal(remove("**晴天**", 2, 3), "**天**");
  assert.equal(remove("6.1.3 **原样", 6, 8), "6.1.3 原样");
});
test("stack and independently toggle emphasis, preserving all visible text", () => {
  const text = new Y.Doc().getText("body");
  text.insert(0, "新月");
  const undo = new Y.UndoManager(text);
  toggleStyle(text, undo, 0, 2, "bold");
  toggleStyle(text, undo, 2, 4, "italic");
  assert.equal(text.toString(), "***新月***");
  toggleStyle(text, undo, 3, 5, "bold");
  assert.equal(text.toString(), "*新月*");
  toggleStyle(text, undo, 1, 3, "italic");
  assert.equal(text.toString(), "新月");
  text.insert(0, "__日期__ ");
  toggleStyle(text, undo, 2, 4, "bold");
  assert.equal(text.toString(), "日期 新月");
});

test("split links with intact destinations and type over a selection that crosses a mark", () => {
  const cut = formattedSplit("[月相](https://example.org)", 2, 2);
  assert.equal(cut.close, "](https://example.org)");
  assert.equal(cut.tail, "[相](https://example.org)");
  assert.equal(cut.cursor, 1);
  assert.deepEqual(erasedText("甲**乙丙**丁", 4, 8, true), [
    { from: 4, to: 5 },
    { from: 7, to: 8 },
  ]);
  assert.equal(erasedText("甲**乙丙**丁", 3, 5, true), undefined);
});
