import { strict as assert } from "node:assert";
import { test } from "node:test";
import { create } from "@bufbuild/protobuf";
import {
  OrderedRangeSchema,
  PointSchema,
  QuestionDefSchema,
} from "@client/metaschema/v1/metaschema_pb";
import {
  appendDeclaration,
  selection,
  isSourceBlock,
  editableClaim,
  sourceSegments,
  sourceEvidence,
  changedEvidence,
  replaceSegment,
  declarationBody,
} from "../src/data/facts";

const tuple = create(QuestionDefSchema, {
  id: "region-tier",
  label: "可用性",
  axisIds: ["region", "tier"],
  primaryKind: "none",
});
const none = create(PointSchema, { kind: "none" });

function content(s: string) {
  const fence = s.slice(s.indexOf("```ares-facts"));
  assert.ok(isSourceBlock(fence));
  const raw = fence.split("\n").slice(1, -1).join("\n");
  return JSON.parse(raw)[0];
}

test("absence of a primary or a single missing axis does not make a complete question", () => {
  const axes = { tier: "金卡", region: "华东" };
  assert.equal(selection("topic", "topic", tuple, undefined, axes), undefined);
  assert.equal(
    selection("topic", "topic", tuple, none, { tier: "金卡" }),
    undefined,
  );
  assert.equal(
    selection("topic", "topic", tuple, none, { ...axes, tier: " " }),
    undefined,
  );
  assert.equal(selection("topic", "", tuple, none, axes), undefined);
  const key = selection("$page", "$page", tuple, none, axes)!;
  const body = appendDeclaration("摘录  \n", key, "是", ["p1"]);
  assert.ok(body.startsWith("摘录  \n\n```ares-facts\n"));
  assert.deepEqual(content(body), {
    topic_id: "$page",
    owner_id: "$topic",
    question_id: "region-tier",
    axes: [
      { id: "region", value: "华东" },
      { id: "tier", value: "金卡" },
    ],
    primary: { kind: "none" },
    requires: ["p1"],
    value: "是",
  });
  assert.throws(() => appendDeclaration("", key, "   ", []));
});

test("literal labels, joint anchors and explicit topic identities round-trip unchanged", () => {
  const def = create(QuestionDefSchema, { id: "edition", primaryKind: "text" });
  const point = create(PointSchema, {
    kind: "text",
    text: "6.1.4+ / 春季, Beta",
  });
  const key = selection("topic-a", "owner-b", def, point, {})!;
  const refs = ["p2", "guide@r17#p4"];
  const body = appendDeclaration("", key, " 未启用 ", refs);
  assert.deepEqual(content(body), {
    topic_id: "topic-a",
    owner_id: "owner-b",
    question_id: "edition",
    primary: { kind: "text", text: point.text },
    requires: refs,
    value: " 未启用 ",
  });
});

test("range export preserves closed and open endpoints and omits the alternative primary", () => {
  const order = { setId: "levels", branchId: "main", revision: 4 };
  const key = selection(
    "topic-a",
    "owner-b",
    create(QuestionDefSchema, {
      id: "entry",
      primaryKind: "member",
      orderedSetId: "levels",
    }),
    create(PointSchema, { kind: "member", ...order, memberId: "a" }),
    {},
  )!;
  const fields = { ...order, ownerId: "owner-b" };
  const range = create(OrderedRangeSchema, {
    ...fields,
    lower: { ...fields, mode: "closed", memberId: "a" },
    upper: { ...fields, mode: "open", memberId: "b" },
  });
  const row = content(appendDeclaration("", key, "开", [], range));
  assert.equal(row.primary, undefined);
  assert.deepEqual(row.ranges, [
    {
      owner_id: "owner-b",
      set_id: "levels",
      branch_id: "main",
      revision: 4,
      lower: {
        owner_id: "owner-b",
        set_id: "levels",
        branch_id: "main",
        revision: 4,
        mode: "closed",
        member_id: "a",
      },
      upper: {
        owner_id: "owner-b",
        set_id: "levels",
        branch_id: "main",
        revision: 4,
        mode: "open",
        member_id: "b",
      },
    },
  ]);
});

