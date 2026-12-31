import test from "node:test";
import assert from "node:assert/strict";
import {
  blockClass,
  blockKinds,
  formats,
  slashChoices,
  typedShortcut,
} from "../src/data/blockEditing";

test("区块选择器中展示的每一个别名和键入标记都能定位原类型", () => {
  for (const kind of blockKinds) {
    for (const word of formats[kind].words)
      assert.ok(slashChoices("/" + word.toUpperCase()).includes(kind));
    for (const key of formats[kind].shortcuts) {
      assert.equal(typedShortcut(key + " ", " "), kind);
      assert.equal(typedShortcut(key + " ", null), undefined);
      assert.equal(typedShortcut(key, " "), undefined);
    }
  }
  assert.equal(typedShortcut("* ", " "), "列表");
  assert.equal(typedShortcut("[ ] ", " "), "待办");
});

test("协作记录中的未知类型不会被应用为样式", () => {
  assert.equal(blockClass("标题"), "bn-h");
  assert.equal(blockClass("提示"), "bn-callout");
  assert.equal(blockClass("代码"), "bn-code");
  for (const kind of ["段落", "表格", "constructor", "toString", "bn-h"])
    assert.equal(blockClass(kind), "");
});
