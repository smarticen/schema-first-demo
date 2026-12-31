import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { LibraryItemSchema } from "@client/wiki/v1/wiki_pb";
import { ResolvedSourceSchema } from "@client/retrieval/v1/retrieval_pb";
import { originalPicker } from "../src/features/OriginalLink";

test("每轮阅读或搜索只在首次可核对的引用处显示编辑入口", () => {
  const doc = create(LibraryItemSchema, { kind: "doc", id: "a", version: "7" });
  const info = {
    principal: {
      id: "u",
      roles: [],
      permissions: ["wiki:write"],
      scopes: ["s"],
    },
    id: "s",
    role: "editor",
    can: () => true,
    libraryDocs: [doc],
  };
  const pick = originalPicker(info, {
    "a@7": create(ResolvedSourceSchema, {
      sourceId: "a",
      sourceType: "library",
      version: "7",
      anchors: ["p1", "p2"],
    }),
  });
  assert.equal(pick(["a@7#absent"]), undefined);
  assert.equal(pick(["a@7#p1", "b@7#p1"]), undefined);
  assert.equal(pick(["a@7#p1"]), doc);
  assert.equal(pick(["a@7#p2"]), undefined);
  assert.equal(originalPicker(info)(["a@7#p2"]), doc);
  assert.equal(
    originalPicker({ ...info, role: "viewer" })(["a@7#p1"]),
    undefined,
  );
});
