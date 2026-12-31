import assert from "node:assert/strict";
import test from "node:test";

import { create } from "@bufbuild/protobuf";
import { createConnectRouter } from "@connectrpc/connect";
import { createFetchHandler } from "@connectrpc/connect/protocol";
import { propertyControl, propertyLabels } from "@client/wiki/rules";
import { registerServices } from "@client/sdk";
import { PageListingSchema } from "@client/wiki/v1/wiki_pb";
import {
  MetaSchemaSchema,
  OrderedSetSchema,
  PropertyDefSchema,
  SchemaChangeSchema,
} from "@client/metaschema/v1/metaschema_pb";
import { api } from "../src/data/api";
import { carryDefinitions, pendingMerges } from "../src/data/mergeDefinitions";
import { reviewGroups } from "../src/data/orderReview";
import { literalInput } from "../src/data/questionCriteria";
import {
  choiceTitles,
  questionHints,
  questionTitle,
} from "../src/data/questionTitle";
import {
  membership,
  eligibleMembers,
  permittedRange,
  attributeRows,
  attributeValues,
  packValues,
  parseAttributes,
  pointOptions,
  rangeMembers,
  selectedPoint,
} from "../src/data/attributeValues";
import {
  bound,
  draftRange,
  draftSet,
  duplicateLabels,
  ownerCollections,
  ownerCaption,
  matchesLink,
  linkedOwners,
  collectionTitles,
  orderedPage,
  visibleCollections,
  ownerType,
  reorder,
  revise,
  revisit,
} from "../src/data/orderDraft";

function products() {
  return create(OrderedSetSchema, {
    id: "set",
    ownerId: "A",
    label: "发行",
    branches: ["主线", "维护线"].map((label, i) => ({
      id: "branch-" + i,
      label,
      revision: 3,
      members: ["6.1.3", "6.1.4", "6.1.8", "7.0"].map((label, j) => ({
        id: "member-" + j,
        label,
      })),
    })),
  });
}

test("a repeated save compares against the last publication, with no inferred text order", () => {
  const set = products(),
    b = set.branches[0]!;
  const [first] = b.members;
  const rename = { ...first!, label: "首批" };
  const same = revise({ ...b, members: [rename, ...b.members.slice(1)] }, b);
  assert.equal(same.revision, 3);
  const moved = revise({ ...same, members: reorder(same.members, 0, 1) }, b);
  assert.equal(moved.revision, 4);
  assert.equal(revise(moved, b).revision, 4);
  assert.equal(
    revise({ ...moved, members: reorder(moved.members, 1, -1) }, b).revision,
    3,
  );
  const other = draftSet(set);
  assert.equal(other.id, set.id);
  assert.equal(other.ownerId, "");
  assert.notEqual(other.branches[0]?.id, b.id);
  assert.equal(other.branches[0]?.revision, 1);
});

test("renaming a question still displays the immutable proposition", () => {
  const label = "是否支持多人编辑？";
  assert.equal(questionTitle({ label, meaning: "" }), label);
  assert.equal(questionTitle({ label, meaning: label }), label);
  assert.equal(
    questionTitle({ label: "协作", meaning: label }),
    "协作 · " + label,
  );
});

test("same-name field choices and page previews distinguish the actual submitted keys", () => {
  const rows = [
    { key: "bill", label: "地区" },
    { key: "ship", label: "地区" },
    { key: "time", label: "时间" },
  ];
  const titles = choiceTitles(rows);
  assert.equal(titles.get("bill"), "地区 · 编号 bill");
  assert.equal(titles.get("ship"), "地区 · 编号 ship");
  assert.equal(titles.get("time"), "时间");
  assert.deepEqual(choiceTitles(rows.reverse()), titles);
  const pages = choiceTitles(
    [
      { key: "a/1.md", label: "周末卡" },
      { key: "a/2.md", label: "周末卡" },
    ],
    "",
  );
  assert.equal(pages.get("a/1.md"), "周末卡 · a/1.md");
  assert.notEqual(pages.get("a/2.md"), pages.get("a/1.md"));
});

