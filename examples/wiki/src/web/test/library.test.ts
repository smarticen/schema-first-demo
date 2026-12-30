import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { LibraryItemSchema } from "@gen/wiki/v1/wiki_pb";
import { libraryLabels, libraryPaths } from "../src/app/workspace";

function item(id: string, title: string, parent = "") {
  return create(LibraryItemSchema, { id, title, parent });
}

test("homonyms have the same distinct labels in search and in the tree", () => {
  const a = item("1", "甲"),
    b = item("2", "乙"),
    x = item("3", "交接", "1"),
    y = item("4", "交接", "2");
  const label = libraryLabels([y, a, b, x]);
  assert.equal(label(x), "交接 · 甲");
  assert.equal(label(y), "交接 · 乙");
  assert.equal(label(a), "甲");
  const other = item("5", "交接", "1");
  const collision = libraryLabels([a, other, x, y, b]);
  assert.notEqual(collision(x), collision(other));
  assert.equal(collision(y), label(y));
  const order = libraryLabels([x, b, other, a, y]);
  assert.equal(collision(other), order(other));
});

test("breadcrumbs terminate in root order even for a missing parent or a cycle", () => {
  const a = item("1", "父"),
    b = item("2", "子", "1"),
    c = item("3", "叶", "2");
  const parents = libraryPaths([a, b, c]);
  assert.deepEqual(parents(c.id), [a, b, c]);
  assert.deepEqual(parents("removed"), []);
  assert.deepEqual(
    libraryPaths([item("1", "父", "2"), b])(b.id).map((x) => x.id),
    ["1", "2"],
  );
});
