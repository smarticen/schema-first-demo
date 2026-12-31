import assert from "node:assert/strict";
import test from "node:test";
import * as Y from "yjs";
import type { Block } from "../src/data/blockEditing";
import { historyFor } from "../src/data/blockOrder";
import { block, patchText } from "../src/data/collaboration";
import {
  captionUpdate,
  illustration,
  type IllustrationProps,
} from "../src/data/liveIllustration";

function fixture(original: string): IllustrationProps {
  const doc = new Y.Doc();
  const blocks = doc.getArray<Block>("blocks");
  const node = block("段落", original);
  blocks.push([node]);
  const text = node.get("text") as Y.Text;
  return { blocks, node, text, writable: true, undo: historyFor(blocks) };
}

test("图片段落仅加载阅读器允许的内置插图，其他地址不交给浏览器", () => {
  for (const topic of ["sky", "plants", "water", "birds", "notes"])
    for (const seq of [1, 2, 3]) {
      const src = "/field/" + topic + "-" + seq + ".svg";
      assert.deepEqual(illustration("![图](" + src + ")"), { alt: "图", src });
    }
  for (const url of [
    "https://example.org/field/sky-1.svg",
    "//example.org/sky-1.svg",
    "/field/sky-1.svg?query=1",
    "/field/sky-4.svg",
    "/field/../sky-1.svg",
    "/downloads/asset.png",
    "data:image/png;base64,AAAA",
  ])
    assert.deepEqual(illustration("![图](" + url + ")"), { alt: "图" });
  for (const input of [
    "图示 ![图](/field/sky-1.svg)",
    "![图](/field/sky-1.svg) 应于夏季观测",
    "![图](/field/sky-1.svg)![另一张](/field/sky-2.svg)",
    "![图](/field/sky-1.svg)\n限制条件",
    "    ![代码](/field/sky-1.svg)",
  ])
    assert.equal(illustration(input), undefined);
});

test("图片描述就地编辑，保留原图、空格和标题，撤销与同步沿用同一份 Y.Text", () => {
  const original = '  ![月相🌞](/field/sky-1.svg "初三")  ';
  const props = fixture(original);
  const { text, node, undo, blocks } = props;
  const next = captionUpdate(props, original, "月相🌙");
  assert.equal(next, '  ![月相🌙](/field/sky-1.svg "初三")  ');
  patchText(blocks.doc!, text, next!);
  assert.equal(node.get("text"), text);
  const peer = new Y.Doc();
  Y.applyUpdate(peer, Y.encodeStateAsUpdate(blocks.doc!));
  assert.equal(
    peer.getArray<Block>("blocks").get(0).get("text")!.toString(),
    next,
  );
  undo.undo();
  assert.equal(text.toString(), original);
  undo.redo();
  assert.equal(text.toString(), next);
});

test("替代文字中的括号和反斜线不能改写图片目标", () => {
  const original = "![](/field/notes-2.svg)";
  const props = fixture(original);
  const alt = "🌤️ [多云](https://example.org) \\ &#91; &";
  const next = captionUpdate(props, original, alt);
  assert.deepEqual(illustration(next!), { alt, src: "/field/notes-2.svg" });
  assert.equal(captionUpdate(props, original, "a\nb"), undefined);
});

test("旧输入不能覆盖只读、远端已替换或已移除的图片", () => {
  const original = "![草地](/field/plants-3.svg)";
  const props = fixture(original);
  assert.equal(
    captionUpdate({ ...props, writable: false }, original, "a"),
    undefined,
  );
  const other = "![林地](/field/plants-2.svg)";
  patchText(props.blocks.doc!, props.text, other);
  assert.equal(captionUpdate(props, original, "a"), undefined);
  assert.equal(props.text.toString(), other);
  props.blocks.delete(0, 1);
  assert.equal(captionUpdate(props, other, "a"), undefined);
});