test("homonymous questions keep their own paths and only expose the ID when necessary", () => {
  const noConditions = { label: "可享折扣吗？", primaryKind: "none" };
  const schema = create(MetaSchemaSchema, {
    properties: [
      { key: "product", label: "产品" },
      { key: "tier", label: "等级" },
      { key: "region", label: "地区" },
      { key: "plan", label: "方案" },
    ],
    questions: [
      { ...noConditions, id: "single", label: "折扣金额？" },
      { ...noConditions, id: "none" },
      {
        ...noConditions,
        id: "one",
        primaryKind: "text",
        ownerRelation: "product",
        primaryField: "tier",
        axisIds: ["region", "plan"],
      },
      {
        ...noConditions,
        id: "two",
        primaryKind: "text",
        ownerRelation: "product",
        primaryField: "tier",
        axisIds: ["plan", "region"],
      },
    ],
  });
  const hints = questionHints(schema);
  assert.equal(hints.get("single"), undefined);
  assert.equal(hints.get("none"), "主题自身 · 无主条件");
  assert.equal(
    hints.get("one"),
    "关联产品 · 主条件为等级 · 同时满足方案、地区 · 编号 one",
  );
  assert.equal(
    hints.get("two"),
    "关联产品 · 主条件为等级 · 同时满足方案、地区 · 编号 two",
  );
  const options = schema.questions.map((q) =>
    questionTitle(q, hints.get(q.id)),
  );
  assert.equal(new Set(options).size, options.length);
  schema.questions.reverse();
  assert.deepEqual(questionHints(schema), hints);
});

test("a fact declaration uses exact options including punctuation, dates and the selected owner", () => {
  const strict = create(PropertyDefSchema, {
    valueType: "text",
    valuePolicy: "strict",
    options: "06,LTS\n06,STABLE",
  });
  assert.equal(literalInput(strict, "06,LTS", {}).valid, true);
  for (const invalid of ["06", "LTS", "6,LTS", "06,lts", "06,LTS ", ""]) {
    assert.equal(literalInput(strict, invalid, {}).valid, false);
  }
  assert.equal(
    literalInput({ ...strict, valuePolicy: "suggested" }, "06,A", {}).valid,
    true,
  );
  const dynamic = { ...strict, refRelationProp: "plan.categories" };
  const owner = {
    categories: packValues([{ value: "[01]" }, { value: "会员,高级" }]),
  };
  assert.deepEqual(literalInput(dynamic, "会员,高级", owner).options, [
    "[01]",
    "会员,高级",
  ]);
  assert.equal(literalInput(dynamic, "会员,高级", owner).valid, true);
  assert.equal(
    literalInput(dynamic, "会员,高级", { categories: "会员" }).valid,
    false,
  );
  assert.equal(literalInput(dynamic, "06,LTS", {}).valid, false);
  assert.match(literalInput(dynamic, "", {}).error, /当前对象/);
  assert.equal(literalInput(undefined, "06,LTS", {}).valid, false);
  const date = create(PropertyDefSchema, { valueType: "date" });
  assert.equal(literalInput(date, "2024-02-29", {}).valid, true);
  for (const invalid of [
    "2025-02-29",
    "2024-02-30",
    "0000-12-01",
    "2026-1-2",
    "",
  ]) {
    assert.equal(literalInput(date, invalid, {}).valid, false);
  }
});