test("editing one inline value preserves the surrounding original, evidence and exact labels", () => {
  const key = selection("$page", "$page", tuple, none, {
    region: "华东",
    tier: "6.*+",
  })!;
  const one = appendDeclaration("原稿。", key, "已开启", ["p1"]);
  const two = appendDeclaration(one, key, "不适用", ["p1"]);
  const body = two + "\n\n末尾不改  \n";
  const rows = sourceSegments(body);
  assert.equal(rows.length, 5);
  const [start, first, , last, end] = rows;
  assert.equal(body.slice(start!.from, start!.to), "原稿。");
  assert.equal(body.slice(end!.from, end!.to), "末尾不改  \n");
  const claim = first!.claim!;
  assert.equal(claim.key.topicId, "$page");
  assert.deepEqual(claim.refs, ["p1"]);
  assert.equal(claim.key.axes[1]!.value, "6.*+");
  assert.equal(last!.claim!.value, "不适用");
  const edited =
    body.slice(0, first!.from) +
    declarationBody(claim.key, "关闭", claim.refs, claim.range) +
    body.slice(first!.to);
  assert.equal(edited, body.replace("已开启", "关闭"));
  assert.equal(
    editableClaim(declarationBody(claim.key, "", claim.refs))?.value,
    "",
  );
});
test("the visual editor never normalizes an unrecognized or duplicate source key", () => {
  const key = selection("topic", "topic", tuple, none, {
    region: "东",
    tier: "测试",
  })!;
  const declaration = appendDeclaration("", key, "关闭", []);
  for (const broken of [
    declaration.replace('"value": "关闭"', '"value": "其他", "value": "关闭"'),
    declaration.replace('"topic_id"', '"unknown_key"'),
  ]) {
    assert.equal(editableClaim(broken), undefined);
    assert.equal(sourceSegments(broken)[1]?.unknown, true);
  }
});

test("声明前后和中间都能继续写，原始空行和多行值可无损保留", () => {
  const key = selection("$page", "$page", tuple, none, {
    region: "华东",
    tier: "金卡",
  })!;
  const one = appendDeclaration("", key, "第一行\n第二行", []);
  const two = appendDeclaration(one, key, "中", []);
  assert.equal(sourceSegments(one)[1]?.claim?.value, "第一行\n第二行");
  assert.equal(editableClaim(declarationBody(key, "一\r\n二", [])), undefined);
  assert.equal(
    replaceSegment(one, sourceSegments(one)[0]!, "前"),
    "前\n\n" + one,
  );
  assert.equal(
    replaceSegment(one, sourceSegments(one)[2]!, "后"),
    one + "\n\n后",
  );
  assert.equal(
    replaceSegment(two, sourceSegments(two)[2]!, "中"),
    one + "\n\n中" + two.slice(one.length),
  );
  for (const lead of [
    "甲  ",
    "乙   \n\n",
    "丙\r\n\r\n",
    "丁\n\n\n",
    "戊\n  \n",
  ]) {
    const full = appendDeclaration(lead, key, "关闭", []);
    assert.ok(full.startsWith(lead));
    assert.ok(sourceSegments(full)[1]?.claim);
  }
});
test("依据段落移位或移除时不能沿用已确认的原文", () => {
  const key = selection("$page", "$page", tuple, none, {
    region: "华东",
    tier: "金卡",
  })!;
  const raw = appendDeclaration("一\n\n二", key, "甲", ["p2"]);
  const snapshot = sourceEvidence(raw);
  assert.equal(snapshot.get("p2"), "二");
  assert.deepEqual(changedEvidence(sourceEvidence("零\n\n" + raw), snapshot), [
    { ref: "p2", previous: "二", text: "一" },
  ]);
  assert.equal(
    changedEvidence(sourceEvidence(raw.slice(3)), snapshot)[0]?.text,
    "",
  );
  assert.deepEqual(
    changedEvidence(sourceEvidence(raw.replace("甲", "乙")), snapshot),
    [],
  );
});
