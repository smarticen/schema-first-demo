import assert from "node:assert/strict";
import test from "node:test";

import { create } from "@bufbuild/protobuf";
import { MetaSchemaSchema } from "@client/metaschema/v1/metaschema_pb";
import { PageListingSchema } from "@client/wiki/v1/wiki_pb";
import { classifyFilters } from "../src/data/conditionFilters";
import { linkedTopic, completeChoices } from "../src/data/relationKeys";
import { ownerCaption } from "../src/data/orderDraft";

function page(id: string) {
  return create(PageListingSchema, {
    title: "东站",
    schemaId: "service",
    topicId: id,
    pageKey: "services/" + id + ".md",
  });
}

test("a partial page and a matching name never identify a relation", () => {
  const first = page("alpha"),
    second = page("beta");
  const choices = [first, second];
  assert.equal(linkedTopic("东站", "service", [first]), "");
  assert.equal(linkedTopic(second.pageKey, "service", choices), "beta");
  assert.equal(linkedTopic("alpha", "service", choices), "alpha");
  assert.equal(linkedTopic("alpha", "other", choices), "");
  assert.equal(
    linkedTopic("alpha", "service", [{ ...first, archived: true }]),
    "",
  );
  const remote = "20000000-0000-0000-0000-000000000020";
  assert.equal(linkedTopic(remote, "service", choices), remote);
  assert.equal(completeChoices("service", 2, choices), true);
  assert.equal(completeChoices("service", 2, [first, first]), false);
  assert.equal(completeChoices("service", 3, choices), false);
  assert.equal(completeChoices("service", 10001, choices), false);
  assert.notEqual(ownerCaption(first, choices), ownerCaption(second, choices));
  assert.notEqual(
    ownerCaption(first, [first], true),
    ownerCaption(second, [second], true),
  );
});

test("both condition values and attribute labels keep their exact original spelling", () => {
  const t = create(MetaSchemaSchema, {
    properties: [
      { key: "item", valueType: "relation", applicability: true },
      { key: "tier", valueType: "text", applicability: true },
      { key: "label", valueType: "text" },
      { key: "empty", valueType: "text" },
    ],
  });
  const data = classifyFilters(t, {
    item: "beta",
    tier: " 华东 ",
    label: " 001,A+",
    empty: "",
  });
  assert.deepEqual(data, {
    subject: "beta",
    conditions: { tier: " 华东 " },
    filters: { label: " 001,A+" },
  });
  assert.equal(classifyFilters(t, { tier: "   " }).conditions.tier, "   ");
});