test("a declared interval keeps its own bounds and cannot silently lose disallowed members", () => {
  const set = products(),
    branch = set.branches[0]!;
  const coverage = draftRange(set, branch);
  coverage.lower = bound(coverage, "closed", branch.members[1]!.id);
  coverage.upper = bound(coverage, "closed", branch.members[2]!.id);
  const field = create(PropertyDefSchema, {
    valueType: "range",
    orderedSetId: set.id,
    ranges: [coverage],
  });
  assert.deepEqual(
    eligibleMembers(field, set, branch).map((m) => m.label),
    ["6.1.4", "6.1.8"],
  );
  assert.deepEqual(
    eligibleMembers(field, { ...set, ownerId: "B" }, branch),
    [],
  );
  assert.deepEqual(eligibleMembers(field, set, set.branches[1]), []);
  assert.deepEqual(eligibleMembers(field, set, { ...branch, revision: 4 }), []);
  assert.deepEqual(
    eligibleMembers({ ...field, orderedSetId: "new" }, set, branch),
    [],
  );
  const source = draftRange(set, branch);
  assert.equal(permittedRange(field, set, branch, source), false);
  source.lower = bound(source, "open", branch.members[0]!.id);
  assert.equal(permittedRange(field, set, branch, source), false);
  source.upper = bound(source, "open", branch.members[3]!.id);
  assert.equal(permittedRange(field, set, branch, source), true);
  assert.equal(permittedRange(field, set, set.branches[1], source), false);
  assert.equal(
    permittedRange(field, set, branch, { ...source, revision: 2 }),
    false,
  );
  assert.equal(
    permittedRange(field, set, branch, { ...source, ownerId: "B" }),
    false,
  );
  assert.equal(
    permittedRange(field, set, branch, { ...source, upper: source.lower }),
    false,
  );
  const split = create(PropertyDefSchema, {
    valueType: "range",
    orderedSetId: set.id,
    ranges: [
      { ...coverage, upper: coverage.lower },
      { ...coverage, lower: coverage.upper },
    ],
  });
  assert.equal(permittedRange(split, set, branch, source), true);
  split.ranges.splice(0, 1);
  assert.equal(permittedRange(split, set, branch, source), false);
});

test("duplicate labels are local to one list and one branch", () => {
  const branches = products().branches;
  assert.equal(duplicateLabels(branches).size, 0);
  assert.equal(duplicateLabels(branches[0]!.members).size, 0);
  assert.deepEqual(
    [...duplicateLabels([...branches, { label: "  主线  " }])],
    ["主线"],
  );
  assert.deepEqual(
    [
      ...duplicateLabels([
        ...branches[1]!.members,
        { label: "6.1.4" },
        { label: "06.1.4" },
      ]),
    ],
    ["6.1.4"],
  );
});

test("range editor uses complete identities, open ends and explicit unbounded mode", () => {
  const set = products(),
    b = set.branches[0]!;
  const r = draftRange(set, b);
  r.lower = bound(r, "closed", b.members[1]!.id);
  r.upper = bound(r, "open", b.members[3]!.id);
  const labels = () => rangeMembers(set, r).map((m) => m.label);
  assert.deepEqual(labels(), ["6.1.4", "6.1.8"]);
  assert.equal(membership(set, r, b.id, "member-2"), "inside");
  assert.equal(membership(set, r, b.id, "member-3"), "outside");
  assert.equal(membership(set, r, "branch-1", "member-2"), "incomparable");
  assert.equal(membership(set, r, b.id, "missing"), "unknown");
  r.upper = bound(r, "closed", b.members[1]!.id);
  assert.deepEqual(labels(), ["6.1.4"]);
  r.lower = bound(r, "open", b.members[1]!.id);
  assert.deepEqual(labels(), []);
  r.lower = undefined;
  assert.deepEqual(labels(), []);
  r.lower = bound(r, "unbounded", "stale");
  assert.deepEqual(labels(), ["6.1.3", "6.1.4"]);
  r.lower.memberId = "stale";
  assert.deepEqual(labels(), []);
  r.lower = bound(r, "closed", b.members[0]!.id);
  for (const change of [
    { ownerId: "other" },
    { branchId: "branch-1" },
    { setId: "x" },
    { revision: 4 },
    { memberId: "missing" },
  ]) {
    assert.deepEqual(
      rangeMembers(set, { ...r, upper: { ...r.upper, ...change } }),
      [],
    );
  }
  const next = revise({ ...b, members: b.members.slice(1) }, b);
  assert.deepEqual(rangeMembers({ ...set, branches: [next] }, r), []);
  const reviewed = revisit(r, next);
  assert.equal(reviewed.lower?.memberId, "");
  assert.equal(reviewed.upper?.memberId, b.members[1]!.id);
  assert.deepEqual(rangeMembers({ ...set, branches: [next] }, reviewed), []);
});

