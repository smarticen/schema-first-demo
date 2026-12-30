import test from "node:test";
import assert from "node:assert/strict";
import { inKeyOrder, keyBatches } from "../src/data/pageTitles";
import { mediaEvidence } from "../src/data/mediaEvidence";

test("Favorite titles come only from current results, even beyond the recent window", () => {
  const keys = Array.from({ length: 205 }, (_, i) => "sky/" + i);
  const batches = keyBatches(["", ...keys, ...keys]);
  assert.deepEqual(
    batches.map((rows) => rows.length),
    [100, 100, 5],
  );
  assert.deepEqual(batches.flat(), [...keys].sort());
  const visible = new Map([
    ["sky/204", { title: "可见 B" }],
    ["sky/77", { title: "可见 A" }],
  ]);
  assert.deepEqual(
    inKeyOrder(["sky/77", "gone", "sky/77", "sky/204"], visible),
    [{ title: "可见 A" }, { title: "可见 B" }],
  );
  assert.deepEqual(keyBatches([]), []);
});

test("A media mount must match the exact revision and paragraph evidence", () => {
  const evidence = ["guide@7#p4", "guide@8#p3", "screen@7#p2"];
  assert.equal(mediaEvidence("guide~img1@7#p4", evidence), "guide@7#p4");
  assert.equal(mediaEvidence("screen@7#p2", evidence), "screen@7#p2");
  assert.equal(mediaEvidence("guide~img1@8#p4", evidence), undefined);
  assert.equal(mediaEvidence("guide~img1@7#p3", evidence), undefined);
  assert.equal(mediaEvidence("guide~img1@7", evidence), undefined);
  assert.equal(mediaEvidence("other@7#p4", evidence), undefined);
  assert.equal(mediaEvidence("guide~img1@#p4", ["guide@#p4"]), undefined);
});
