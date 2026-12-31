import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { LibraryItemSchema } from "@client/wiki/v1/wiki_pb";
import { changedName } from "@client/wiki/rules";

test("directory drafts distinguish a replacement from a body update even without an etag", () => {
  const base = create(LibraryItemSchema, {
    id: "id",
    kind: "doc",
    parent: "parent",
    title: "title",
  });
  assert.equal(
    changedName(base, {
      ...base,
      updated: "later",
      version: "new",
      isMine: true,
    }),
    false,
  );
  for (const field of ["id", "kind", "parent", "title", "etag"]) {
    const next = { ...base, [field]: "changed" };
    assert.equal(changedName(base, next), true, field);
    assert.equal(changedName(next, base), true, field);
  }
});
