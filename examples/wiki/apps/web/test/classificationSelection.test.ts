import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { ClassificationSchema } from "@client/source/v1/source_pb";
import { FileLocationSchema } from "@client/retrieval/v1/retrieval_pb";
import {
  addTarget,
  classificationDraft,
  targetSelection,
} from "../src/data/classificationSelection";

const locations = ["p1", "p2", "p3"].map((anchor) =>
  create(FileLocationSchema, { anchor }),
);
const whole = create(ClassificationSchema, { schemaId: "sky" });

test("单目标整稿勾选全部，但取消最后一段不能被保存成整稿", () => {
  const draft = classificationDraft([whole])!;
  assert.equal(draft.whole, true);
  const selected = targetSelection(whole, draft.whole, locations);
  assert.deepEqual(selected.selected, locations);
  assert.deepEqual([...selected.checked], ["p1", "p2", "p3"]);
  assert.equal(selected.ready, true);
  assert.deepEqual(whole.anchors, []);
  const empty = targetSelection(whole, false, locations);
  assert.deepEqual(empty.selected, []);
  assert.equal(empty.ready, false);
  const specific = targetSelection(
    { ...whole, anchors: ["p1", "p3"] },
    false,
    locations,
  );
  assert.deepEqual(specific.selected, [locations[0], locations[2]]);
  assert.equal(specific.ready, true);
});

test("首次添加默认整稿，增加目标冻结已有证据，新目标空集不提供条件或事实位置", () => {
  const first = addTarget(classificationDraft([])!, locations);
  assert.equal(first.whole, true);
  const next = addTarget(first, locations);
  assert.equal(next.whole, false);
  assert.deepEqual(next.targets[0]!.anchors, ["p1", "p2", "p3"]);
  assert.equal(next.targets[0]!.key, first.targets[0]!.key);
  assert.notEqual(next.targets[1]!.key, first.targets[0]!.key);
  const assigned = targetSelection(next.targets[1]!, next.whole, locations);
  assert.equal(assigned.ready, false);
  assert.deepEqual(assigned.selected, []);
  assert.deepEqual(first.targets[0]!.anchors, []);
  const existing = classificationDraft([{ ...whole, anchors: ["p2"] }])!;
  const split = addTarget(existing, locations);
  assert.deepEqual(split.targets[0]!.anchors, ["p2"]);
  assert.ok(split.targets[0]!.key);
});

test("显式全选只覆盖当前快照，失效引用和移出范围的标记或条件须处理", () => {
  const selected = create(ClassificationSchema, {
    schemaId: "sky",
    anchors: ["p1", "p2", "p3"],
    assertionKeys: { p2: "观测日期" },
    conditions: [{ anchor: "p3" }, { anchor: "*" }, { anchor: "" }],
  });
  const draft = classificationDraft([selected])!;
  assert.equal(draft.whole, false);
  const added = locations.concat(create(FileLocationSchema, { anchor: "p4" }));
  assert.deepEqual(targetSelection(selected, false, added).selected, locations);
  const stale = targetSelection(selected, false, locations.slice(0, 2));
  assert.deepEqual(stale.missing, ["p3"]);
  assert.equal(stale.ready, false);
  const subset = targetSelection(
    { ...selected, anchors: ["p1"] },
    false,
    locations,
  );
  assert.deepEqual(subset.assertions, ["p2"]);
  assert.deepEqual(
    subset.conditions.map((c) => c.anchor),
    ["p3"],
  );
  assert.equal(subset.ready, false);
  assert.equal(targetSelection(selected, false, locations).ready, true);
  assert.equal(
    targetSelection({ ...whole, anchors: ["p1", "p4"] }, false, locations)
      .ready,
    false,
  );
});
