import assert from "node:assert/strict";
import test from "node:test";

import { create } from "@bufbuild/protobuf";
import { InspectGovernanceResponseSchema } from "@client/metaschema/v1/metaschema_pb";
import { SourceSchema } from "@client/source/v1/source_pb";
import {
  filterFindings,
  indexFindings,
  findingOriginal,
} from "../src/data/governanceHealth";
import { graphRequest, graphView } from "../src/data/graph";
import {
  SpaceGraphResponseSchema,
  LibraryItemSchema,
} from "@client/wiki/v1/wiki_pb";

test("health searches all current anchors, disambiguates names and retains missing page keys", () => {
  const sources = Array.from({ length: 72 }, (_, i) =>
    create(SourceSchema, { id: "s-" + i, name: "配置手册" }),
  );
  const governance = create(InspectGovernanceResponseSchema, {
    issues: [
      { kind: "pending_entity", detail: "新产品", sourceId: "s-41" },
      { kind: "stale", detail: "旧页面", pageKey: "notes/a.md" },
      { kind: "parse_error", sourceId: "s-1", detail: "声明不完整" },
      {
        kind: "conflict",
        pageKey: "settings/打印.md",
        detail: "开关状态",
        evidence: ["s-0@abc#p1", "s-71@def#p2", "s-71@def#p4"],
      },
      { kind: "source_sync_failed", sourceId: "s-5", detail: "同步未完成" },
      { kind: "unexpected", detail: "需要复核" },
    ],
  });
  const rows = indexFindings({ sources, governance, schemas: [], pages: [] });
  assert.equal(rows[0]?.kind, "conflict");
  assert.deepEqual(
    rows[0]?.documents.map((v) => v.item.id),
    ["s-0", "s-71"],
  );
  assert.equal(new Set(rows[0]?.documents.map((v) => v.label)).size, 2);
  assert.equal(
    filterFindings(rows, "all", "s-71").results[0]?.kind,
    "conflict",
  );
  assert.equal(
    filterFindings(rows, "all", "NOTES/A").results[0]?.issue.pageKey,
    "notes/a.md",
  );
  const found = filterFindings(rows, "parse_error", "配置手册");
  assert.equal(found.total, 4);
  assert.equal(found.results.length, 1);
  assert.equal(found.counts.get("pending_entity"), 1);
  assert.equal(found.counts.get("source_sync_failed"), 1);
  assert.equal(filterFindings(rows, "other", "").total, 6);
  assert.equal(filterFindings(rows, "other", "").results.length, 1);
});

test("治理事项仅直达已授权且与引用修订一致的在线原件，逐份核对冲突依据", () => {
  const sources = ["a", "b"].map((id) =>
    create(SourceSchema, {
      id,
      spaceId: "space",
      sourceType: "library",
      syncCursor: "v2",
    }),
  );
  const originals = new Map(
    sources.map(({ id }) => [
      id + "@v2",
      create(LibraryItemSchema, { id, kind: "doc", version: "v2" }),
    ]),
  );
  const governance = create(InspectGovernanceResponseSchema, {
    issues: [
      {
        kind: "conflict",
        evidence: ["a@v2#p1", "b@v1#p2", "b@v2#p3", "a@v2#p4"],
      },
    ],
  });
  const row = indexFindings({
    sources,
    governance,
    schemas: [],
    pages: [],
  })[0]!;
  const items = row.documents.map(
    ({ item, refs }) => findingOriginal(originals, "space", item, refs)?.id,
  );
  assert.deepEqual(items, ["a", undefined]);
  const source = sources[0]!;
  const whole = ["a@v2"];
  assert.equal(findingOriginal(originals, "space", source, whole)?.id, "a");
  for (const refs of [[], ["a@v1"], ["a@v2#"], ["a@v2", "b@v2#p2"]])
    assert.equal(findingOriginal(originals, "space", source, refs), undefined);
  assert.equal(findingOriginal(new Map(), "space", source, whole), undefined);
  assert.equal(findingOriginal(originals, "other", source, whole), undefined);
  assert.equal(
    findingOriginal(
      originals,
      "space",
      { ...source, sourceType: "file" },
      whole,
    ),
    undefined,
  );
});

test("graph queries bound both local hops and the space overview", () => {
  const options = {
    focus: "start",
    hidden: ["sources", "guide"],
    query: " 观察 ",
    hops: 2,
    more: 0,
    highlight: "孤岛页",
  };
  assert.deepEqual(graphRequest("here", options), {
    spaceId: "here",
    centerId: "start",
    hiddenTypes: ["guide", "sources"],
    query: "观察",
    hops: 2,
    limit: 30,
    highlight: "isolated",
  });
  const overview = graphRequest("here", {
    ...options,
    focus: "",
    highlight: "来源冲突页",
  });
  assert.equal(overview.limit, 120);
  assert.equal(overview.hops, 0);
  assert.equal(overview.highlight, "conflict");
  assert.equal(graphRequest("here", { ...options, more: 10000 }).limit, 300);
});

test("graph does not reinterpret an incomplete window as full connectivity", () => {
  const view = graphView(
    create(SpaceGraphResponseSchema, {
      matching: 10001,
      highlighted: 7,
      nodes: [
        { id: "10", pageKey: "p", highlighted: true },
        { id: "11", pageKey: "q", schemaId: "guide" },
        { id: "12", pageKey: "r" },
      ],
      edges: [
        { fromPageKey: "p", toPageKey: "q", relation: "relation" },
        { fromPageKey: "q", toPageKey: "p", relation: "inline" },
        { fromPageKey: "r", toPageKey: "r", relation: "inline" },
        { fromPageKey: "q", toPageKey: "gone", relation: "inline" },
      ],
    }),
  );
  assert.equal(view.matching, 10001);
  assert.equal(view.highlighted, 7);
  assert.deepEqual(view.edges, [
    ["10", "11", "relation"],
    ["11", "10", "inline"],
  ]);
  assert.equal(view.pages[0]?.typeId, "sources");
  assert.equal(view.pages[0]?.highlighted, true);
  assert.equal(view.pages[2]?.highlighted, false);
  assert.deepEqual(graphView().pages, []);
});