test("facet choices stay separate across owners and branches while duplicate intervals collapse", () => {
  const set = products(),
    other = { ...set, ownerId: "B" };
  const types = [create(MetaSchemaSchema, { orderedSets: [set, other] })];
  const field = create(PropertyDefSchema, {
    valueType: "ordered_set",
    orderedSetId: set.id,
  });
  const all = pointOptions(field, types);
  assert.equal(new Set(all.map((v) => v.key)).size, 16);
  const r = draftRange(set, set.branches[1]!);
  r.upper = bound(r, "closed", r.lower!.memberId);
  const limited = pointOptions(
    { ...field, valueType: "range", ranges: [r, r] },
    types,
  );
  assert.equal(limited.length, 1);
  assert.equal(limited[0]?.label, "维护线 · 6.1.3");
  const row = limited[0]!.row;
  assert.equal(
    selectedPoint(attributeRows(packValues([row]))[0]!),
    limited[0]?.key,
  );
});

test("a shared collection ID is scoped by the owner type, even outside recent pages", () => {
  const field = create(PropertyDefSchema, {
    key: "tier",
    valueType: "range",
    orderedSetId: "set",
  });
  const model = create(MetaSchemaSchema, {
    id: "plan",
    properties: [
      field,
      { key: "card", valueType: "relation", targetType: "card" },
    ],
  });
  const names = ["A", "B", "C", "D"];
  const sets = names.map((ownerId) => ({ ...products(), ownerId }));
  const owners = new Map(
    names.slice(0, 3).map((topicId) => [
      topicId,
      create(PageListingSchema, {
        topicId,
        title: "重名对象",
        schemaId: topicId === "A" ? "plan" : "card",
        archived: topicId === "C",
      }),
    ]),
  );
  function allowed(ownerRelation: string) {
    return ownerCollections(
      { ...field, ownerRelation },
      model,
      sets,
      owners,
    ).map((s) => s.ownerId);
  }
  assert.equal(ownerType(field, model), "plan");
  assert.deepEqual(allowed(""), ["A"]);
  assert.deepEqual(allowed("card"), ["B"]);
  assert.deepEqual(allowed("tier"), []);
  assert.deepEqual(allowed("retired"), []);
  owners.set(
    "D",
    create(PageListingSchema, {
      topicId: "D",
      schemaId: "card",
      title: "重名对象",
    }),
  );
  assert.deepEqual(allowed("card"), ["B", "D"]);
  assert.deepEqual(allowed(""), ["A"]);
});

test("homonymous owners and collections keep different selectable identities", () => {
  const a = create(PageListingSchema, { topicId: "a", title: "周末卡" });
  const b = create(PageListingSchema, { topicId: "b", title: "周末卡" });
  const c = create(PageListingSchema, { topicId: "c", title: "城市卡" });
  const owners = new Map([a, b, c].map((p) => [p.topicId, p]));
  assert.equal(ownerCaption(a, [a, c]), "周末卡");
  assert.equal(ownerCaption(a, [a, { ...b, archived: true }]), "周末卡");
  assert.equal(ownerCaption(a, owners.values()), "周末卡 · 编号 a");
  assert.equal(ownerCaption(b, owners.values()), "周末卡 · 编号 b");
  const first = { ...products(), ownerId: "a", id: "s1" };
  const second = { ...products(), ownerId: "b", id: "s2" };
  const third = { ...products(), ownerId: "c", id: "s3" };
  assert.deepEqual(
    [...collectionTitles([first, { ...second, id: "s1" }], owners)],
    [["s1", "发行"]],
  );
  assert.deepEqual(
    [...collectionTitles([first, second, third], owners)],
    [
      ["s1", "发行 · 周末卡 · 编号 s1"],
      ["s2", "发行 · 周末卡 · 编号 s2"],
      ["s3", "发行 · 城市卡"],
    ],
  );
});

