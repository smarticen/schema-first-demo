import assert from "node:assert/strict";
import test from "node:test";
import { errorContracts } from "@client/sdk";
import {
  catalog,
  findings,
  findingOrder,
  agentScopeLabels,
  channelLabels,
  contractErrorLabels,
  providerLabels,
  writeScopes,
  isExternalSourceType,
  isOriginalSourceType,
  roleLabels,
} from "@client/wiki/rules";
import { findingKind } from "../src/data/governanceHealth";

test("generated error labels cover every Protobuf ErrorReason i18nKey", () => {
  const keys = errorContracts.map((c) => c.i18nKey).filter(Boolean);
  assert.ok(keys.length > 0);
  for (const key of keys) {
    assert.ok(
      contractErrorLabels.get(key),
      `missing localized label for ${key}`,
    );
  }
});

test("generated source type and governance finding rules stay disjoint and complete", () => {
  assert.equal(isExternalSourceType("feishu"), true);
  assert.equal(isExternalSourceType("markdown"), false);
  assert.equal(isOriginalSourceType("library"), true);
  assert.equal(isOriginalSourceType("feishu"), false);
  assert.deepEqual(Object.keys(roleLabels), [
    "owner",
    "admin",
    "editor",
    "viewer",
  ]);
  for (const kind of findingOrder) {
    assert.ok(findings[kind].label && findings[kind].hint);
    assert.ok(["danger", "warn", "accent"].includes(findings[kind].tone));
  }
});

test("source and credential options retain their order and scope", () => {
  assert.deepEqual(Object.keys(providerLabels), [
    "help",
    "feishu",
    "confluence",
    "markdown",
  ]);
  assert.deepEqual(Object.keys(channelLabels).filter(isOriginalSourceType), [
    "library",
    "file",
    "reference",
  ]);
  assert.deepEqual(Object.keys(providerLabels).filter(isExternalSourceType), [
    "help",
    "feishu",
    "confluence",
  ]);
  assert.equal(isExternalSourceType("unknown"), false);
  assert.deepEqual(
    Object.keys(agentScopeLabels).filter((scope) => !writeScopes.has(scope)),
    ["wiki:read", "retrieval:read"],
  );
  assert.deepEqual(
    [...writeScopes],
    ["case:create", "case:append", "case:update"],
  );
});

test("field catalogs preserve the empty choice, scope of remediation and unknown statuses", () => {
  assert.equal(findingKind("constructor"), "other");
  assert.equal(catalog.decision["constructor"], undefined);
  assert.equal(catalog.quality["__proto__"], undefined);
  assert.deepEqual(Object.keys(catalog.highlights), [
    "",
    "isolated",
    "conflict",
  ]);
  assert.equal(findings.source_sync_failed.parent, true);
  assert.equal(findings.conflict.parent, false);
  assert.deepEqual(
    findingOrder.filter((id) => findings[id].headline),
    [
      "conflict",
      "source_sync_failed",
      "parse_error",
      "stale",
      "pending_entity",
    ],
  );
});
