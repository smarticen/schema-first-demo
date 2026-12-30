import assert from "node:assert/strict";
import test from "node:test";
import { errorContracts } from "@gen/sdk";
import {
  agentScopeLabels,
  channelLabels,
  contractErrorLabels,
  providerLabels,
  writeScopes,
  isExternalSourceType,
  isOriginalSourceType,
  roleLabels,
} from "@gen/wiki/rules";
import {
  findingKinds,
  findingOrder,
  findingTone,
} from "../src/data/governanceHealth";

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
    assert.ok(findingKinds[kind][0]);
    assert.ok(["danger", "warn", "accent"].includes(findingTone(kind)));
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