test("related objects beyond the twenty recent pages resolve only from linked canonical addresses", () => {
  const pages = Array.from({ length: 61 }, (_, i) =>
    create(PageListingSchema, {
      topicId: "topic-" + i,
      pageKey: "cards/" + i + ".md",
      schemaId: "cards",
      title: i === 40 ? "卡 2" : "卡 " + i,
    }),
  );
  const recent = pages.slice(0, 20);
  const keys = pages.slice(2).map((p) => p.pageKey);
  const first = orderedPage(keys, 0);
  const before = linkedOwners(
    keys,
    first.entries.map((e) => e.value),
    recent,
    "cards",
  );
  assert.equal(before.missing.length, 0);
  assert.equal(before.known.has(pages[0]!.pageKey), false);
  const later = orderedPage(keys, 38);
  const selected = pages[40]!;
  const visible = later.entries.map((e) => e.value);
  const { known, missing } = linkedOwners(
    keys,
    [...visible, pages[0]!.pageKey, visible[0]!],
    recent,
    "cards",
  );
  assert.equal(missing.length, 8);
  assert.ok(missing.includes(selected.pageKey));
  assert.ok(!missing.includes(pages[0]!.pageKey));
  assert.equal(matchesLink(selected, selected.pageKey, "cards"), true);
  assert.equal(
    matchesLink({ ...selected, archived: true }, selected.pageKey, "cards"),
    false,
  );
  assert.equal(matchesLink(pages[2], selected.pageKey, "cards"), false);
  assert.equal(matchesLink(selected, selected.pageKey, "guide"), false);
  assert.equal(
    matchesLink({ ...selected, topicId: "" }, selected.pageKey, "cards"),
    false,
  );
  known.set(selected.pageKey, selected);
  assert.equal(ownerCaption(selected, known.values()), "卡 2 · 编号 topic-40");
});

test("large collections resolve only visible owners and preserve absolute edits", () => {
  const template = products();
  const sets = Array.from({ length: 10001 }, (_, i) => ({
    ...template,
    ownerId: "topic-" + i,
  }));
  const last = orderedPage(sets, 10000);
  assert.equal(last.start, 10000);
  assert.equal(last.end, 10001);
  assert.equal(last.entries[0]?.index, 10000);
  assert.equal(last.entries[0]?.value.ownerId, "topic-10000");
  const remaining = reorder(sets, last.start);
  assert.equal(orderedPage(remaining, last.start).start, 9992);
  const active = orderedPage(sets, 2034).entries.map((r) => r.value.ownerId);
  const scoped = visibleCollections(sets, active, "topic-10000");
  assert.equal(scoped.allowed.size, 10001);
  assert.equal(scoped.owner, "topic-10000");
  assert.deepEqual(
    scoped.visible.map((s) => s.ownerId),
    [...active, "topic-10000"],
  );
  assert.equal(visibleCollections(sets, [], "unknown").visible.length, 0);
  const field = create(PropertyDefSchema, {
    valueType: "ordered_set",
    orderedSetId: "set",
  });
  const model = create(MetaSchemaSchema);
  model.orderedSets = sets;
  const choices = pointOptions(field, [model], scoped.owner);
  assert.equal(choices.length, 8);
  assert.ok(choices.every((c) => c.row.owner === scoped.owner));
});

