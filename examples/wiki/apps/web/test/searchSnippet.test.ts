import assert from "node:assert/strict";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { SearchSnippet } from "../src/features/SearchSnippet";

const render = (text: string) =>
  renderToStaticMarkup(createElement(SearchSnippet, { text }));
const head = "|分支|发行标识|\r\n|:---|---:|\r\n";

test("检索表格保留原始标识、空单元格及列顺序，单元格不加载远程内容", () => {
  const html = render(head + "|长期维护|6.*+测试版|\r\n||<img src=x>|");
  assert.match(
    html,
    /<th scope="col">分支<\/th><th scope="col">发行标识<\/th>/,
  );
  assert.match(html, /<td>长期维护<\/td><td>6\.\*\+测试版<\/td>/);
  assert.match(html, /<td><\/td><td>&lt;img src=x&gt;<\/td>/);
  assert.doesNotMatch(html, /<img/);
});

test("不完整或存在歧义的表格保留文字，不补齐、不截列", () => {
  for (const row of [
    "|LTS|R*",
    "|LTS|",
    "|LTS|R*|待验证|",
    "|LTS|A\\|B|",
    "|`a|b`|",
    "|a|b|\n备注",
  ]) {
    const html = render(head + row);
    assert.doesNotMatch(html, /<table/);
    assert.ok(html.includes(row));
  }
  assert.ok(render("2 * 3 = 6").includes("2 * 3 = 6"));
  assert.doesNotMatch(render("```ares-facts\n" + head + "|LTS|beta|"), /beta/);
  assert.doesNotMatch(render("[[wiki:internal/path|资料]]"), /internal/);
});
