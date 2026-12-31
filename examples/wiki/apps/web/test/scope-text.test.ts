import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { PropertyDefSchema } from "@client/metaschema/v1/metaschema_pb";
import { ApplicabilitySchema } from "@client/wiki/v1/wiki_pb";
import { scopeText } from "../src/data/scopeText";

test("unrestricted applies only within the exact source catalog and calendar", () => {
  const f = create(PropertyDefSchema, {
    key: "place",
    valueType: "text",
    valuePolicy: "strict",
    refRelationProp: "app.areas",
  });
  const row = create(ApplicabilitySchema, { unrestricted: ["place"] });
  assert.equal(scopeText(f, row), "清单待核对");
  row.catalogs.place = JSON.stringify(["A,B", "C"]);
  assert.equal(scopeText(f, row), "清单待核对");
  row.contextEvidence = ["x@1#field/areas"];
  assert.equal(scopeText(f, row), "清单内 2 项均适用");
  row.unknown = ["place"];
  assert.equal(scopeText(f, row), "未明确");
  row.unknown = [];
  row.unrestricted = [];
  row.values.place = "B";
  assert.equal(scopeText(f, row), "取值待核对");
  row.values.place = "A,B";
  assert.equal(scopeText(f, row), "A,B");
  f.refRelationProp = "";
  f.options = "金卡\n银卡";
  assert.equal(scopeText(f, row), "取值待核对");
  row.values = {};
  row.unrestricted = ["place"];
  assert.equal(scopeText(f, row), "清单内 2 项均适用");
  f.valueType = "date";
  assert.equal(scopeText(f, row), "有效日期均适用");
  row.values.place = "2026-02-29";
  assert.equal(scopeText(f, row), "范围待核对");
  row.unrestricted = [];
  assert.equal(scopeText(f, row), "取值待核对");
  row.values.place = "2024-02-29";
  assert.equal(scopeText(f, row), "2024-02-29");
});