test("coverage inspection shows order-only edits and lost coverage for each distinct owner", () => {
  const set = products(),
    branch = set.branches[0]!;
  const other = { ...set, ownerId: "B" };
  const r = draftRange(set, branch);
  const field = create(PropertyDefSchema, {
    key: "grades",
    label: "区间",
    valueType: "range",
    orderedSetId: set.id,
    ranges: [r],
  });
  const model = create(MetaSchemaSchema, {
    id: "type",
    properties: [field],
    orderedSets: [set, other],
  });
  const changed = revise(
    { ...branch, members: reorder(branch.members, 1) },
    branch,
  );
  const ranges = [revisit(r, changed)];
  const proposal = {
    ...model,
    properties: [{ ...field, ranges }],
    orderedSets: [{ ...set, branches: [changed, set.branches[1]!] }, other],
  };
  const groups = reviewGroups(model, proposal, [model], [proposal]);
  assert.deepEqual(
    groups.map((g) => [
      g.group.label,
      g.group.owner,
      g.a?.members.size,
      g.b?.members.size,
    ]),
    [
      ["分支顺序", "A", 4, 3],
      ["区间", "A", 4, 3],
    ],
  );
  const first = groups[0]!;
  assert.ok(first.a?.members.has("member-1"));
  assert.ok(!first.b?.members.has("member-1"));
  const shifted = draftRange(other, branch);
  shifted.upper = bound(shifted, "open", "member-3");
  const moved = { ...model, properties: [{ ...field, ranges: [shifted] }] };
  const rebinding = reviewGroups(model, moved, [model], [moved]);
  assert.equal(rebinding.length, 2);
  assert.equal(rebinding[0]!.b, undefined);
  assert.equal(rebinding[1]!.a, undefined);
  assert.match(rebinding[1]!.b!.bounds[0]!, /不含/);
  assert.equal(
    reviewGroups(
      { ...model, properties: [] },
      { ...proposal, properties: [] },
      [],
      [],
    )[0]?.group.label,
    "分支顺序",
  );
});

test("a merge carries the original question, dependencies and set identity without overwriting the destination", () => {
  const set = products(),
    other = { ...set, ownerId: "B" };
  const field = create(PropertyDefSchema, {
    key: "tier",
    label: "等级",
    valueType: "range",
    orderedSetId: set.id,
    ranges: [draftRange(set, set.branches[0]!)],
  });
  const source = create(MetaSchemaSchema, {
    id: "from",
    title: "旧类型",
    properties: [
      field,
      {
        key: "place",
        label: "关联服务",
        valueType: "relation",
        targetType: "service",
      },
      { key: "area", valueType: "text", refRelationProp: "place.areas" },
      { key: "memo", valueType: "text" },
    ],
    orderedSets: [set],
    questions: [
      {
        id: "q",
        label: "折扣",
        meaning: "周末可以享受折扣吗？",
        primaryKind: "member",
        primaryField: "tier",
        orderedSetId: set.id,
      },
      {
        id: "q2",
        label: "配送",
        primaryKind: "none",
        ownerRelation: "place",
        axisIds: ["area"],
      },
    ],
  });
  const target = create(MetaSchemaSchema, {
    id: "to",
    title: "目标",
    properties: [
      {
        ...field,
        label: "适用等级",
        ranges: [draftRange(other, other.branches[0]!)],
      },
    ],
    orderedSets: [other],
  });
  const result = carryDefinitions(source, target);
  assert.deepEqual(result.conflicts, []);
  assert.ok(result.patch);
  const next = { ...target, ...result.patch };
  assert.equal(next.questions[0]?.id, "q");
  assert.equal(next.questions[0]?.meaning, "周末可以享受折扣吗？");
  assert.deepEqual(
    next.properties.map((f) => f.key),
    ["tier", "place", "area"],
  );
  assert.equal(next.properties[0]?.label, "适用等级");
  assert.deepEqual(
    next.properties[0]?.ranges.map((r) => r.ownerId),
    ["B", "A"],
  );
  assert.equal(target.properties[0]?.ranges.length, 1);
  assert.equal(next.orderedSets[1]?.branches[0]?.revision, 3);
  assert.equal(carryDefinitions(source, next).patch, undefined);
  const conflict = carryDefinitions(source, {
    ...target,
    properties: [{ ...field, valueType: "text" }],
  });
  assert.equal(conflict.patch, undefined);
  assert.deepEqual(conflict.conflicts, ["等级"]);
  const moves = pendingMerges([
    create(SchemaChangeSchema, {
      schemaId: "from",
      strategy: "merge",
      targetId: "to",
    }),
    create(SchemaChangeSchema, { schemaId: "retired", strategy: "archive" }),
  ]);
  const owners = new Map([
    ["A", create(PageListingSchema, { topicId: "A", schemaId: "from" })],
  ]);
  assert.equal(ownerCollections(field, target, [set], owners).length, 0);
  assert.equal(ownerCollections(field, target, [set], owners, moves).length, 1);
  assert.equal(moves.has("retired"), false);
  const lost = reviewGroups(
    undefined,
    target,
    [source],
    [target],
    [source],
  ).filter((g) => g.from);
  assert.equal(lost.length, 3);
  assert.ok(lost.every((g) => g.from === "旧类型" && g.a && !g.b));
  const restored = reviewGroups(
    target,
    next,
    [source, target],
    [next],
    [source],
  ).filter((g) => g.from);
  assert.equal(restored.length, 3);
  assert.ok(restored.every((g) => g.a && g.b));
});

