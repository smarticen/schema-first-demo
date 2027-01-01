import assert from "node:assert/strict";
import test from "node:test";
import { extensions } from "@client/pages/views/workspace";
import {
  can,
  errorContracts,
  hostedServices,
  operationOf,
  policies,
  services,
} from "@client/sdk";
import { ErrorReasonSchema as meta } from "@client/metaschema/v1/error_reason_pb";
import { ErrorReasonSchema as source } from "@client/source/v1/error_reason_pb";
import { ErrorReasonSchema as space } from "@client/space/v1/error_reason_pb";
import { ErrorReasonSchema as wiki } from "@client/wiki/v1/error_reason_pb";

test("every hosted method has a browser policy and every declared error has a contract", () => {
  for (const service of hostedServices) {
    for (const method of service.methods) {
      assert.ok(
        Object.hasOwn(policies, operationOf(method)),
        operationOf(method),
      );
    }
  }
  const expected = [meta, source, space, wiki].flatMap((descriptor) =>
    descriptor.values
      .filter((v) => v.number !== 0)
      .map((v) => descriptor.typeName + "." + v.name),
  );
  const actual = errorContracts.map(
    (contract) => contract.enum + "." + contract.name,
  );
  assert.deepEqual(actual.sort(), expected.sort());
});

test("reading lists are available to the viewer of this space only", () => {
  const viewer = { id: "reader", scopes: ["one"], roles: ["viewer"] };
  const methods = services["wiki.v1.WikiService"].method;
  const entries = extensions({
    settings: null,
    overview: null,
    library: null,
    graph: null,
    ask: null,
    reading: "reading view",
  }).filter((entry) => entry.name === "reading-lists");
  assert.equal(entries.length, 1);
  assert.equal(entries[0]?.element, "reading view");
  assert.equal(entries[0]?.method, methods.listReadingLists);
  const requests = methods.listReadingLists.input.file;
  const reading = services["wiki.v1.WikiService"].methods.filter(
    (method) => method.input.file === requests,
  );
  for (const method of reading) {
    assert.ok(can(method, viewer, "one"), method.name);
    assert.ok(!can(method, viewer, "two"), method.name);
    assert.ok(!can(method, { ...viewer, roles: [] }, "one"), method.name);
    assert.ok(!can(method, null, "one"), method.name);
    assert.equal(policies[operationOf(method)]?.scopeField, "space_id");
  }
  assert.ok(!can(methods.updateWikiPage, viewer, "one"));
});
