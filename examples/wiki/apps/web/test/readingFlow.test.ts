import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { LibraryItemSchema } from "@client/wiki/v1/wiki_pb";
import { ResolvedSourceSchema } from "@client/retrieval/v1/retrieval_pb";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { editableOriginals, originalFor } from "../src/features/OriginalLink";
import { SearchSnippet } from "../src/features/SearchSnippet";

const doc = create(LibraryItemSchema, {
  kind: "doc",
  title: "相同标题",
  id: "online",
  version: "v1",
});
const info = {
  principal: {
    id: "alice",
    roles: ["owner"],
    permissions: ["wiki:write"],
    scopes: ["A"],
  },
  id: "A",
  role: "editor",
  can: () => true,
  libraryDocs: [
    doc,
    create(LibraryItemSchema, { ...doc, id: "file", kind: "file" }),
    create(LibraryItemSchema, { ...doc, id: "draft", version: "" }),
  ],
};

test("原稿只按本空间的授权和完整修订定位，拒绝历史快照、跨稿证据和同名附件", () => {
  const docs = editableOriginals(info);
  assert.equal(docs.size, 1);
  assert.equal(originalFor(docs, ["online@v1#p1", "online@v1#p2"]), doc);
  for (const refs of [
    [],
    ["online@v1"],
    ["online@v1#"],
    ["online@v0#p1"],
    ["file@v1#p1"],
    ["draft@#p1"],
    ["online@v1#p1", "file@v1#p2"],
  ])
    assert.equal(originalFor(docs, refs), undefined);
  for (const denied of [
    { role: "viewer" },
    { id: "B" },
    { can: () => false },
  ]) {
    assert.equal(editableOriginals({ ...info, ...denied }).size, 0);
  }
});

test("搜索引证必须在已解析的在线原件及其锚点中", () => {
  const docs = editableOriginals(info);
  const refs = ["online@v1#p1"];
  const source = create(ResolvedSourceSchema, {
    sourceId: "online",
    sourceType: "library",
    version: "v1",
    anchors: ["p1"],
  });
  assert.equal(originalFor(docs, refs, { "online@v1": source }), doc);
  for (const mismatch of [
    { sourceId: "other" },
    { sourceType: "file" },
    { version: "v2" },
    { anchors: ["p2"] },
  ]) {
    assert.equal(
      originalFor(docs, refs, { "online@v1": { ...source, ...mismatch } }),
      undefined,
    );
  }
  assert.equal(originalFor(docs, refs, {}), undefined);
});

test("命中片段呈现文字样式与内置插画，不加载外链图片，不生成外链", () => {
  const render = (text: string) =>
    renderToStaticMarkup(createElement(SearchSnippet, { text }));
  assert.match(
    render("**观察** 2 * 3 = 6"),
    /<strong>观察<\/strong> 2 \* 3 = 6/,
  );
  assert.match(
    render("![上弦月](/field/sky-1.svg)"),
    /<img[^>]+src="\/field\/sky-1.svg"/,
  );
  assert.doesNotMatch(
    render("![上弦月](https://example.org/a.jpg)"),
    /<img|https:/,
  );
  assert.doesNotMatch(
    render("**观察** [预览](https://example.org) <img src=x>"),
    /<img|<a |https:/,
  );
});