test("attribute input preserves literal punctuation and joint object values", () => {
  const literal = '["文本"]';
  const fields = parseAttributes(
    JSON.stringify({
      a: "06,LTS",
      b: ["06", "LTS"],
      c: literal,
      d: [
        { owner: "A", value: "X" },
        { owner: "B", value: "Y" },
      ],
    }),
  );
  assert.deepEqual(attributeValues(fields.a), ["06,LTS"]);
  assert.deepEqual(attributeValues(fields.b), ["06", "LTS"]);
  assert.deepEqual(attributeValues(fields.c), [literal]);
  assert.deepEqual(attributeRows(fields.d), [
    { owner: "A", value: "X" },
    { owner: "B", value: "Y" },
  ]);
  for (const value of [
    "A",
    " a ",
    "A, B",
    "A，B",
    "A、B",
    "[1]",
    "x|Y",
    "6.1.4+",
  ]) {
    assert.deepEqual(attributeValues(packValues([{ value }])), [value]);
  }
  assert.throws(() => parseAttributes('{"a":12}'));
});

test("generated update mask includes clearing questions, ordered sets and review", async (t) => {
  const router = createConnectRouter();
  registerServices(router, {
    "metaschema.v1.MetaSchemaService": {
      updateMetaSchema({ metaSchema, updateMask }) {
        assert.ok(metaSchema);
        assert.deepEqual(updateMask?.paths, [
          "questions",
          "ordered_sets",
          "coverage_review",
        ]);
        assert.equal(metaSchema.questions.length, 0);
        assert.equal(metaSchema.orderedSets[0]?.branches[1]?.revision, 3);
        assert.equal(metaSchema.coverageReview, "");
        return metaSchema;
      },
    },
  });
  t.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    const handler = router.handlers.find((h) => url === "/rpc" + h.requestPath);
    assert.ok(handler);
    return createFetchHandler(handler)(
      new Request(new URL(url, "http://localhost"), init),
    );
  });
  const refresh = t.mock.fn();
  await api.saveBlueprint(
    {
      id: "type",
      version: 3n,
      questions: [],
      orderedSets: [products()],
      coverageReview: "",
    },
    refresh,
  );
  assert.equal(refresh.mock.callCount(), 1);
});

test("unknown property controls grant neither literal nor ordered choices", () => {
  const set = products();
  const branch = set.branches[0]!;
  for (const valueType of ["", "unknown", "constructor", "Range"]) {
    const field = create(PropertyDefSchema, {
      valueType,
      orderedSetId: set.id,
      ranges: [draftRange(set, branch)],
    });
    assert.equal(propertyControl(valueType), "");
    assert.equal(literalInput(field, "something", {}).valid, false);
    assert.deepEqual(eligibleMembers(field, set, branch), []);
  }
  assert.deepEqual(Object.entries(propertyLabels).slice(0, 5), [
    ["text", "文本与标签"],
    ["date", "日期"],
    ["relation", "关联页面"],
    ["ordered_set", "有序成员"],
    ["range", "区间"],
  ]);
});
