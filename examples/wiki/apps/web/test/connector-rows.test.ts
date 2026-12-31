import assert from "node:assert/strict";
import test from "node:test";

import { create } from "@bufbuild/protobuf";
import { ConnectorItemSchema, SourceSchema } from "@client/source/v1/source_pb";
import { connectorRows } from "../src/data/connectorRows";

test("connector rows use checked local originals even when provider versions coincide", () => {
  const originals = ["a", "b", "retired", "unrelated"].map((id) =>
    create(SourceSchema, {
      id,
      name: "安装步骤",
      syncCursor: "local-" + id,
      config: { "@parent": id === "unrelated" ? "other" : "root" },
    }),
  );
  const items = ["a", "b", "held", "retired", "unrelated"].map((id) =>
    create(ConnectorItemSchema, {
      externalId: "page:" + id,
      sourceId: id,
      version: "9",
      state: id === "retired" ? "removed" : "active",
    }),
  );
  const rows = connectorRows("root", originals, items);
  assert.deepEqual(
    rows.map((r) => r.ref),
    ["a@local-a", "b@local-b"],
  );
  assert.deepEqual(
    rows.map((r) => r.label),
    ["page:a", "page:b"],
  );
});
