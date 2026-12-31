import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { editRows, select } from "../src/features/draftFields";
import { orderedPage } from "../src/data/orderDraft";

test("paged editors patch absolute rows and focus the next surviving row", () => {
  const initial = Array.from({ length: 10 }, (_, id) => ({ id, label: "" }));
  let rows = initial,
    focus = -1;
  const edits = () =>
    editRows(
      rows,
      (next) => (rows = next),
      (i) => (focus = i),
    );
  const { index } = orderedPage(rows, 9).entries[0]!;
  edits().at(index).patch({ label: "改名" });
  assert.equal(initial[index]?.label, "");
  assert.equal(rows[0], initial[0]);
  edits().at(index).move(1);
  assert.deepEqual(rows[9], { id: 8, label: "改名" });
  assert.equal(focus, 9);
  edits().at(focus).remove();
  assert.equal(focus, 8);
  edits().insert(initial[index]!, index);
  assert.deepEqual(rows, initial);
});

test("a missing saved option remains selected until explicitly replaced", () => {
  const props = { empty: "请选择", missing: "请重选", disableMissing: true };
  const choices = new Map([["a", "同名"]]);
  const html = () =>
    renderToStaticMarkup(select("目标", "b", () => {}, choices, props));
  assert.match(html(), /<option value="b" disabled="" selected="">请重选/);
  choices.set("b", "同名");
  assert.doesNotMatch(html(), /请重选/);
  assert.match(html(), /<option value="b" selected="">同名/);
});
